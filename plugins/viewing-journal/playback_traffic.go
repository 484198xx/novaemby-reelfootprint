package main

import (
	"context"
	"math"
	"net/http"
	"sync"
	"time"

	"github.com/Mzxya/novaemby-plugins/sdk"
)

const (
	trafficStartWindow = 12 * time.Second
	trafficSettleDelay = 5 * time.Second
	trafficEndWindow   = 90 * time.Second
	trafficPoll        = 3 * time.Second
	trafficMaxAge      = 24 * time.Hour
)

type accountTraffic struct {
	day, week float64
	hasWeek   bool
}

type trafficSession struct {
	user, name       string
	startDue, endDue time.Time
	expires          time.Time
	baseline         *accountTraffic
	pendingChange    float64
	blockedBy        string
	lastOutcome      string
}

type playbackTraffic struct {
	mu       sync.Mutex
	config   nextEmbyConfig
	sessions map[string]*trafficSession
	wake     chan struct{}
	report   func(id, status string)
}

type trafficSample struct {
	id  string
	end bool
}

// Caller holds the mutex. Samples from a different server or login must
// never be combined with a new configuration.
func (traffic *playbackTraffic) setConfig(config nextEmbyConfig) {
	if traffic.config != config {
		for id, session := range traffic.sessions {
			if session.blockedBy == "" {
				session.blockedBy = "interrupted"
				session.baseline = nil
				if !session.endDue.IsZero() {
					traffic.reportStatus(id, session.blockedBy)
				}
			}
		}
		traffic.config = config
	}
}

func (traffic *playbackTraffic) reportStatus(id, status string) {
	if traffic.report != nil {
		traffic.report(id, status)
	}
}

func (traffic *playbackTraffic) prune(now time.Time) {
	for id, session := range traffic.sessions {
		if now.Before(session.expires) {
			continue
		}
		if session.blockedBy == "" && !session.endDue.IsZero() {
			status := session.lastOutcome
			if status == "" {
				status = "stats_unavailable"
			}
			traffic.reportStatus(id, status)
		}
		delete(traffic.sessions, id)
	}
}

func (traffic *playbackTraffic) record(config nextEmbyConfig, event string, row viewingRow, timedOut bool, now time.Time) {
	traffic.mu.Lock()
	defer traffic.mu.Unlock()
	traffic.setConfig(config)
	traffic.prune(now)
	session := traffic.sessions[row.ID]
	switch event {
	case "playback.started":
		session = &trafficSession{
			user: row.UserID, name: row.UserName, startDue: row.StartedAt.Add(trafficStartWindow),
			expires: now.Add(trafficMaxAge),
		}
		traffic.sessions[row.ID] = session
		if !config.hasAdmin() {
			session.blockedBy = "admin_required"
		}
	case "playback.stopped":
		if session == nil {
			session = &trafficSession{user: row.UserID, name: row.UserName}
			traffic.sessions[row.ID] = session
		}
		if session.blockedBy == "" {
			switch {
			case timedOut:
				session.blockedBy = "stop_timeout"
			case !config.hasAdmin():
				session.blockedBy = "admin_required"
			case row.EndedAt != nil && now.Sub(*row.EndedAt) >= trafficEndWindow:
				session.blockedBy = "late_stop"
			case session.baseline == nil:
				session.blockedBy = "no_baseline"
			}
		}
		session.endDue = now.Add(trafficSettleDelay)
		session.expires = now.Add(trafficEndWindow)
	default:
		if session != nil && (row.UserName == "" || row.UserName == session.name) {
			return
		}
		if session == nil {
			// An earlier session without a baseline can still overlap an
			// eligible recording on the same account.
			session = &trafficSession{user: row.UserID, name: row.UserName, expires: now.Add(trafficMaxAge), blockedBy: "no_baseline"}
			traffic.sessions[row.ID] = session
		} else {
			if session.name != "" && session.blockedBy == "" {
				session.blockedBy = "account_changed"
			}
			session.name = row.UserName
		}
	}
	if row.UserName != "" && session.name != row.UserName {
		if session.blockedBy == "" {
			session.blockedBy = "account_changed"
		}
		session.name = row.UserName
	}
	for id, other := range traffic.sessions {
		if id != row.ID && (other.user == session.user || session.name != "" && other.name == session.name) {
			if session.blockedBy == "" {
				session.blockedBy = "overlap"
			}
			if other.blockedBy == "" {
				other.blockedBy = "overlap"
				if !other.endDue.IsZero() {
					traffic.reportStatus(id, other.blockedBy)
				}
			}
		}
	}
	if !session.endDue.IsZero() {
		status := session.blockedBy
		if status == "" {
			status = "pending"
		}
		traffic.reportStatus(row.ID, status)
	}
	select {
	case traffic.wake <- struct{}{}:
	default:
	}
}

