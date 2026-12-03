package main

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func TestPlaybackTrafficSeparatesAccountsAndPersistsSettledChanges(t *testing.T) {
	dir := t.TempDir()
	store, err := openJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	traffic := playbackTraffic{sessions: make(map[string]*trafficSession), wake: make(chan struct{}, 1), report: store.setTrafficStatus}
	config := nextEmbyConfig{adminUsername: "console", adminPassword: "test-password"}
	now := time.Now().UTC()
	first := playbackEvent{at: now, Session: playbackSession{UserID: "one", UserName: "Ada", ItemID: "movie", PlaySessionID: "tv"}}
	second := playbackEvent{at: now, Session: playbackSession{UserID: "two", UserName: "Bo", ItemID: "movie", PlaySessionID: "tablet"}}
	event := func(name string, input playbackEvent) {
		row := store.apply(name, input)
		traffic.record(config, name, row, input.TimedOut, input.at)
	}
	sample := func(at time.Time, raw string) {
		t.Helper()
		var values map[string]map[string]json.Number
		if err := json.Unmarshal([]byte(raw), &values); err != nil {
			t.Fatal(err)
		}
		data := make(map[string]any)
		for name, fields := range values {
			account := make(map[string]any)
			for key, value := range fields {
				account[key] = value
			}
			data[name] = account
		}
		traffic.apply(config, traffic.due(config, at), data, at, store.saveTrafficEstimate)
	}
	event("playback.started", first)
	event("playback.started", second)
	sample(now.Add(time.Second), `{"Ada":{"traf_1d":900,"traf_7d":2500},"Bo":{"traf_1d":315,"traf_7d":450}}`)
	end := now.Add(time.Minute)
	first.at, second.at = end, end
	event("playback.stopped", first)
	event("playback.stopped", second)
	sample(end.Add(trafficSettleDelay), `{"Ada":{"traf_1d":1200,"traf_7d":2800},"Bo":{"traf_1d":315,"traf_7d":450}}`)
	sample(end.Add(trafficSettleDelay+trafficPoll), `{"Ada":{"traf_1d":1200,"traf_7d":2800},"Bo":{"traf_1d":330,"traf_7d":465}}`)
	sample(end.Add(trafficSettleDelay+2*trafficPoll), `{"Ada":{"traf_1d":1250,"traf_7d":2850},"Bo":{"traf_1d":330,"traf_7d":465}}`)
	if err := store.save(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	found := make(map[string]float64)
	for _, row := range reopened.rowsAt(end.Add(time.Minute)) {
		if row.TrafficStatus != "" {
			t.Errorf("settled record for %s retained status %q", row.UserName, row.TrafficStatus)
		}
		found[row.UserName] = row.TrafficEstimateMB
	}
	if want := map[string]float64{"Ada": 300, "Bo": 15}; !reflect.DeepEqual(found, want) {
		t.Fatalf("per-account increments = %v, want %v", found, want)
	}
}

func TestPlaybackTrafficSettlesAfterPreviousDeadline(t *testing.T) {
	statuses := make(map[string]string)
	traffic := playbackTraffic{
		sessions: make(map[string]*trafficSession), wake: make(chan struct{}, 1),
		report: func(id, status string) { statuses[id] = status },
	}
	config := nextEmbyConfig{adminUsername: "console", adminPassword: "test-password"}
	start := time.Date(2026, 12, 3, 0, 45, 0, 0, time.UTC)
	row := viewingRow{ID: "1", UserID: "one", UserName: "Ada", StartedAt: start}
	var saved float64
	sample := func(at time.Time, day, week string) {
		t.Helper()
		accounts := map[string]any{"Ada": map[string]any{"traf_1d": day, "traf_7d": week}}
		traffic.apply(config, traffic.due(config, at), accounts, at, func(id string, value float64) {
			if id != row.ID {
				t.Errorf("saving a different record: %q", id)
			}
			saved = value
		})
	}

	traffic.record(config, "playback.started", row, false, start)
	sample(start.Add(time.Second), "1025.25", "2500.5")
	end := start.Add(6 * time.Minute)
	row.EndedAt = &end
	traffic.record(config, "playback.stopped", row, false, end)
	sample(end.Add(trafficSettleDelay), "1025.25", "2500.5")
	sample(end.Add(55*time.Second), "1225.5", "2700.75")
	if statuses[row.ID] != "pending" || saved != 0 {
		t.Fatalf("first positive sample should still be pending, got status %q and estimate %v", statuses[row.ID], saved)
	}
	sample(end.Add(67*time.Second), "1225.5", "2700.75")
	if saved != 200.25 {
		t.Fatalf("settled estimate = %v, want 200.25", saved)
	}
}

func TestPlaybackTrafficReportsReasonAtSettlementDeadline(t *testing.T) {
	for _, test := range []struct {
		status   string
		accounts map[string]any
	}{
		{"stats_unavailable", nil},
		{"account_unavailable", map[string]any{}},
		{"no_increase", map[string]any{"Ada": map[string]any{"traf_1d": "20", "traf_7d": "40"}}},
		{"totals_conflict", map[string]any{"Ada": map[string]any{"traf_1d": "30", "traf_7d": "70"}}},
		{"unsettled", map[string]any{"Ada": map[string]any{"traf_1d": "30", "traf_7d": "50"}}},
	} {
		t.Run(test.status, func(t *testing.T) {
			var status string
			traffic := playbackTraffic{
				sessions: make(map[string]*trafficSession), wake: make(chan struct{}, 1),
				report: func(_ string, value string) { status = value },
			}
			config := nextEmbyConfig{adminUsername: "console", adminPassword: "test-password"}
			start := time.Date(2026, 12, 3, 0, 45, 0, 0, time.UTC)
			row := viewingRow{ID: "1", UserID: "one", UserName: "Ada", StartedAt: start}
			noEstimate := func(id string, _ float64) { t.Errorf("unexpected estimate for %s", id) }
			traffic.record(config, "playback.started", row, false, start)
			initial := map[string]any{"Ada": map[string]any{"traf_1d": "20", "traf_7d": "40"}}
			traffic.apply(config, traffic.due(config, start), initial, start, noEstimate)
			end := start.Add(time.Minute)
			row.EndedAt = &end
			traffic.record(config, "playback.stopped", row, false, end)
			before := end.Add(89 * time.Second)
			traffic.apply(config, traffic.due(config, before), test.accounts, before, noEstimate)
			if status != "pending" {
				t.Fatalf("status just before deadline = %q", status)
			}
			if jobs := traffic.due(config, end.Add(90*time.Second)); len(jobs) != 0 || status != test.status {
				t.Fatalf("at deadline got %d jobs and status %q, want no jobs and %q", len(jobs), status, test.status)
			}
		})
	}
}

func TestPlaybackTrafficRejectsNewEpisodeDuringSettlement(t *testing.T) {
	statuses := make(map[string]string)
	traffic := playbackTraffic{
		sessions: make(map[string]*trafficSession), wake: make(chan struct{}, 1),
		report: func(id, status string) { statuses[id] = status },
	}
	config := nextEmbyConfig{adminUsername: "console", adminPassword: "test-password"}
	start := time.Date(2026, 12, 3, 0, 45, 0, 0, time.UTC)
	previous := viewingRow{ID: "1", UserID: "one", UserName: "Ada", StartedAt: start}
	end := start.Add(time.Minute)
	next := viewingRow{ID: "2", UserID: "one", UserName: "Ada", StartedAt: end.Add(trafficSettleDelay + time.Second)}
	noEstimate := func(id string, _ float64) { t.Errorf("unexpected estimate for %s", id) }
	traffic.record(config, "playback.started", previous, false, start)
	initial := map[string]any{"Ada": map[string]any{"traf_1d": "20"}}
	traffic.apply(config, traffic.due(config, start), initial, start, noEstimate)
	previous.EndedAt = &end
	traffic.record(config, "playback.stopped", previous, false, end)
	jobs := traffic.due(config, end.Add(trafficSettleDelay))
	if len(jobs) != 1 || !jobs[0].end || jobs[0].id != previous.ID || statuses[previous.ID] != "pending" {
		t.Fatalf("previous episode should be pending settlement, got %v and %q", jobs, statuses[previous.ID])
	}

	traffic.record(config, "playback.started", next, false, next.StartedAt)
	combined := map[string]any{"Ada": map[string]any{"traf_1d": "50"}}
	traffic.apply(config, jobs, combined, next.StartedAt, noEstimate)
	if jobs := traffic.due(config, next.StartedAt); len(jobs) != 0 || statuses[previous.ID] != "overlap" {
		t.Fatalf("switching episodes should block estimates, got %v and %q", jobs, statuses[previous.ID])
	}
	nextEnd := next.StartedAt.Add(time.Minute)
	next.EndedAt = &nextEnd
	traffic.record(config, "playback.stopped", next, false, nextEnd)
	if statuses[next.ID] != "overlap" {
		t.Fatalf("new episode status = %q, want overlap", statuses[next.ID])
	}
}

func TestPlaybackTrafficConfigChangePreservesAccountBoundary(t *testing.T) {
	statuses := make(map[string]string)
	traffic := playbackTraffic{
		sessions: make(map[string]*trafficSession), wake: make(chan struct{}, 1),
		report: func(id, status string) { statuses[id] = status },
	}
	config := nextEmbyConfig{adminUsername: "console", adminPassword: "old-password"}
	newConfig := config
	newConfig.adminPassword = "new-password"
	start := time.Date(2026, 12, 3, 0, 45, 0, 0, time.UTC)
	previous := viewingRow{ID: "1", UserID: "one", UserName: "Ada", StartedAt: start}
	noEstimate := func(id string, _ float64) { t.Errorf("unexpected estimate for %s", id) }
	traffic.record(config, "playback.started", previous, false, start)
	initial := map[string]any{"Ada": map[string]any{"traf_1d": "20"}}
	traffic.apply(config, traffic.due(config, start), initial, start, noEstimate)
	end := start.Add(time.Minute)
	previous.EndedAt = &end
	traffic.record(config, "playback.stopped", previous, false, end)
	at := end.Add(trafficSettleDelay)
	oldJobs := traffic.due(config, at)
	if len(oldJobs) != 1 || statuses[previous.ID] != "pending" {
		t.Fatalf("previous episode should be pending settlement, got %v and %q", oldJobs, statuses[previous.ID])
	}
	at = at.Add(time.Second)
	traffic.due(newConfig, at)
	if statuses[previous.ID] != "interrupted" {
		t.Fatalf("status after configuration change = %q, want interrupted", statuses[previous.ID])
	}
	traffic.apply(config, oldJobs, initial, at, noEstimate)

	traffic.record(newConfig, "playback.started", viewingRow{ID: "2", UserID: "one", UserName: "Ada", StartedAt: at}, false, at)
	traffic.record(newConfig, "playback.started", viewingRow{ID: "3", UserID: "two", UserName: "Bo", StartedAt: at}, false, at)
	jobs := traffic.due(newConfig, at)
	if len(jobs) != 1 || jobs[0].id != "3" || jobs[0].end {
		t.Fatalf("only the other account may capture a baseline, got %v", jobs)
	}
}

func TestPlaybackTrafficRejectsOverlapAndRollingWindowChanges(t *testing.T) {
	traffic := playbackTraffic{sessions: make(map[string]*trafficSession), wake: make(chan struct{}, 1)}
	config := nextEmbyConfig{adminUsername: "console", adminPassword: "test-password"}
	now := time.Now().UTC()
	first := viewingRow{ID: "1", UserID: "one", UserName: "Ada", StartedAt: now}
	second := viewingRow{ID: "2", UserID: "one", UserName: "Ada", StartedAt: now.Add(time.Second)}
	third := viewingRow{ID: "3", UserID: "other", UserName: "Bo", StartedAt: now}
	traffic.record(config, "playback.started", first, false, now)
	traffic.record(config, "playback.started", third, false, now)
	initial := map[string]any{
		"Ada": map[string]any{"traf_1d": json.Number("20")},
		"Bo":  map[string]any{"traf_1d": json.Number("600"), "traf_7d": json.Number("2000")},
	}
	noEstimate := func(id string, _ float64) { t.Errorf("unexpected estimate for %s", id) }
	traffic.apply(config, traffic.due(config, now), initial, now, noEstimate)
	traffic.record(config, "playback.started", second, false, second.StartedAt)
	end := now.Add(time.Minute)
	for _, row := range []viewingRow{first, second, third} {
		row.EndedAt = &end
		traffic.record(config, "playback.stopped", row, false, end)
	}
	after := map[string]any{
		"Ada": map[string]any{"traf_1d": json.Number("55")},
		"Bo":  map[string]any{"traf_1d": json.Number("620"), "traf_7d": json.Number("2200")},
	}
	for _, at := range []time.Time{end.Add(trafficSettleDelay), end.Add(trafficSettleDelay + trafficPoll)} {
		jobs := traffic.due(config, at)
		if len(jobs) != 1 || jobs[0].id != "3" || !jobs[0].end {
			t.Fatalf("overlapping sessions must not be sampled: %+v", jobs)
		}
		traffic.apply(config, jobs, after, at, noEstimate)
	}
}
