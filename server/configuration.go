package main

import (
	"strings"
	"time"
)

type configuration struct {
	TeamName            string
	ChannelName         string
	OverviewChannelName string
	WebhookToken        string
	AlertmanagerURL     string
	Timezone            string
}

func (c *configuration) alertmanagerURL() string {
	return strings.TrimRight(strings.TrimSpace(c.AlertmanagerURL), "/")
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
