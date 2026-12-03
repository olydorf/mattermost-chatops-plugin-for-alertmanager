package main

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
)

// alertMessage is the post's plain text; push notifications and the channel preview show it.
func alertMessage(rec *alertRecord, rc renderContext) string {
	switch {
	case rec.Resolved:
		return fmt.Sprintf("✅ **Resolved:** %s", rec.name())
	case rec.silenced(rc.now):
		return fmt.Sprintf("🔕 **Silenced:** %s", rec.name())
	default:
		msg := fmt.Sprintf("%s **Firing:** %s", severityIcon(rec.severity()), headline(rec))
		// Only creating a post notifies; redrawing it after an acknowledgement drops
		// the mention, which shows who still needs to look.
		if rec.AckBy == "" && mentionFor(rc.firingMention, rec.severity()) {
			msg += " · " + channelMention
		}
		return msg
	}
}

// headline names the alert in a post's plain text: alert name and summary, the
// summary left out when it equals the name.
func headline(rec *alertRecord) string {
	if s := summaryOf(rec); s != rec.name() {
		return rec.name() + ": " + s
	}
	return rec.name()
}

// resolvedReply is the thread reply when an alert resolves. Editing the original post
// never notifies, so a mention goes here. It names the alert, since the notification
// and the channel preview show only this text, not the post it replies to.
func resolvedReply(rec *alertRecord, rc renderContext) string {
	msg := fmt.Sprintf("✅ **Resolved:** %s · after %s", headline(rec), humanDuration(rec.ResolvedAt.Sub(rec.StartsAt)))
	if rec.ResolvedNote != "" {
		msg += " (" + rec.ResolvedNote + ")"
	}
	if mentionFor(rc.resolvedMention, rec.severity()) {
		msg += " · " + channelMention
	}
	return msg
}

func (p *Plugin) applyAlertContent(post *model.Post, rec *alertRecord, rc renderContext) {
	post.Message = alertMessage(rec, rc)
	model.ParseMessageAttachment(post, []*model.MessageAttachment{alertAttachment(rec, rc)})
}

func (p *Plugin) createAlertPost(rec *alertRecord) error {
	rc := p.renderCtx()
	post := &model.Post{UserId: p.botUserID, ChannelId: p.channelID}
	p.applyAlertContent(post, rec, rc)
	created, appErr := p.API.CreatePost(post)
	if appErr != nil {
		return appErr
	}
	rec.PostID = created.Id
	return nil
}

func (p *Plugin) updateAlertPost(rec *alertRecord) error {
	if rec.PostID == "" {
		return nil
	}
	post, appErr := p.API.GetPost(rec.PostID)
	if appErr != nil {
		return fmt.Errorf("get alert post: %w", appErr)
	}
	p.applyAlertContent(post, rec, p.renderCtx())
	if _, appErr := p.API.UpdatePost(post); appErr != nil {
		return fmt.Errorf("update alert post: %w", appErr)
	}
	return nil
}

func (p *Plugin) reply(rec *alertRecord, message string) {
	if rec.PostID == "" {
		return
	}
	post := &model.Post{UserId: p.botUserID, ChannelId: p.channelID, RootId: rec.PostID, Message: message}
	if _, appErr := p.API.CreatePost(post); appErr != nil {
		p.API.LogWarn("Thread reply failed", "post_id", rec.PostID, "error", appErr.Error())
	}
}

// resolve marks an alert resolved, updates its post and notes it in the thread.
func (p *Plugin) resolve(rec *alertRecord, at time.Time, note string) error {
	rec.Resolved = true
	rec.ResolvedAt = at
	rec.ResolvedNote = note
	if err := p.updateAlertPost(rec); err != nil {
		p.API.LogWarn("Updating resolved alert post failed", "fingerprint", rec.Fingerprint, "error", err.Error())
	}
	p.reply(rec, resolvedReply(rec, p.renderCtx()))
	return p.saveRecord(rec)
}

func (p *Plugin) refreshOverview() error {
	recs, err := p.openRecords()
	if err != nil {
		return err
	}
	var post *model.Post
	if id, appErr := p.API.KVGet(keyOverviewPost); appErr == nil && id != nil {
		if existing, appErr := p.API.GetPost(string(id)); appErr == nil && existing.DeleteAt == 0 {
			post = existing
		}
	}
	// The overview moved to another channel, or was turned off: drop the old post.
	if post != nil && post.ChannelId != p.overviewChannelID {
		if appErr := p.API.DeletePost(post.Id); appErr != nil {
			p.API.LogWarn("Deleting the old overview post failed", "post_id", post.Id, "error", appErr.Error())
		}
		_ = p.API.KVDelete(keyOverviewPost)
		post = nil
	}
	if p.overviewChannelID == "" {
		return nil
	}
	message := overviewMessage(recs, p.renderCtx())

	if post == nil {
		created, appErr := p.API.CreatePost(&model.Post{
			UserId: p.botUserID, ChannelId: p.overviewChannelID, Message: message, IsPinned: true,
		})
		if appErr != nil {
			return fmt.Errorf("create overview post: %w", appErr)
		}
		if appErr := p.API.KVSet(keyOverviewPost, []byte(created.Id)); appErr != nil {
			return appErr
		}
		return nil
	}
	if post.Message == message && post.IsPinned {
		return nil
	}
	post.Message = message
	post.IsPinned = true
	if _, appErr := p.API.UpdatePost(post); appErr != nil {
		return fmt.Errorf("update overview post: %w", appErr)
	}
	return nil
}

