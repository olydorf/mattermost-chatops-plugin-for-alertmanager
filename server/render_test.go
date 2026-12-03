package main

import (
	"strings"
	"testing"
	"time"
)

func testCtx(now time.Time) renderContext {
	return renderContext{now: now, loc: time.UTC, siteURL: "https://mm.example.org", teamName: "it", silenceEnabled: true}
}

func rec(fp, name, sev, summary string, started time.Time) *alertRecord {
	return &alertRecord{
		Fingerprint: fp,
		PostID:      "post" + fp,
		Labels:      map[string]string{"alertname": name, "severity": sev, "instance": "server-0" + fp, "__alert_rule_uid__": "x"},
		Annotations: map[string]string{"summary": summary, "description": "Checks " + name},
		StartsAt:    started,
	}
}

func TestOverviewEmpty(t *testing.T) {
	msg := overviewMessage(nil, testCtx(time.Now()))
	if !strings.Contains(msg, "No open alerts") {
		t.Fatalf("empty overview: %q", msg)
	}
}

func TestOverviewOrderAndEscaping(t *testing.T) {
	now := time.Date(2026, 11, 26, 18, 0, 0, 0, time.UTC)
	warnOld := rec("1", "Disk Usage", "warning", "Disk | 91%", now.Add(-3*time.Hour))
	crit := rec("2", "Monitor down", "critical", "wiki down", now.Add(-10*time.Minute))
	silencedCrit := rec("3", "Monitor down", "critical", "cloud down", now.Add(-time.Minute))
	silencedCrit.SilenceID, silencedCrit.SilencedBy, silencedCrit.SilencedTill = "s", "marco", now.Add(time.Hour)

	ctx := testCtx(now)
	ctx.tableLayout = true
	msg := overviewMessage([]*alertRecord{warnOld, silencedCrit, crit}, ctx)

	if !strings.Contains(msg, "Open alerts: 3 (1 critical)") {
		t.Errorf("header: %q", msg)
	}
	iCrit, iWarn, iSil := strings.Index(msg, "wiki down"), strings.Index(msg, "Disk"), strings.Index(msg, "cloud down")
	if !(iCrit < iWarn && iWarn < iSil) {
		t.Errorf("order critical < warning < silenced violated: %d %d %d", iCrit, iWarn, iSil)
	}
	if !strings.Contains(msg, `Disk \| 91%`) {
		t.Errorf("pipe not escaped: %q", msg)
	}
	if !strings.Contains(msg, "[Monitor down](https://mm.example.org/it/pl/post2)") {
		t.Errorf("permalink missing: %q", msg)
	}
	if !strings.Contains(msg, "(3h 0m)") {
		t.Errorf("duration missing: %q", msg)
	}
}

func TestOverviewList(t *testing.T) {
	now := time.Date(2026, 11, 26, 18, 0, 0, 0, time.UTC)
	crit := rec("2", "Monitor down", "critical", "wiki | down", now.Add(-10*time.Minute))
	crit.AckBy, crit.AckAt = "marco", now.Add(-5*time.Minute)
	crit.SilenceID, crit.SilencedBy, crit.SilencedTill = "s", "marco", now.Add(time.Hour)
	warn := rec("1", "Disk Usage", "warning", "Disk Usage", now.Add(-3*time.Hour)) // summary = name

	msg := overviewMessage([]*alertRecord{warn, crit}, testCtx(now))

	want := "#### 🚨 Open alerts: 2\n\n" +
		"- 🟠 **[Disk Usage](https://mm.example.org/it/pl/post1)**\n" +
		"  since 26.11. 15:00 · 3h 0m\n" +
		"  🔥 firing\n" +
		"- 🔴 **[Monitor down](https://mm.example.org/it/pl/post2)**\n" +
		"  wiki | down\n" +
		"  since 26.11. 17:50 · 10m\n" +
		"  👀 marco 17:55\n" +
		"  🔕 until 19:00\n" +
		"\n_Updated 26.11. 18:00_"
	if msg != want {
		t.Errorf("list overview:\n got %q\nwant %q", msg, want)
	}
	if strings.Contains(msg, "@") {
		t.Errorf("overview mentions someone: %q", msg)
	}
}

func TestOverviewStaysWithinBudget(t *testing.T) {
	now := time.Now()
	for _, table := range []bool{false, true} {
		var recs []*alertRecord
		for i := 0; i < 400; i++ {
			recs = append(recs, rec(string(rune('a'+i%26))+strings.Repeat("x", i%7), "Rule", "warning", strings.Repeat("long summary text ", 20), now))
		}
		ctx := testCtx(now)
		ctx.tableLayout = table
		msg := overviewMessage(recs, ctx)
		if len(msg) > overviewBudget {
			t.Fatalf("table=%v: overview is %d bytes, budget %d", table, len(msg), overviewBudget)
		}
		if !strings.Contains(msg, "more, see the alert posts_") {
			t.Errorf("table=%v: truncation note missing", table)
		}
	}
}