func (traffic *playbackTraffic) due(config nextEmbyConfig, now time.Time) []trafficSample {
	traffic.mu.Lock()
	defer traffic.mu.Unlock()
	traffic.setConfig(config)
	traffic.prune(now)
	var jobs []trafficSample
	for id, session := range traffic.sessions {
		if session.blockedBy != "" || session.name == "" {
			continue
		}
		if session.baseline == nil && now.Before(session.startDue) {
			jobs = append(jobs, trafficSample{id: id})
		} else if !session.endDue.IsZero() && !now.Before(session.endDue) {
			jobs = append(jobs, trafficSample{id: id, end: true})
		}
	}
	return jobs
}

func (traffic *playbackTraffic) apply(config nextEmbyConfig, jobs []trafficSample, accounts map[string]any, now time.Time, save func(string, float64)) {
	traffic.mu.Lock()
	defer traffic.mu.Unlock()
	if config != traffic.config {
		return
	}
	for _, job := range jobs {
		session := traffic.sessions[job.id]
		if session == nil || session.blockedBy != "" || !now.Before(session.expires) {
			continue
		}
		if job.end {
			session.endDue = now.Add(trafficPoll)
			if session.expires.Sub(now) < trafficEndWindow-15*time.Second {
				session.endDue = now.Add(3 * trafficPoll)
			}
		}
		fields, _ := accounts[session.name].(map[string]any)
		day, ok := agentSafeNumber(fields["traf_1d"])
		if !ok {
			session.pendingChange = 0
			session.lastOutcome = "account_unavailable"
			if accounts == nil {
				session.lastOutcome = "stats_unavailable"
			}
			continue
		}
		var current accountTraffic
		current.day, _ = day.Float64()
		if week, ok := agentSafeNumber(fields["traf_7d"]); ok {
			current.week, _ = week.Float64()
			current.hasWeek = true
		}
		if !job.end {
			if session.baseline == nil && now.Before(session.startDue) {
				session.baseline = &current
			}
			continue
		}
		change := current.day - session.baseline.day
		if change <= 0 {
			session.pendingChange = 0
			session.lastOutcome = "no_increase"
			continue
		}
		if session.baseline.hasWeek && current.hasWeek && math.Abs(change-(current.week-session.baseline.week)) > 1 {
			session.pendingChange = 0
			session.lastOutcome = "totals_conflict"
			continue
		}
		// A positive change can appear before the upstream update settles.
		if change != session.pendingChange {
			session.pendingChange = change
			session.lastOutcome = "unsettled"
			continue
		}
		save(job.id, change)
		delete(traffic.sessions, job.id)
	}
}

func (run *journalRuntime) measurePlaybackTraffic(ctx context.Context, host *sdk.Host) {
	defer run.workers.Done()
	ticker := time.NewTicker(trafficPoll)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-run.traffic.wake:
		case <-ticker.C:
		}
		if ctx.Err() != nil {
			return
		}
		config, _ := readNextEmbyConfig(host.Config())
		jobs := run.traffic.due(config, time.Now())
		if len(jobs) == 0 {
			continue
		}
		sampleCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		accounts, _ := readAccountActivity(sampleCtx, func(request *http.Request) (*http.Response, error) {
			return run.adminSession.do(request, config)
		}, config, true)
		cancel()
		current, _ := readNextEmbyConfig(host.Config())
		if current == config {
			run.traffic.apply(config, jobs, accounts, time.Now(), run.history.saveTrafficEstimate)
		}
	}
}