// missesBeforeResolve is how many syncs in a row an open alert must be missing from
// Alertmanager before it counts as resolved. Alertmanager forgets alerts on a restart
// until Grafana resends them (a minute or two), so a single miss means nothing.
const missesBeforeResolve = 3

// reconcilePlan compares the open alerts with Alertmanager's. It updates misses and
// returns the alerts to resolve (missing missesBeforeResolve syncs in a row) and the
// active alerts to adopt (unknown here or marked resolved, e.g. firing before the
// plugin was installed). Silenced and inhibited alerts aren't adopted.
func reconcilePlan(open []*alertRecord, active []apiAlert, misses map[string]int) (resolve []*alertRecord, adopt []apiAlert) {
	present := make(map[string]bool, len(active))
	for _, a := range active {
		present[a.Fingerprint] = true
	}
	isOpen := make(map[string]bool, len(open))
	for _, rec := range open {
		isOpen[rec.Fingerprint] = true
		if present[rec.Fingerprint] {
			delete(misses, rec.Fingerprint)
			continue
		}
		misses[rec.Fingerprint]++
		if misses[rec.Fingerprint] >= missesBeforeResolve {
			delete(misses, rec.Fingerprint)
			resolve = append(resolve, rec)
		}
	}
	for fp := range misses {
		if !isOpen[fp] {
			delete(misses, fp) // resolved meanwhile by a webhook
		}
	}
	for _, a := range active {
		if a.Status.State == "active" && a.Fingerprint != "" && !isOpen[a.Fingerprint] {
			adopt = append(adopt, a)
		}
	}
	return resolve, adopt
}

// reconcile brings the plugin in line with Alertmanager: it resolves alerts Alertmanager
// has stopped holding (a lost resolve notification) and posts active alerts it missed.
func (p *Plugin) reconcile() error {
	client := p.amClient()
	if client == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	active, err := client.ActiveAlerts(ctx)
	if err != nil {
		return err
	}
	recs, err := p.openRecords()
	if err != nil {
		return err
	}
	if p.missing == nil {
		p.missing = map[string]int{}
	}
	resolve, adopt := reconcilePlan(recs, active, p.missing)
	for _, rec := range resolve {
		if err := p.resolve(rec, time.Now(), "no longer active in Alertmanager"); err != nil {
			return err
		}
	}
	for _, a := range adopt {
		err := p.handleFiring(webhookAlert{
			Status:       "firing",
			Labels:       a.Labels,
			Annotations:  a.Annotations,
			StartsAt:     a.StartsAt,
			GeneratorURL: a.GeneratorURL,
			Fingerprint:  a.Fingerprint,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (p *Plugin) endExpiredSilences() error {
	recs, err := p.openRecords()
	if err != nil {
		return err
	}
	now := time.Now()
	for _, rec := range recs {
		if rec.SilenceID == "" || now.Before(rec.SilencedTill) {
			continue
		}
		rec.SilenceID, rec.SilencedBy, rec.SilencedTill = "", "", time.Time{}
		if err := p.updateAlertPost(rec); err != nil {
			p.API.LogWarn("Updating alert post after silence failed", "fingerprint", rec.Fingerprint, "error", err.Error())
		}
		p.reply(rec, "🔔 Silence ended, the alert is still firing")
		if err := p.saveRecord(rec); err != nil {
			return err
		}
	}
	return nil
}

// rerenderOpenPosts redraws open alert posts, so a plugin update's format changes reach them.
func (p *Plugin) rerenderOpenPosts() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.channelID == "" {
		return
	}
	recs, err := p.openRecords()
	if err != nil {
		p.API.LogWarn("Loading open alerts failed", "error", err.Error())
		return
	}
	rc := p.renderCtx()
	for _, rec := range recs {
		if rec.PostID == "" {
			continue
		}
		post, appErr := p.API.GetPost(rec.PostID)
		if appErr != nil {
			continue
		}
		fresh := post.Clone()
		p.applyAlertContent(fresh, rec, rc)
		// Compared as JSON: values read back from the database differ in type (e.g. 1 vs 1.0).
		freshJSON, _ := json.Marshal(fresh.Attachments())
		oldJSON, _ := json.Marshal(post.Attachments())
		if fresh.Message == post.Message && string(freshJSON) == string(oldJSON) {
			continue
		}
		if _, appErr := p.API.UpdatePost(fresh); appErr != nil {
			p.API.LogWarn("Redrawing alert post failed", "fingerprint", rec.Fingerprint, "error", appErr.Error())
		}
	}
}
