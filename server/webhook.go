package main

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"time"
)

const maxWebhookBody = 4 << 20

func (p *Plugin) handleWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !p.tokenValid(r) {
		http.Error(w, "invalid token", http.StatusUnauthorized)
		return
	}
	var msg webhookMessage
	if err := json.NewDecoder(io.LimitReader(r.Body, maxWebhookBody)).Decode(&msg); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.channelID == "" {
		// 503 makes Alertmanager retry once the channel is configured.
		http.Error(w, "alert channel not configured", http.StatusServiceUnavailable)
		return
	}

	failed := false
	for _, alert := range msg.Alerts {
		if alert.Fingerprint == "" {
			continue
		}
		var err error
		if alert.Status == "resolved" {
			err = p.handleResolved(alert)
		} else {
			err = p.handleFiring(alert)
		}
		if err != nil {
			failed = true
			p.API.LogError("Handling alert failed", "fingerprint", alert.Fingerprint, "status", alert.Status, "error", err.Error())
		}
	}
	if err := p.refreshOverview(); err != nil {
		p.API.LogError("Refreshing overview failed", "error", err.Error())
	}
	if failed {
		http.Error(w, "some alerts failed", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// handleFiring posts a new alert, or refreshes the existing post when a repeat notification changes it.
func (p *Plugin) handleFiring(alert webhookAlert) error {
	rec, err := p.getRecord(alert.Fingerprint)
	if err != nil {
		return err
	}
	if rec != nil && !rec.Resolved {
		if maps.Equal(rec.Annotations, alert.Annotations) && maps.Equal(rec.Labels, alert.Labels) {
			return nil
		}
		rec.Labels, rec.Annotations, rec.GeneratorURL = alert.Labels, alert.Annotations, alert.GeneratorURL
		if err := p.updateAlertPost(rec); err != nil {
			return err
		}
		return p.saveRecord(rec)
	}

	rec = &alertRecord{
		Fingerprint:  alert.Fingerprint,
		Labels:       alert.Labels,
		Annotations:  alert.Annotations,
		StartsAt:     alert.StartsAt,
		GeneratorURL: alert.GeneratorURL,
	}
	if rec.StartsAt.IsZero() {
		rec.StartsAt = time.Now()
	}
	if err := p.createAlertPost(rec); err != nil {
		return err
	}
	return p.saveRecord(rec)
}

func (p *Plugin) handleResolved(alert webhookAlert) error {
	rec, err := p.getRecord(alert.Fingerprint)
	if err != nil {
		return err
	}
	if rec == nil || rec.Resolved {
		return nil
	}
	at := alert.EndsAt
	if at.IsZero() || at.After(time.Now()) {
		at = time.Now()
	}
	return p.resolve(rec, at, "")
}
