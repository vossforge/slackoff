// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/store"
)

// This file is the work done overnight. The owner marks a task for the
// night instead of starting it; while "Overnight work" is on, the app
// starts each marked task once in the quiet hours (a plan only: nothing is
// built before the owner's yes) and, when the tracker sync is on, reads
// the tracker. What it did is shown in Settings and in the morning
// brief.

const (
	// NightEvery is how often the app looks whether it is night.
	NightEvery = time.Minute
	// BriefFor is how long the night's run is shown in the morning brief.
	BriefFor = 18 * time.Hour

	quietFrom, quietTo = "22:30", "08:00" // when the owner named no quiet hours

	metaNight    = "overnight.last" // the date the last run's night began
	metaNightRun = "overnight.run"
)

// nightRun is what is kept of the last night's run.
type nightRun struct {
	model.OvernightRun
	Lines []string `json:"lines"`
}

// Night runs the overnight work until stop is closed.
func (l *Live) Night(stop <-chan struct{}) {
	t := time.NewTicker(NightEvery)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			l.nightTick(l.o.Now())
			l.knowledgeTick(l.o.Now())
		}
	}
}

// clock reads "22:30" as minutes after midnight.
func clock(s string) (int, bool) {
	t, err := time.Parse("15:04", strings.TrimSpace(s))
	if err != nil {
		return 0, false
	}
	return t.Hour()*60 + t.Minute(), true
}

// quietHours are the owner's quiet hours, or the usual ones.
func quietHours(q model.QuietHours) (from, to string) {
	from, to = q.From, q.To
	_, okFrom := clock(from)
	_, okTo := clock(to)
	if !okFrom || !okTo || from == to {
		return quietFrom, quietTo
	}
	return from, to
}

// night says whether a moment, on the owner's clock, is in the quiet
// hours, and on which date that night began.
func night(now time.Time, q model.QuietHours) (string, bool) {
	f, t := quietHours(q)
	from, _ := clock(f)
	to, _ := clock(t)
	m := now.Hour()*60 + now.Minute()
	day := now.Format("2006-01-02")
	switch {
	case from < to: // within one day: 01:00–05:00
		return day, m >= from && m < to
	case m >= from: // the evening part of a night past midnight
		return day, true
	case m < to: // the morning part: the night began the day before
		return now.AddDate(0, 0, -1).Format("2006-01-02"), true
	}
	return "", false
}

// nightTick does the night's work once a night, when it is time.
func (l *Live) nightTick(now time.Time) {
	set := l.settings()
	if !set.Schedule.Overnight {
		return
	}
	date, ok := night(now, set.QuietHours)
	if !ok {
		return
	}
	l.nightMu.Lock()
	defer l.nightMu.Unlock()
	if last, _, _ := l.o.Store.Meta(metaNight); last == date {
		return
	}
	if err := l.o.Store.SetMeta(metaNight, date); err != nil {
		return // not knowing whether it ran, it does not run
	}

	run := nightRun{OvernightRun: model.OvernightRun{Time: now.UTC(), Ok: true}, Lines: []string{}}
	started := 0
	tasks, _ := l.o.Store.Tasks()
	for _, t := range tasks {
		if !t.Night || t.Closed != nil || t.Phase != phaseNew {
			continue
		}
		if err := l.startTask(action.Action{Type: "task.start", Task: t.Key}); err != nil {
			run.Ok = false
			run.Lines = append(run.Lines, fmt.Sprintf("%s (%s) was not started: %s.", t.Key, cut(t.Title, 80), strings.TrimSuffix(err.Error(), ".")))
			continue
		}
		l.update(t.Key, func(t *store.Task) { t.Night = false })
		started++
		run.Lines = append(run.Lines, fmt.Sprintf("%s (%s) was started; its plan waits for your yes.", t.Key, cut(t.Title, 80)))
	}
	if set.Schedule.TrackerSync {
		if _, ok := trackerFeed(set); ok {
			l.readTracker(true)
			run.Lines = append(run.Lines, "The tracker was read again.")
		}
	}

	switch {
	case len(run.Lines) == 0:
		run.Text = "Nothing was queued for the night."
	case !run.Ok:
		run.Text = fmt.Sprintf("%d of the night's tasks started; the others did not.", started)
	case started == 1:
		run.Text = "One task was started overnight."
	case started > 1:
		run.Text = fmt.Sprintf("%d tasks were started overnight.", started)
	default:
		run.Text = "The tracker was read overnight."
	}
	if data, err := json.Marshal(run); err == nil {
		l.o.Store.SetMeta(metaNightRun, string(data))
	}
	l.changed()
}

// markNight is the owner asking for a task's plan overnight.
func (l *Live) markNight(key string) error {
	t, ok, _ := l.o.Store.Task(key)
	switch {
	case !ok:
		return refuse("this task no longer exists")
	case t.Phase != phaseNew:
		return refuse("this task is already started")
	}
	_, err := l.update(key, func(t *store.Task) { t.Night = true })
	return err
}

// offTheNight takes a task off the night's queue.
func (l *Live) offTheNight(key string) error {
	t, ok, _ := l.o.Store.Task(key)
	if !ok || !t.Night || t.Phase != phaseNew {
		return refuse("this item no longer exists; refresh the page")
	}
	_, err := l.update(key, func(t *store.Task) { t.Night = false })
	return err
}

// nightFacts shows the night's queue and what the last night did.
func (l *Live) nightFacts(f *model.Facts, in *Inputs) {
	in.Overnight, in.TrackerSync = f.Settings.Schedule.Overnight, f.Settings.Schedule.TrackerSync
	in.QuietFrom, in.QuietTo = quietHours(f.Settings.QuietHours)
	tasks, _ := l.o.Store.Tasks()
	for _, t := range tasks {
		if t.Night && t.Closed == nil && t.Phase == phaseNew {
			f.Queue = append(f.Queue, model.QueueItem{Text: t.Title, When: "overnight", Task: t.Key})
		}
	}
	data, ok, _ := l.o.Store.Meta(metaNightRun)
	var run nightRun
	if !ok || json.Unmarshal([]byte(data), &run) != nil || run.Time.IsZero() {
		return
	}
	last := run.OvernightRun
	f.Server.LastOvernight = &last
	if l.o.Now().UTC().Sub(run.Time) < BriefFor {
		f.MorningBrief.Overnight = append(f.MorningBrief.Overnight, run.Text)
		f.MorningBrief.Overnight = append(f.MorningBrief.Overnight, run.Lines...)
	}
}
