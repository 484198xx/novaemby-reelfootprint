package main

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Mzxya/novaemby-plugins/sdk"
)

func testPlayback(t *testing.T, at time.Time, body string) playbackEvent {
	t.Helper()
	event, err := readPlayback(sdk.Event{At: at, Data: json.RawMessage(body)})
	if err != nil {
		t.Fatal(err)
	}
	return event
}

func TestPlaybackPositionReportedPersistsExplicitZero(t *testing.T) {
	dir := t.TempDir()
	store, err := openJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	store.apply("playback.started", testPlayback(t, now, `{"Session":{"UserID":"1","ItemID":"1","PlaySessionID":"known","PositionTicks":0,"RuntimeTicks":1000000000}}`))
	store.apply("playback.started", testPlayback(t, now.Add(time.Second), `{"Session":{"UserID":"1","ItemID":"1","PlaySessionID":"unknown","RuntimeTicks":1000000000}}`))
	if err := store.save(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	rows := reopened.rowsAt(now.Add(time.Minute))
	if len(rows) != 2 || rows[0].PositionReported || !rows[1].PositionReported || rows[1].PositionTicks != 0 {
		t.Fatalf("missing progress must remain distinct from a reported zero: %#v", rows)
	}
}

func TestPlaybackIdentityAndPersistence(t *testing.T) {
	dir := t.TempDir()
	store, err := openJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	start := testPlayback(t, now, `{"Session":{"UserID":9007199254740993,"UserName":"Ada","DeviceName":"TV","Client":"Infuse","ItemID":9007199254740995,"PlaySessionID":"first","PositionTicks":0,"RuntimeTicks":1200000000},"ItemType":"Episode","ItemName":"原始名称"}`)
	store.apply("playback.started", start)
	store.apply("playback.started", start)
	second := testPlayback(t, now.Add(time.Second), `{"Session":{"UserID":"9007199254740993","DeviceName":"Phone","ItemID":"9007199254740995","PlaySessionID":"second"},"ItemType":"Episode"}`)
	store.apply("playback.started", second)
	pause := testPlayback(t, now.Add(30*time.Second), `{"Session":{"UserID":"9007199254740993","ItemID":"9007199254740995","PlaySessionID":"first","PositionTicks":300000000,"IsPaused":true}}`)
	store.apply("playback.paused", pause)
	rows := store.rowsAt(now.Add(time.Minute))
	if len(rows) != 2 || rows[0].Device != "Phone" || rows[1].State != "paused" || rows[1].PositionTicks != 300000000 {
		t.Fatalf("sessions or pause not tracked independently: %#v", rows)
	}
	resume := testPlayback(t, now.Add(50*time.Second), `{"Session":{"UserID":"9007199254740993","ItemID":"9007199254740995","PlaySessionID":"first","IsPaused":false}}`)
	store.apply("playback.paused", resume)
	if state := store.rowsAt(now.Add(time.Minute))[1].State; state != "playing" {
		t.Fatalf("resume state = %q", state)
	}
	if err := store.save(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	stop := testPlayback(t, now.Add(2*time.Minute), `{"Session":{"UserID":"9007199254740993","ItemID":"9007199254740995","PlaySessionID":"first"},"PlayedToCompletion":true}`)
	reopened.apply("playback.stopped", stop)
	reopened.apply("playback.stopped", stop)
	reopened.addTitle("9007199254740995", &sdk.Item{ID: "9007199254740995", Name: "更新后的片名", Type: "Episode", SeriesID: "400", SeriesName: "剧名"})
	if err := reopened.save(); err != nil {
		t.Fatal(err)
	}
	persisted, err := openJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	rows = persisted.rowsAt(now.Add(6 * time.Minute))
	if len(rows) != 2 || rows[0].State != "stale" {
		t.Fatalf("unexpected records after restart: %#v", rows)
	}
	record := rows[1]
	if record.UserID != "9007199254740993" || record.ItemID != "9007199254740995" || record.State != "completed" ||
		record.PositionTicks != 300000000 || record.RuntimeTicks != 1200000000 || record.DurationSeconds != 120 ||
		record.Title != "更新后的片名" || record.SeriesID != "400" || record.EndedAt == nil {
		t.Fatalf("lost event identity, progress, completion, or host metadata: %#v", record)
	}
}

func TestTimedOutSessionKeepsLastConfirmedDuration(t *testing.T) {
	store, err := openJournal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 1, 16, 0, 0, 0, time.UTC)
	body := `{"Session":{"UserID":3,"ItemID":5,"DeviceName":"TV","Client":"NovaEmby"}}`
	store.apply("playback.started", testPlayback(t, at, body))
	store.apply("playback.progress", testPlayback(t, at.Add(time.Minute), body))
	stop := `{"Session":{"UserID":3,"ItemID":5,"DeviceName":"TV","Client":"NovaEmby"},"TimedOut":true}`
	store.apply("playback.stopped", testPlayback(t, at.Add(time.Hour), stop))
	rows := store.rowsAt(at.Add(time.Hour))
	if len(rows) != 1 || rows[0].State != "stale" || rows[0].DurationSeconds != 60 || rows[0].EndedAt == nil {
		t.Fatalf("timeout inflated or lost confirmed playback: %#v", rows)
	}
}

func TestPendingTrafficBecomesInterruptedOnRestart(t *testing.T) {
	dir := t.TempDir()
	store, err := openJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 3, 0, 45, 0, 0, time.UTC)
	body := `{"Session":{"UserID":"1","UserName":"Ada","ItemID":"1","PlaySessionID":"tv"}}`
	store.apply("playback.started", testPlayback(t, now, body))
	stop := store.apply("playback.stopped", testPlayback(t, now.Add(time.Minute), body))
	store.setTrafficStatus(stop.ID, "pending")
	if err := store.save(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	rows := reopened.rowsAt(now.Add(time.Minute))
	if len(rows) != 1 || rows[0].TrafficStatus != "interrupted" || rows[0].TrafficEstimateMB != 0 {
		t.Fatalf("pending traffic should become interrupted on restart: %#v", rows)
	}
}

func TestUnrecognizedEventFieldsFailIdentityValidation(t *testing.T) {
	for _, value := range []string{
		`{"obfuscated":{"a":5,"b":6}}`,
		`{"Session":{"UserName":"Ada","ItemID":5}}`,
		`{"Session":{"UserID":1,"ItemID":1.1}}`,
	} {
		if _, err := readPlayback(sdk.Event{At: time.Now(), Data: json.RawMessage(value)}); err == nil {
			t.Fatalf("accepted invalid identity payload: %s", value)
		}
	}
}