func TestAlertAttachmentStates(t *testing.T) {
	now := time.Now()
	ctx := testCtx(now)
	r := rec("1", "CPU Usage", "critical", "CPU over 90% on server-01", now.Add(-time.Hour))

	att := alertAttachment(r, ctx)
	if msg := alertMessage(r, ctx); msg != "🔴 **Firing:** CPU Usage: CPU over 90% on server-01 · @channel" {
		t.Errorf("firing message %q", msg)
	}
	if att.Color != colorCritical || att.Title != "🔥 Firing: CPU Usage · CPU over 90% on server-01" || att.Text != "Checks CPU Usage" {
		t.Errorf("firing: color %s title %q text %q", att.Color, att.Title, att.Text)
	}
	if len(att.Actions) != 3 {
		t.Errorf("firing: want ack + 2 silence buttons, got %d", len(att.Actions))
	}
	var titles []string
	for _, f := range att.Fields {
		titles = append(titles, f.Title)
	}
	if got := strings.Join(titles, ","); got != "Severity,Since" {
		t.Errorf("fields: got %s, want Severity,Since (no labels)", got)
	}

	r.AckBy, r.AckAt = "marco", now
	att = alertAttachment(r, ctx)
	if len(att.Actions) != 2 {
		t.Errorf("acknowledged: want 2 silence buttons, got %d", len(att.Actions))
	}

	r.Resolved, r.ResolvedAt = true, now
	att = alertAttachment(r, ctx)
	if msg := alertMessage(r, ctx); att.Color != colorResolved || len(att.Actions) != 0 || msg != "✅ **Resolved:** CPU Usage" || !strings.HasPrefix(att.Title, "✅ Resolved: CPU Usage · ") {
		t.Errorf("resolved: color %s actions %d message %q title %q", att.Color, len(att.Actions), msg, att.Title)
	}
}

func TestNoSilenceButtonsWithoutAlertmanager(t *testing.T) {
	ctx := testCtx(time.Now())
	ctx.silenceEnabled = false
	att := alertAttachment(rec("1", "X", "warning", "s", time.Now()), ctx)
	if len(att.Actions) != 1 || att.Actions[0].Id != "ack" {
		t.Errorf("want only the ack button, got %d actions", len(att.Actions))
	}
}

func TestStatusAckAndSilence(t *testing.T) {
	now := time.Date(2026, 11, 26, 18, 40, 0, 0, time.UTC)
	ctx := testCtx(now)
	r := rec("1", "Monitor down", "critical", "wiki down", now.Add(-time.Hour))
	r.AckBy, r.AckAt = "admin", now.Add(-6*time.Minute)
	r.SilenceID, r.SilencedBy, r.SilencedTill = "s", "admin", now.Add(time.Hour)

	if got, want := statusLine(r, ctx), "👀 acknowledged by @admin at 26.11. 18:34\n🔕 silenced by @admin until 26.11. 19:40"; got != want {
		t.Errorf("post status:\n got %q\nwant %q", got, want)
	}
	if got, want := statusCell(r, ctx), "👀 admin 18:34 · 🔕 until 19:40"; got != want {
		t.Errorf("table status: got %q want %q", got, want)
	}
	r.SilencedTill = now.Add(30 * time.Hour)
	if got := statusCell(r, ctx); !strings.Contains(got, "until 28.11. 00:40") {
		t.Errorf("silence ending another day needs its date: %q", got)
	}
}

func TestMentions(t *testing.T) {
	now := time.Now()
	cases := []struct {
		setting, severity string
		want              bool
	}{
		{"", "critical", true}, {"", "warning", false},
		{"critical", "critical", true}, {"critical", "warning", false},
		{"all", "warning", true}, {"all", "", true},
		{"none", "critical", false},
	}
	for _, c := range cases {
		ctx := testCtx(now)
		ctx.firingMention, ctx.resolvedMention = c.setting, c.setting
		r := rec("1", "X", c.severity, "s", now.Add(-time.Minute))

		firing := alertMessage(r, ctx)
		if got := strings.HasSuffix(firing, " · @channel"); got != c.want {
			t.Errorf("firing setting=%q severity=%q: %q", c.setting, c.severity, firing)
		}
		r.Resolved, r.ResolvedAt = true, now
		reply := resolvedReply(r, ctx)
		if got := strings.HasSuffix(reply, " · @channel"); got != c.want {
			t.Errorf("resolved setting=%q severity=%q: %q", c.setting, c.severity, reply)
		}
		if strings.Contains(alertMessage(r, ctx), "@channel") {
			t.Errorf("resolved post still mentions: %q", alertMessage(r, ctx))
		}
	}
}

func TestMentionDropsOnceSomeoneTakesIt(t *testing.T) {
	now := time.Now()
	ctx := testCtx(now)
	r := rec("1", "Monitor down", "critical", "wiki down", now.Add(-time.Minute))
	r.AckBy, r.AckAt = "marco", now
	if msg := alertMessage(r, ctx); strings.Contains(msg, "@channel") {
		t.Errorf("acknowledged alert still mentions: %q", msg)
	}
	r.AckBy = ""
	r.SilenceID, r.SilencedBy, r.SilencedTill = "s", "marco", now.Add(time.Hour)
	if msg := alertMessage(r, ctx); strings.Contains(msg, "@channel") {
		t.Errorf("silenced alert still mentions: %q", msg)
	}
}

func TestResolvedReplyText(t *testing.T) {
	now := time.Now()
	ctx := testCtx(now)
	ctx.resolvedMention = "none"
	r := rec("1", "X", "warning", "s", now.Add(-2*time.Hour))
	r.Resolved, r.ResolvedAt, r.ResolvedNote = true, now, "no longer active in Alertmanager"
	if got, want := resolvedReply(r, ctx), "✅ **Resolved:** X: s · after 2h 0m (no longer active in Alertmanager)"; got != want {
		t.Errorf("got %q want %q", got, want)
	}

	ctx.resolvedMention = "all"
	r = rec("2", "Monitor down", "critical", "Monitor down", now.Add(-9*time.Minute))
	r.Resolved, r.ResolvedAt = true, now
	if got, want := resolvedReply(r, ctx), "✅ **Resolved:** Monitor down · after 9m · @channel"; got != want {
		t.Errorf("summary equal to name: got %q want %q", got, want)
	}
}
