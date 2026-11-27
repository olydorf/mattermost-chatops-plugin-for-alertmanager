package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWebhookTokenFromEnvWins(t *testing.T) {
	cfg := &configuration{WebhookToken: "from-settings"}
	if got := cfg.webhookToken(); got != "from-settings" {
		t.Errorf("without env: got %q", got)
	}
	t.Setenv(envWebhookToken, "from-env")
	if got := cfg.webhookToken(); got != "from-env" {
		t.Errorf("with env: got %q", got)
	}
}

func TestAlertmanagerBasicAuth(t *testing.T) {
	var gotUser, gotPass string
	var gotAuth bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUser, gotPass, gotAuth = r.BasicAuth()
		_, _ = w.Write([]byte("[]"))
	}))
	defer srv.Close()

	t.Setenv(envAlertmanagerPassword, "s3cret")
	cfg := &configuration{AlertmanagerURL: srv.URL + "/alertmanager/", AlertmanagerUsername: "chatops"}
	client := newAMClient(cfg.alertmanagerURL())
	client.user, client.password = cfg.alertmanagerAuth()
	if _, err := client.ActiveAlerts(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !gotAuth || gotUser != "chatops" || gotPass != "s3cret" {
		t.Errorf("basic auth: ok=%v user=%q pass=%q", gotAuth, gotUser, gotPass)
	}

	cfg.AlertmanagerUsername = ""
	client = newAMClient(cfg.alertmanagerURL())
	client.user, client.password = cfg.alertmanagerAuth()
	if _, err := client.ActiveAlerts(context.Background()); err != nil {
		t.Fatal(err)
	}
	if gotAuth {
		t.Errorf("sent basic auth without a username")
	}
}
