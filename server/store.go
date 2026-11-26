package main

import (
	"encoding/json"
	"fmt"
	"time"
)

const (
	keyOpenIndex    = "open_alerts"
	keyOverviewPost = "overview_post"
	alertKeyPrefix  = "alert_"
	// Resolved records stay this long so late button clicks still find their alert.
	resolvedRetention = 7 * 24 * time.Hour
)

type alertRecord struct {
	Fingerprint  string            `json:"fingerprint"`
	PostID       string            `json:"post_id"`
	Labels       map[string]string `json:"labels"`
	Annotations  map[string]string `json:"annotations"`
	StartsAt     time.Time         `json:"starts_at"`
	GeneratorURL string            `json:"generator_url"`
	Resolved     bool              `json:"resolved"`
	ResolvedAt   time.Time         `json:"resolved_at,omitempty"`
	ResolvedNote string            `json:"resolved_note,omitempty"`
	AckBy        string            `json:"ack_by,omitempty"`
	AckAt        time.Time         `json:"ack_at,omitempty"`
	SilenceID    string            `json:"silence_id,omitempty"`
	SilencedBy   string            `json:"silenced_by,omitempty"`
	SilencedTill time.Time         `json:"silenced_till,omitempty"`
}

func (r *alertRecord) name() string     { return r.Labels["alertname"] }
func (r *alertRecord) severity() string { return r.Labels["severity"] }

func (r *alertRecord) silenced(now time.Time) bool {
	return r.SilenceID != "" && now.Before(r.SilencedTill)
}

func (p *Plugin) getRecord(fp string) (*alertRecord, error) {
	data, appErr := p.API.KVGet(alertKeyPrefix + fp)
	if appErr != nil {
		return nil, appErr
	}
	if data == nil {
		return nil, nil
	}
	rec := new(alertRecord)
	if err := json.Unmarshal(data, rec); err != nil {
		return nil, fmt.Errorf("decode alert %s: %w", fp, err)
	}
	return rec, nil
}

func (p *Plugin) saveRecord(rec *alertRecord) error {
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	if rec.Resolved {
		if appErr := p.API.KVSetWithExpiry(alertKeyPrefix+rec.Fingerprint, data, int64(resolvedRetention.Seconds())); appErr != nil {
			return appErr
		}
		return p.removeOpen(rec.Fingerprint)
	}
	if appErr := p.API.KVSet(alertKeyPrefix+rec.Fingerprint, data); appErr != nil {
		return appErr
	}
	return p.addOpen(rec.Fingerprint)
}

func (p *Plugin) openFingerprints() ([]string, error) {
	data, appErr := p.API.KVGet(keyOpenIndex)
	if appErr != nil {
		return nil, appErr
	}
	var fps []string
	if data != nil {
		if err := json.Unmarshal(data, &fps); err != nil {
			return nil, err
		}
	}
	return fps, nil
}

func (p *Plugin) setOpen(fps []string) error {
	data, err := json.Marshal(fps)
	if err != nil {
		return err
	}
	if appErr := p.API.KVSet(keyOpenIndex, data); appErr != nil {
		return appErr
	}
	return nil
}

func (p *Plugin) addOpen(fp string) error {
	fps, err := p.openFingerprints()
	if err != nil {
		return err
	}
	for _, f := range fps {
		if f == fp {
			return nil
		}
	}
	return p.setOpen(append(fps, fp))
}

func (p *Plugin) removeOpen(fp string) error {
	fps, err := p.openFingerprints()
	if err != nil {
		return err
	}
	kept := fps[:0]
	for _, f := range fps {
		if f != fp {
			kept = append(kept, f)
		}
	}
	return p.setOpen(kept)
}

func (p *Plugin) openRecords() ([]*alertRecord, error) {
	fps, err := p.openFingerprints()
	if err != nil {
		return nil, err
	}
	recs := make([]*alertRecord, 0, len(fps))
	for _, fp := range fps {
		rec, err := p.getRecord(fp)
		if err != nil {
			return nil, err
		}
		if rec != nil && !rec.Resolved {
			recs = append(recs, rec)
		}
	}
	return recs, nil
}
