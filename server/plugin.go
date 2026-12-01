package main

import (
	"crypto/subtle"
	_ "embed"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	_ "time/tzdata" // the server image may lack zoneinfo

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/pluginapi"
)

// Profile picture of Alert Bot, set at every start. Source: assets/alert-bot.svg.
//
//go:embed assets/alert-bot.png
var botIcon []byte

const (
	pluginID     = "chatops"
	syncInterval = 5 * time.Minute
)

type Plugin struct {
	plugin.MattermostPlugin

	configLock    sync.RWMutex
	configuration *configuration

	// mu serializes every change to alert state and posts.
	mu                sync.Mutex
	botUserID         string
	channelID         string
	overviewChannelID string // empty: overview disabled
	teamName          string
	// Syncs in a row in which Alertmanager didn't hold an open alert, by fingerprint.
	missing map[string]int

	stop chan struct{}
	done chan struct{}
}

func (p *Plugin) OnActivate() error {
	client := pluginapi.NewClient(p.API, p.Driver)
	botID, err := client.Bot.EnsureBot(&model.Bot{
		Username:    "alert-bot",
		DisplayName: "Alert Bot",
		Description: "Posts Alertmanager alerts and keeps the open-alerts overview.",
	}, pluginapi.ProfileImageBytes(botIcon))
	if err != nil {
		return fmt.Errorf("ensure bot: %w", err)
	}
	p.botUserID = botID

	if err := p.resolveChannel(); err != nil {
		p.API.LogWarn("Alert channel not available yet; set Team and Channel in the plugin settings", "error", err.Error())
	}

	p.stop = make(chan struct{})
	p.done = make(chan struct{})
	go p.syncLoop()
	return nil
}

func (p *Plugin) OnDeactivate() error {
	if p.stop != nil {
		close(p.stop)
		<-p.done
	}
	return nil
}

// resolveChannel looks up the configured team, alert channel and overview channel and makes the bot a member.
func (p *Plugin) resolveChannel() error {
	cfg := p.getConfiguration()
	if cfg.TeamName == "" || cfg.ChannelName == "" {
		return errors.New("team or channel not configured")
	}
	team, appErr := p.API.GetTeamByName(cfg.TeamName)
	if appErr != nil {
		return fmt.Errorf("team %q: %w", cfg.TeamName, appErr)
	}
	if _, appErr := p.API.CreateTeamMember(team.Id, p.botUserID); appErr != nil {
		return fmt.Errorf("add bot to team: %w", appErr)
	}
	channelID, err := p.joinChannel(team.Id, cfg.ChannelName)
	if err != nil {
		return err
	}
	overviewID := ""
	if name := strings.TrimSpace(cfg.OverviewChannelName); name != "" {
		if overviewID, err = p.joinChannel(team.Id, name); err != nil {
			return err
		}
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	p.channelID = channelID
	p.overviewChannelID = overviewID
	p.teamName = team.Name
	return nil
}

func (p *Plugin) joinChannel(teamID, name string) (string, error) {
	channel, appErr := p.API.GetChannelByName(teamID, name, false)
	if appErr != nil {
		return "", fmt.Errorf("channel %q: %w", name, appErr)
	}
	if _, appErr := p.API.AddChannelMember(channel.Id, p.botUserID); appErr != nil {
		return "", fmt.Errorf("add bot to channel %q: %w", name, appErr)
	}
	return channel.Id, nil
}

func (p *Plugin) ServeHTTP(_ *plugin.Context, w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/webhook":
		p.handleWebhook(w, r)
	case "/action":
		p.handleAction(w, r)
	default:
		http.NotFound(w, r)
	}
}

// tokenValid checks "Authorization: Bearer <token>". Only the header counts: a token in
// the URL would end up in reverse proxy access logs.
func (p *Plugin) tokenValid(r *http.Request) bool {
	want := p.getConfiguration().webhookToken()
	got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return ok && want != "" && subtle.ConstantTimeCompare([]byte(want), []byte(got)) == 1
}

func (p *Plugin) renderCtx() renderContext {
	cfg := p.getConfiguration()
	siteURL := ""
	if s := p.API.GetConfig().ServiceSettings.SiteURL; s != nil {
		siteURL = *s
	}
	return renderContext{
		now:             time.Now(),
		loc:             cfg.location(),
		siteURL:         siteURL,
		teamName:        p.teamName,
		silenceEnabled:  cfg.alertmanagerURL() != "",
		tableLayout:     strings.TrimSpace(cfg.OverviewLayout) == "table",
		firingMention:   strings.TrimSpace(cfg.FiringMention),
		resolvedMention: strings.TrimSpace(cfg.ResolvedMention),
	}
}

func (p *Plugin) amClient() *amClient {
	cfg := p.getConfiguration()
	u := cfg.alertmanagerURL()
	if u == "" {
		return nil
	}
	client := newAMClient(u)
	client.user, client.password = cfg.alertmanagerAuth()
	return client
}

func (p *Plugin) syncLoop() {
	defer close(p.done)
	ticker := time.NewTicker(syncInterval)
	defer ticker.Stop()
	p.rerenderOpenPosts()
	p.sync()
	for {
		select {
		case <-p.stop:
			return
		case <-ticker.C:
			p.sync()
		}
	}
}

// sync closes alerts Alertmanager no longer holds, ends expired silences and refreshes the overview.
func (p *Plugin) sync() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.channelID == "" {
		return
	}
	if err := p.reconcile(); err != nil {
		p.API.LogWarn("Sync with Alertmanager failed", "error", err.Error())
	}
	if err := p.endExpiredSilences(); err != nil {
		p.API.LogWarn("Ending expired silences failed", "error", err.Error())
	}
	if err := p.refreshOverview(); err != nil {
		p.API.LogError("Refreshing overview failed", "error", err.Error())
	}
	p.sweepOverviewChannel()
}
