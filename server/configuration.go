package main

import (
	"os"
	"strings"
	"time"
)

// Secrets from the Mattermost server's environment win over the settings, so they can stay out of config.json.
const (
	envWebhookToken         = "CHATOPS_WEBHOOK_TOKEN"
	envAlertmanagerPassword = "CHATOPS_ALERTMANAGER_PASSWORD"
)

type configuration struct {
	TeamName                 string
	ChannelName              string
	OverviewChannelName      string
	WebhookToken             string
	AlertmanagerURL          string
	AlertmanagerUsername     string
	OverviewLayout           string // "list" (default) or "table"
	KeepOverviewChannelClean bool   // delete every post in the overview channel but the overview
	FiringMention            string // @channel on new alerts: "critical" (default), "all", "none"
	ResolvedMention          string // @channel in the resolve reply: "critical" (default), "all", "none"
	Timezone                 string
}

func (c *configuration) webhookToken() string {
	if t := os.Getenv(envWebhookToken); t != "" {
		return t
	}
	return c.WebhookToken
}

func (c *configuration) alertmanagerURL() string {
	return strings.TrimRight(strings.TrimSpace(c.AlertmanagerURL), "/")
}

// alertmanagerAuth returns the basic auth credentials, or "" for no auth.
func (c *configuration) alertmanagerAuth() (user, password string) {
	return strings.TrimSpace(c.AlertmanagerUsername), os.Getenv(envAlertmanagerPassword)
}

func (c *configuration) location() *time.Location {
	if loc, err := time.LoadLocation(strings.TrimSpace(c.Timezone)); err == nil && c.Timezone != "" {
		return loc
	}
	return time.UTC
}

func (p *Plugin) getConfiguration() *configuration {
	p.configLock.RLock()
	defer p.configLock.RUnlock()
	if p.configuration == nil {
		return &configuration{}
	}
	return p.configuration
}

// OnConfigurationChange loads the settings and, once active, re-resolves the channel.
func (p *Plugin) OnConfigurationChange() error {
	cfg := new(configuration)
	if err := p.API.LoadPluginConfiguration(cfg); err != nil {
		return err
	}
	p.configLock.Lock()
	p.configuration = cfg
	p.configLock.Unlock()

	if p.botUserID != "" {
		if err := p.resolveChannel(); err != nil {
			p.API.LogWarn("Alert channel not available", "error", err.Error())
		}
	}
	return nil
}
