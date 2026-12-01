package main

import (
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

const (
	sweepPageSize = 200
	sweepMaxPages = 10
)

// MessageHasBeenPosted deletes new posts in the overview channel, system messages
// ("… joined the channel") included, so only the overview remains.
func (p *Plugin) MessageHasBeenPosted(_ *plugin.Context, post *model.Post) {
	if !p.getConfiguration().KeepOverviewChannelClean {
		return
	}
	p.mu.Lock()
	overviewChannel, bot := p.overviewChannelID, p.botUserID
	p.mu.Unlock()
	if overviewChannel == "" || post.ChannelId != overviewChannel {
		return
	}
	// The bot's own posts stay: a new overview fires this hook before its ID is
	// stored. The sweep removes any other bot post later.
	if post.UserId == bot && !post.IsSystemMessage() {
		return
	}
	if appErr := p.API.DeletePost(post.Id); appErr != nil {
		p.API.LogWarn("Deleting a post in the overview channel failed", "post_id", post.Id, "error", appErr.Error())
	}
}

// sweepOverviewChannel deletes every post in the overview channel except the overview.
// Called with p.mu held.
func (p *Plugin) sweepOverviewChannel() {
	if !p.getConfiguration().KeepOverviewChannelClean || p.overviewChannelID == "" {
		return
	}
	id, appErr := p.API.KVGet(keyOverviewPost)
	if appErr != nil || id == nil {
		return // no overview yet: nothing to keep, nothing safe to judge
	}
	keep := string(id)

	var stale []string
	for page := 0; page < sweepMaxPages; page++ {
		list, appErr := p.API.GetPostsForChannel(p.overviewChannelID, page, sweepPageSize)
		if appErr != nil {
			p.API.LogWarn("Reading the overview channel failed", "error", appErr.Error())
			return
		}
		for _, postID := range list.Order {
			if postID != keep {
				stale = append(stale, postID)
			}
		}
		if len(list.Order) < sweepPageSize {
			break
		}
	}
	for _, postID := range stale {
		if appErr := p.API.DeletePost(postID); appErr != nil && appErr.StatusCode != 404 {
			p.API.LogWarn("Deleting a post in the overview channel failed", "post_id", postID, "error", appErr.Error())
		}
	}
}
