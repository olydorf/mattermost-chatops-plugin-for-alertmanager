package main

import (
	"testing"
	"time"
)

func amAlert(fp, state string) apiAlert {
	a := apiAlert{Fingerprint: fp, Labels: map[string]string{"alertname": "X"}, StartsAt: time.Now()}
	a.Status.State = state
	return a
}

func fps(recs []*alertRecord) []string {
	var out []string
	for _, r := range recs {
		out = append(out, r.Fingerprint)
	}
	return out
}

func TestAlertmanagerRestartResolvesNothing(t *testing.T) {
	open := []*alertRecord{{Fingerprint: "ups"}, {Fingerprint: "switch"}}
	misses := map[string]int{}

	// Right after a restart Alertmanager holds nothing ...
	resolve, _ := reconcilePlan(open, nil, misses)
	if len(resolve) != 0 {
		t.Fatalf("resolved after one empty sync: %v", fps(resolve))
	}
	// ... and Grafana has resent everything by the next sync.
	active := []apiAlert{amAlert("ups", "active"), amAlert("switch", "active")}
	resolve, adopt := reconcilePlan(open, active, misses)
	if len(resolve) != 0 || len(adopt) != 0 {
		t.Fatalf("after recovery: resolve %v, adopt %d", fps(resolve), len(adopt))
	}
	if len(misses) != 0 {
		t.Errorf("miss counters not reset: %v", misses)
	}
}

func TestAlertMissingThreeSyncsInARowIsResolved(t *testing.T) {
	open := []*alertRecord{{Fingerprint: "gone"}, {Fingerprint: "still"}}
	active := []apiAlert{amAlert("still", "active")}
	misses := map[string]int{}
	for i := 1; i < missesBeforeResolve; i++ {
		if resolve, _ := reconcilePlan(open, active, misses); len(resolve) != 0 {
			t.Fatalf("resolved after %d misses", i)
		}
	}
	resolve, _ := reconcilePlan(open, active, misses)
	if got := fps(resolve); len(got) != 1 || got[0] != "gone" {
		t.Fatalf("want gone resolved after %d misses, got %v", missesBeforeResolve, got)
	}
	if _, ok := misses["gone"]; ok {
		t.Errorf("counter kept after resolving")
	}
}

func TestMissesMustBeInARow(t *testing.T) {
	open := []*alertRecord{{Fingerprint: "flaky"}}
	misses := map[string]int{}
	reconcilePlan(open, nil, misses)
	reconcilePlan(open, nil, misses)
	reconcilePlan(open, []apiAlert{amAlert("flaky", "active")}, misses) // back: resets
	if resolve, _ := reconcilePlan(open, nil, misses); len(resolve) != 0 {
		t.Fatalf("resolved although the misses weren't in a row")
	}
}

func TestActiveAlertsUnknownHereAreAdopted(t *testing.T) {
	open := []*alertRecord{{Fingerprint: "known"}}
	active := []apiAlert{
		amAlert("known", "active"),
		amAlert("new", "active"),
		amAlert("silenced", "suppressed"),
		amAlert("unprocessed", "unprocessed"),
	}
	_, adopt := reconcilePlan(open, active, map[string]int{})
	if len(adopt) != 1 || adopt[0].Fingerprint != "new" {
		t.Fatalf("want only new adopted, got %+v", adopt)
	}
}

func TestCountersOfAlertsResolvedElsewhereAreDropped(t *testing.T) {
	misses := map[string]int{"resolved-by-webhook": 2}
	reconcilePlan(nil, nil, misses)
	if len(misses) != 0 {
		t.Errorf("stale counter kept: %v", misses)
	}
}
