package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// webhookMessage is Alertmanager's webhook payload (version 4).
type webhookMessage struct {
	Version     string         `json:"version"`
	Status      string         `json:"status"`
	Receiver    string         `json:"receiver"`
	ExternalURL string         `json:"externalURL"`
	Alerts      []webhookAlert `json:"alerts"`
}

type webhookAlert struct {
	Status       string            `json:"status"`
	Labels       map[string]string `json:"labels"`
	Annotations  map[string]string `json:"annotations"`
	StartsAt     time.Time         `json:"startsAt"`
	EndsAt       time.Time         `json:"endsAt"`
	GeneratorURL string            `json:"generatorURL"`
	Fingerprint  string            `json:"fingerprint"`
}

// apiAlert is an alert from Alertmanager's API v2 (GET /api/v2/alerts).
type apiAlert struct {
	Fingerprint  string            `json:"fingerprint"`
	Labels       map[string]string `json:"labels"`
	Annotations  map[string]string `json:"annotations"`
	StartsAt     time.Time         `json:"startsAt"`
	GeneratorURL string            `json:"generatorURL"`
	Status       struct {
		State      string   `json:"state"`
		SilencedBy []string `json:"silencedBy"`
	} `json:"status"`
}

type matcher struct {
	Name    string `json:"name"`
	Value   string `json:"value"`
	IsRegex bool   `json:"isRegex"`
	IsEqual bool   `json:"isEqual"`
}

type silence struct {
	Matchers  []matcher `json:"matchers"`
	StartsAt  time.Time `json:"startsAt"`
	EndsAt    time.Time `json:"endsAt"`
	CreatedBy string    `json:"createdBy"`
	Comment   string    `json:"comment"`
}

type amClient struct {
	baseURL  string
	user     string // basic auth when set
	password string
	http     *http.Client
}

func newAMClient(baseURL string) *amClient {
	return &amClient{baseURL: baseURL, http: &http.Client{Timeout: 10 * time.Second}}
}

func (c *amClient) do(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.user != "" {
		req.SetBasicAuth(c.user, c.password)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("alertmanager %s %s: %s: %s", method, path, resp.Status, bytes.TrimSpace(msg))
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// ActiveAlerts returns every alert Alertmanager still holds, silenced and inhibited ones included.
func (c *amClient) ActiveAlerts(ctx context.Context) ([]apiAlert, error) {
	var alerts []apiAlert
	err := c.do(ctx, http.MethodGet, "/api/v2/alerts?active=true&silenced=true&inhibited=true&unprocessed=true", nil, &alerts)
	return alerts, err
}

// Silence silences exactly the given label set until end and returns the silence ID.
func (c *amClient) Silence(ctx context.Context, labels map[string]string, end time.Time, createdBy, comment string) (string, error) {
	s := silence{StartsAt: time.Now().UTC(), EndsAt: end.UTC(), CreatedBy: createdBy, Comment: comment}
	for name, value := range labels {
		s.Matchers = append(s.Matchers, matcher{Name: name, Value: value, IsEqual: true})
	}
	var out struct {
		SilenceID string `json:"silenceID"`
	}
	if err := c.do(ctx, http.MethodPost, "/api/v2/silences", s, &out); err != nil {
		return "", err
	}
	return out.SilenceID, nil
}

// ExpireSilence ends a silence early.
func (c *amClient) ExpireSilence(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/api/v2/silence/"+id, nil, nil)
}
