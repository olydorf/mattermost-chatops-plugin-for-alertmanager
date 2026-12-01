package main

import (
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest"
)

func newCleanupPlugin(t *testing.T, clean bool) (*Plugin, *plugintest.API) {
	p, api := newTestPlugin(t)
	p.overviewChannelID = "overview-channel"
	p.configuration = &configuration{KeepOverviewChannelClean: clean}
	return p, api
}

func TestHookDeletesPostsInOverviewChannel(t *testing.T) {
	p, api := newCleanupPlugin(t, true)
	api.On("DeletePost", "by-user").Return(nil)
	api.On("DeletePost", "bot-joined").Return(nil)

	p.MessageHasBeenPosted(nil, &model.Post{Id: "by-user", ChannelId: "overview-channel", UserId: "marco"})
	p.MessageHasBeenPosted(nil, &model.Post{Id: "bot-joined", ChannelId: "overview-channel", UserId: "bot", Type: model.PostTypeJoinChannel})
}

func TestHookLeavesOtherPostsAlone(t *testing.T) {
	p, _ := newCleanupPlugin(t, true) // the mock fails on any DeletePost
	p.MessageHasBeenPosted(nil, &model.Post{Id: "overview", ChannelId: "overview-channel", UserId: "bot"})
	p.MessageHasBeenPosted(nil, &model.Post{Id: "alert", ChannelId: "alerts-channel", UserId: "marco"})

	off, _ := newCleanupPlugin(t, false)
	off.MessageHasBeenPosted(nil, &model.Post{Id: "by-user", ChannelId: "overview-channel", UserId: "marco"})
}

func TestSweepKeepsOnlyTheOverview(t *testing.T) {
	p, api := newCleanupPlugin(t, true)
	api.On("KVGet", keyOverviewPost).Return([]byte("overview"), nil)
	api.On("GetPostsForChannel", "overview-channel", 0, sweepPageSize).
		Return(&model.PostList{Order: []string{"added-msg", "overview", "user-post", "old-bot-post"}}, nil)
	api.On("DeletePost", "added-msg").Return(nil)
	api.On("DeletePost", "user-post").Return(nil)
	api.On("DeletePost", "old-bot-post").Return(model.NewAppError("DeletePost", "gone", nil, "", 404))

	p.sweepOverviewChannel()
}

func TestSweepWithoutOverviewDeletesNothing(t *testing.T) {
	p, api := newCleanupPlugin(t, true)
	api.On("KVGet", keyOverviewPost).Return(nil, nil)
	p.sweepOverviewChannel()
}
