package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mattermost/mattermost/server/public/model"
)

const (
	colorCritical = "#d24b4e"
	colorWarning  = "#ffbc1f"
	colorInfo     = "#2389d7"
	colorResolved = "#3db887"
	colorSilenced = "#8f8f8f"

	// Below Mattermost's default MaxPostSize (16383), leaving room for header and footer.
	overviewBudget  = 15000
	summaryMaxRunes = 140
)

type renderContext struct {
	now             time.Time
	loc             *time.Location
	siteURL         string
	teamName        string
	silenceEnabled  bool
	tableLayout     bool // overview as a Markdown table instead of a list
	firingMention   string
	resolvedMention string
}

const channelMention = "@channel"

// mentionFor reports whether a mention setting ("critical", "all", "none") covers an
// alert of this severity. Empty or unknown settings count as "critical".
func mentionFor(setting, severity string) bool {
	switch setting {
	case "all":
		return true
	case "none":
		return false
	default:
		return severity == "critical"
	}
}

func (rc renderContext) fmtTime(t time.Time) string {
	return t.In(rc.loc).Format("02.01. 15:04")
}

func severityRank(sev string) int {
	switch sev {
	case "critical":
		return 0
	case "warning":
		return 1
	default:
		return 2
	}
}

func severityIcon(sev string) string {
	switch sev {
	case "critical":
		return "🔴"
	case "warning":
		return "🟠"
	default:
		return "🔵"
	}
}

func severityColor(sev string) string {
	switch sev {
	case "critical":
		return colorCritical
	case "warning":
		return colorWarning
	default:
		return colorInfo
	}
}

func humanDuration(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "<1m"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh %dm", int(d.Hours()), int(d.Minutes())%60)
	default:
		return fmt.Sprintf("%dd %dh", int(d.Hours())/24, int(d.Hours())%24)
	}
}

func summaryOf(rec *alertRecord) string {
	if s := strings.TrimSpace(rec.Annotations["summary"]); s != "" {
		return s
	}
	if d := strings.TrimSpace(rec.Annotations["description"]); d != "" {
		return d
	}
	return rec.name()
}

// statusLine describes acknowledgement and silence, one per line, or "" when neither applies.
func statusLine(rec *alertRecord, rc renderContext) string {
	var parts []string
	if rec.AckBy != "" {
		parts = append(parts, fmt.Sprintf("👀 acknowledged by @%s at %s", rec.AckBy, rc.fmtTime(rec.AckAt)))
	}
	if rec.silenced(rc.now) {
		parts = append(parts, fmt.Sprintf("🔕 silenced by @%s until %s", rec.SilencedBy, rc.fmtTime(rec.SilencedTill)))
	}
	return strings.Join(parts, "\n")
}

// statusCell is statusLine for a table cell: Markdown tables can't break lines, so it stays short.
func statusCell(rec *alertRecord, rc renderContext) string {
	return strings.Join(overviewStatus(rec, rc), " · ")
}

// overviewStatus is the short status for the overview. Usernames go without "@":
// the overview is no place for mentions.
func overviewStatus(rec *alertRecord, rc renderContext) []string {
	var parts []string
	if rec.AckBy != "" {
		parts = append(parts, fmt.Sprintf("👀 %s %s", rec.AckBy, rc.fmtShort(rec.AckAt)))
	}
	if rec.silenced(rc.now) {
		parts = append(parts, "🔕 until "+rc.fmtShort(rec.SilencedTill))
	}
	if len(parts) == 0 {
		return []string{"🔥 firing"}
	}
	return parts
}

// fmtShort leaves out the date for times today.
func (rc renderContext) fmtShort(t time.Time) string {
	lt, ln := t.In(rc.loc), rc.now.In(rc.loc)
	if lt.YearDay() == ln.YearDay() && lt.Year() == ln.Year() {
		return lt.Format("15:04")
	}
	return rc.fmtTime(t)
}

func button(id, name, style, fp string, extra map[string]any) *model.PostAction {
	ctx := map[string]any{"action": id, "fingerprint": fp}
	for k, v := range extra {
		ctx[k] = v
	}
	return &model.PostAction{
		Id:    id,
		Name:  name,
		Type:  model.PostActionTypeButton,
		Style: style,
		Integration: &model.PostActionIntegration{
			URL:     "/plugins/" + pluginID + "/action",
			Context: ctx,
		},
	}
}

