package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest"
)

// The mock fails the test on any call it wasn't told about, e.g. saving the alert.
func newTestPlugin(t *testing.T) (*Plugin, *plugintest.API) {
	api := &plugintest.API{}
	t.Cleanup(func() { api.AssertExpectations(t) })
	p := &Plugin{channelID: "alerts-channel", botUserID: "bot"}
	p.SetAPI(api)
	return p, api
}

func clickButton(t *testing.T, p *Plugin, userID, postID, action, fp string) string {
	body, _ := json.Marshal(model.PostActionIntegrationRequest{
		PostId:  postID,
		Context: map[string]any{"action": action, "fingerprint": fp},
	})
	r := httptest.NewRequest(http.MethodPost, "/action", strings.NewReader(string(body)))
	r.Header.Set("Mattermost-User-Id", userID)
	w := httptest.NewRecorder()
	p.handleAction(w, r)
	var resp model.PostActionIntegrationResponse
	_ = json.NewDecoder(w.Body).Decode(&resp)
	return resp.EphemeralText
}

func TestActionRefusedForNonMembers(t *testing.T) {
	p, api := newTestPlugin(t)
	api.On("GetUser", "eve").Return(&model.User{Id: "eve", Username: "eve"}, nil)
	api.On("GetChannelMember", "alerts-channel", "eve").
		Return(nil, model.NewAppError("GetChannelMember", "not_found", nil, "", http.StatusNotFound))

	if got := clickButton(t, p, "eve", "post1", "silence24h", "fp1"); !strings.Contains(got, "Only members") {
		t.Errorf("non-member got %q", got)
	}
}

func TestActionRefusedForAnotherAlertsPost(t *testing.T) {
	p, api := newTestPlugin(t)
	api.On("GetUser", "marco").Return(&model.User{Id: "marco", Username: "marco"}, nil)
	api.On("GetChannelMember", "alerts-channel", "marco").Return(&model.ChannelMember{}, nil)
	rec, _ := json.Marshal(&alertRecord{Fingerprint: "fp1", PostID: "post1", Labels: map[string]string{"alertname": "X"}})
	api.On("KVGet", alertKeyPrefix+"fp1").Return(rec, nil)

	if got := clickButton(t, p, "marco", "post-of-other-alert", "ack", "fp1"); !strings.Contains(got, "doesn't belong") {
		t.Errorf("mismatched post got %q", got)
	}
}

func TestWebhookTokenOnlyFromHeader(t *testing.T) {
	t.Setenv(envWebhookToken, "")
	p := &Plugin{configuration: &configuration{WebhookToken: "s3cret"}}
	cases := []struct {
		name, url, auth string
		want            bool
	}{
		{"bearer header", "/webhook", "Bearer s3cret", true},
		{"wrong token", "/webhook", "Bearer nope", false},
		{"token in URL", "/webhook?token=s3cret", "", false},
		{"no scheme", "/webhook", "s3cret", false},
	}
	for _, c := range cases {
		r := httptest.NewRequest(http.MethodPost, c.url, nil)
		if c.auth != "" {
			r.Header.Set("Authorization", c.auth)
		}
		if got := p.tokenValid(r); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
