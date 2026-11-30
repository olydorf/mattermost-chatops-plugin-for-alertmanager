package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
)

func writeActionResponse(w http.ResponseWriter, ephemeral string) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(&model.PostActionIntegrationResponse{EphemeralText: ephemeral})
}

func (p *Plugin) handleAction(w http.ResponseWriter, r *http.Request) {
	// Mattermost sets this header on button requests to plugin URLs; it's empty for anonymous calls.
	userID := r.Header.Get("Mattermost-User-Id")
	if userID == "" {
		http.Error(w, "not authorized", http.StatusUnauthorized)
		return
	}
	var req model.PostActionIntegrationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	user, appErr := p.API.GetUser(userID)
	if appErr != nil {
		http.Error(w, "unknown user", http.StatusUnauthorized)
		return
	}
	action, _ := req.Context["action"].(string)
	fp, _ := req.Context["fingerprint"].(string)

	p.mu.Lock()
	defer p.mu.Unlock()

	// Any logged-in account can call this URL; only members of the alert channel may act.
	if p.channelID == "" {
		writeActionResponse(w, "The alert channel isn't configured.")
		return
	}
	if _, appErr := p.API.GetChannelMember(p.channelID, userID); appErr != nil {
		writeActionResponse(w, "Only members of the alert channel can do this.")
		return
	}

	rec, err := p.getRecord(fp)
	if err != nil || rec == nil {
		writeActionResponse(w, "This alert is no longer tracked.")
		return
	}
	// The context comes from the client: the button must belong to this alert's post.
	if req.PostId == "" || req.PostId != rec.PostID {
		writeActionResponse(w, "This button doesn't belong to that alert.")
		return
	}
	if rec.Resolved {
		writeActionResponse(w, "This alert is already resolved.")
		return
	}

	var reply string
	switch action {
	case "ack":
		if rec.AckBy != "" {
			writeActionResponse(w, fmt.Sprintf("Already acknowledged by @%s.", rec.AckBy))
			return
		}
		rec.AckBy, rec.AckAt = user.Username, time.Now()
		reply = fmt.Sprintf("👀 @%s acknowledged this alert", user.Username)

	case "silence1h", "silence24h":
		client := p.amClient()
		if client == nil {
			writeActionResponse(w, "Silencing needs the Alertmanager URL in the plugin settings.")
			return
		}
		hours, _ := req.Context["hours"].(float64)
		if hours <= 0 {
			hours = 1
		}
		until := time.Now().Add(time.Duration(hours * float64(time.Hour)))
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		id, err := client.Silence(ctx, rec.Labels, until, user.Username, "Silenced from Mattermost (ChatOps)")
		if err != nil {
			p.API.LogError("Creating silence failed", "fingerprint", fp, "error", err.Error())
			writeActionResponse(w, "Creating the silence failed: "+err.Error())
			return
		}
		rec.SilenceID, rec.SilencedBy, rec.SilencedTill = id, user.Username, until
		reply = fmt.Sprintf("🔕 @%s silenced this alert until %s", user.Username, p.renderCtx().fmtTime(until))

	case "unsilence":
		client := p.amClient()
		if client == nil || rec.SilenceID == "" {
			writeActionResponse(w, "This alert isn't silenced.")
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := client.ExpireSilence(ctx, rec.SilenceID); err != nil {
			p.API.LogError("Expiring silence failed", "silence_id", rec.SilenceID, "error", err.Error())
			writeActionResponse(w, "Ending the silence failed: "+err.Error())
			return
		}
		rec.SilenceID, rec.SilencedBy, rec.SilencedTill = "", "", time.Time{}
		reply = fmt.Sprintf("🔔 @%s ended the silence", user.Username)

	default:
		writeActionResponse(w, "Unknown action.")
		return
	}

	if err := p.saveRecord(rec); err != nil {
		p.API.LogError("Saving alert failed", "fingerprint", fp, "error", err.Error())
		writeActionResponse(w, "Saving failed, please try again.")
		return
	}
	if err := p.updateAlertPost(rec); err != nil {
		p.API.LogWarn("Updating alert post failed", "fingerprint", fp, "error", err.Error())
	}
	p.reply(rec, reply)
	if err := p.refreshOverview(); err != nil {
		p.API.LogError("Refreshing overview failed", "error", err.Error())
	}
	writeActionResponse(w, "")
}