// alertAttachment renders one alert as a message attachment, with buttons while it is open.
func alertAttachment(rec *alertRecord, rc renderContext) *model.MessageAttachment {
	att := &model.MessageAttachment{
		Fallback:  fmt.Sprintf("%s: %s", rec.name(), summaryOf(rec)),
		TitleLink: rec.GeneratorURL,
	}

	status := "🔥 Firing"
	switch {
	case rec.Resolved:
		att.Color, status = colorResolved, "✅ Resolved"
	case rec.silenced(rc.now):
		att.Color, status = colorSilenced, "🔕 Silenced"
	default:
		att.Color = severityColor(rec.severity())
	}
	att.Title = fmt.Sprintf("%s: %s", status, rec.name())
	if s := summaryOf(rec); s != rec.name() {
		att.Title += " · " + s
	}

	// The summary is in the title; the text adds the description.
	if d := strings.TrimSpace(rec.Annotations["description"]); d != "" && d != summaryOf(rec) {
		att.Text = d
	}

	if sev := rec.severity(); sev != "" {
		att.Fields = append(att.Fields, &model.MessageAttachmentField{Title: "Severity", Value: severityIcon(sev) + " " + sev, Short: true})
	}
	if folder := rec.Labels["grafana_folder"]; folder != "" {
		att.Fields = append(att.Fields, &model.MessageAttachmentField{Title: "Folder", Value: folder, Short: true})
	}
	att.Fields = append(att.Fields, &model.MessageAttachmentField{Title: "Since", Value: rc.fmtTime(rec.StartsAt), Short: true})
	if rec.Resolved {
		value := fmt.Sprintf("%s (after %s)", rc.fmtTime(rec.ResolvedAt), humanDuration(rec.ResolvedAt.Sub(rec.StartsAt)))
		if rec.ResolvedNote != "" {
			value += "\n" + rec.ResolvedNote
		}
		att.Fields = append(att.Fields, &model.MessageAttachmentField{Title: "Resolved", Value: value, Short: true})
	}
	if s := statusLine(rec, rc); s != "" {
		att.Fields = append(att.Fields, &model.MessageAttachmentField{Title: "Status", Value: s})
	}

	if rec.Resolved {
		return att
	}
	if rec.AckBy == "" {
		att.Actions = append(att.Actions, button("ack", "👀 Acknowledge", "primary", rec.Fingerprint, nil))
	}
	if rc.silenceEnabled {
		if rec.silenced(rc.now) {
			att.Actions = append(att.Actions, button("unsilence", "🔔 Unsilence", "default", rec.Fingerprint, nil))
		} else {
			att.Actions = append(att.Actions,
				button("silence1h", "🔕 Silence 1h", "default", rec.Fingerprint, map[string]any{"hours": 1}),
				button("silence24h", "🔕 Silence 24h", "default", rec.Fingerprint, map[string]any{"hours": 24}),
			)
		}
	}
	return att
}

// oneLine collapses whitespace and shortens s for the overview.
func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > summaryMaxRunes {
		s = string([]rune(s)[:summaryMaxRunes-1]) + "…"
	}
	return s
}

func tableCell(s string) string {
	return strings.ReplaceAll(oneLine(s), "|", `\|`)
}

func sortForOverview(recs []*alertRecord, now time.Time) {
	sort.SliceStable(recs, func(i, j int) bool {
		a, b := recs[i], recs[j]
		if as, bs := a.silenced(now), b.silenced(now); as != bs {
			return !as
		}
		if ar, br := severityRank(a.severity()), severityRank(b.severity()); ar != br {
			return ar < br
		}
		return a.StartsAt.After(b.StartsAt)
	})
}

// overviewMessage renders the pinned overview: a Markdown table of open alerts.
func overviewMessage(recs []*alertRecord, rc renderContext) string {
	footer := fmt.Sprintf("\n_Updated %s_", rc.fmtTime(rc.now))
	if len(recs) == 0 {
		return "#### ✅ No open alerts" + footer
	}
	sortForOverview(recs, rc.now)

	critical := 0
	for _, r := range recs {
		if r.severity() == "critical" && !r.silenced(rc.now) {
			critical++
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "#### 🚨 Open alerts: %d", len(recs))
	if critical > 0 {
		fmt.Fprintf(&b, " (%d critical)", critical)
	}
	b.WriteString("\n\n")
	if rc.tableLayout {
		b.WriteString("| | Alert | Summary | Since | Status |\n|:--|:--|:--|:--|:--|\n")
	}

	for i, r := range recs {
		var entry string
		if rc.tableLayout {
			entry = fmt.Sprintf("| %s | %s | %s | %s (%s) | %s |\n",
				severityIcon(r.severity()), alertLink(tableCell(r.name()), r, rc), tableCell(summaryOf(r)),
				rc.fmtTime(r.StartsAt), humanDuration(rc.now.Sub(r.StartsAt)), tableCell(statusCell(r, rc)))
		} else {
			// One short line per fact, so nothing wraps mid-line on a phone screen.
			lines := []string{severityIcon(r.severity()) + " **" + alertLink(oneLine(r.name()), r, rc) + "**"}
			if s := oneLine(summaryOf(r)); s != oneLine(r.name()) {
				lines = append(lines, s)
			}
			lines = append(lines, fmt.Sprintf("since %s · %s", rc.fmtTime(r.StartsAt), humanDuration(rc.now.Sub(r.StartsAt))))
			lines = append(lines, overviewStatus(r, rc)...)
			entry = "- " + strings.Join(lines, "\n  ") + "\n"
		}
		if b.Len()+len(entry)+len(footer)+64 > overviewBudget {
			fmt.Fprintf(&b, "\n_…and %d more, see the alert posts_", len(recs)-i)
			break
		}
		b.WriteString(entry)
	}
	b.WriteString(footer)
	return b.String()
}

// alertLink links an alert's name to its post.
func alertLink(name string, r *alertRecord, rc renderContext) string {
	if r.PostID == "" {
		return name
	}
	return fmt.Sprintf("[%s](%s/%s/pl/%s)", name, rc.siteURL, rc.teamName, r.PostID)
}
