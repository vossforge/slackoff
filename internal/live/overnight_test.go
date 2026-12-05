// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
)

func march(day, hour, minute int) time.Time {
	return time.Date(2026, 3, day, hour, minute, 0, 0, time.UTC)
}

func TestATaskQueuedForTheNightIsPlannedInTheQuietHours(t *testing.T) {
	f, agent, _ := working(t)
	if err := f.do(t, action.Action{Type: "task.night", Task: taskKey}); err != nil {
		t.Fatal(err)
	}
	q := f.Facts().Queue
	if len(q) != 1 || q[0].Task != taskKey || q[0].When != "overnight" || q[0].Text != theTask(f).Title {
		t.Fatalf("queue = %+v", q)
	}
	if c := capability(f.Facts(), "overnight"); c.State != model.CapOptional || c.Text != "Off" || !strings.Contains(c.Detail, "Switch on Overnight work") {
		t.Errorf("overnight capability = %+v", c)
	}

	// Overnight work off: the night passes and nothing starts.
	f.nightTick(march(1, 23, 0))
	if len(agent.requests()) != 0 || f.Facts().Server.LastOvernight != nil {
		t.Fatal("the night's work ran while Overnight work is off")
	}

	choose(t, f, action.SettingsPatch{Overnight: ptr(true)})
	f.nightTick(march(1, 12, 0)) // the middle of the day
	if len(agent.requests()) != 0 {
		t.Fatal("the night's work ran by day")
	}

	agent.answers = append(agent.answers, said(thePlan))
	f.nightTick(march(1, 23, 0))
	settled(t, f, taskConv)
	f.nightTick(march(2, 3, 0)) // the same night: nothing runs twice
	settled(t, f, taskConv)
	if n := len(agent.requests()); n != 1 {
		t.Fatalf("the agent was asked %d times", n)
	}
	task := theTask(f)
	if !task.Started || task.Plan == "" || task.Stage != 0 {
		t.Fatalf("after the night: %+v", task)
	}

	f.clock = march(2, 7, 30)
	facts := f.Facts()
	if len(facts.Queue) != 0 {
		t.Errorf("a started task is still queued: %+v", facts.Queue)
	}
	last := facts.Server.LastOvernight
	if last == nil || !last.Ok || !last.Time.Equal(march(1, 23, 0)) || last.Text != "One task was started overnight." {
		t.Fatalf("last night = %+v", last)
	}
	brief := strings.Join(facts.MorningBrief.Overnight, "\n")
	if !strings.Contains(brief, taskKey+" (") || !strings.Contains(brief, "waits for your yes") {
		t.Errorf("morning brief = %q", brief)
	}
	if c := capability(facts, "overnight"); c.State != model.CapReady || !strings.Contains(c.Detail, "between 22:30 and 08:00") {
		t.Errorf("overnight capability = %+v", c)
	}

	// The next night has nothing queued, and says so; a day later the brief is empty.
	f.nightTick(march(2, 23, 30))
	if last := f.Facts().Server.LastOvernight; last == nil || last.Text != "Nothing was queued for the night." {
		t.Errorf("an empty night = %+v", last)
	}
	f.clock = march(4, 12, 0)
	if facts := f.Facts(); len(facts.MorningBrief.Overnight) != 0 || facts.Server.LastOvernight == nil {
		t.Errorf("two days later: brief %q, last %+v", facts.MorningBrief.Overnight, facts.Server.LastOvernight)
	}
}

func TestATaskCanBeTakenOffTheNightsQueue(t *testing.T) {
	f, agent, _ := working(t)
	do(t, f, action.Action{Type: "task.night", Task: taskKey})
	if err := f.do(t, action.Action{Type: "queue.remove", Task: taskKey, Text: "Round the tax."}); err != nil {
		t.Fatal(err)
	}
	if q := f.Facts().Queue; len(q) != 0 {
		t.Fatalf("queue = %+v", q)
	}
	if err := f.do(t, action.Action{Type: "queue.remove", Task: taskKey, Text: "Round the tax."}); err == nil || !strings.Contains(err.Error(), "no longer exists") {
		t.Errorf("removing twice: %v", err)
	}
	choose(t, f, action.SettingsPatch{Overnight: ptr(true)})
	f.nightTick(march(1, 23, 0))
	if len(agent.requests()) != 0 {
		t.Error("a task taken off the queue was started")
	}

	agent.answers = append(agent.answers, said(thePlan))
	do(t, f, action.Action{Type: "task.start", Task: taskKey})
	if err := f.do(t, action.Action{Type: "task.night", Task: taskKey}); err == nil || !strings.Contains(err.Error(), "already started") {
		t.Errorf("a started task was queued for the night: %v", err)
	}
}

func TestATaskThatCannotStartIsReportedInTheMorning(t *testing.T) {
	f, agent, _ := working(t)
	do(t, f, action.Action{Type: "task.night", Task: taskKey})
	choose(t, f, action.SettingsPatch{Overnight: ptr(true)})
	f.o.ReposDir = t.TempDir() // the repository is no longer where the app looks
	f.lookAgain()
	f.nightTick(march(1, 23, 0))
	if len(agent.requests()) != 0 {
		t.Fatal("the agent was asked")
	}
	f.clock = march(2, 7, 0)
	facts := f.Facts()
	if last := facts.Server.LastOvernight; last == nil || last.Ok || !strings.Contains(last.Text, "0 of the night's tasks") {
		t.Errorf("last night = %+v", last)
	}
	if brief := strings.Join(facts.MorningBrief.Overnight, "\n"); !strings.Contains(brief, "was not started: the repository shop") {
		t.Errorf("morning brief = %q", brief)
	}
	if len(facts.Queue) != 1 {
		t.Error("a task that did not start left the queue")
	}
}

func TestTheTrackerIsReadOvernight(t *testing.T) {
	f, agent, _ := withConnectors(t, "Linear")
	agent.answers = []answer{said(linearAnswer), said(linearAnswer)}
	choose(t, f, action.SettingsPatch{Tracker: ptr("linear"), Overnight: ptr(true), TrackerSync: ptr(true)})
	settledFeed(t, f, feedTracker)

	f.clock = f.clock.Add(time.Minute) // within the quarter hour: only the night reads
	f.nightTick(march(1, 23, 0))
	until(t, "the night's read", func() bool { return !f.feeding(feedTracker) && len(agent.requests()) == 2 })
	facts := f.Facts()
	if last := facts.Server.LastOvernight; last == nil || last.Text != "The tracker was read overnight." {
		t.Errorf("last night = %+v", last)
	}
	if c := capability(facts, "overnight"); c.State != model.CapReady || !strings.Contains(c.Detail, "The tracker is read then too") {
		t.Errorf("overnight capability = %+v", c)
	}
}

func TestTheQuietHours(t *testing.T) {
	usual := model.QuietHours{}
	cases := []struct {
		q     model.QuietHours
		now   time.Time
		night string
		in    bool
	}{
		{usual, march(1, 22, 29), "", false},
		{usual, march(1, 22, 30), "2026-03-01", true},
		{usual, march(2, 7, 59), "2026-03-01", true},
		{usual, march(2, 8, 0), "", false},
		{model.QuietHours{From: "01:00", To: "05:00"}, march(2, 0, 30), "", false},
		{model.QuietHours{From: "01:00", To: "05:00"}, march(2, 4, 59), "2026-03-02", true},
		{model.QuietHours{From: "25:00", To: "05:00"}, march(1, 23, 0), "2026-03-01", true}, // not a time: the usual hours
		{model.QuietHours{From: "05:00", To: "05:00"}, march(1, 12, 0), "", false},
	}
	for _, c := range cases {
		date, in := night(c.now, c.q)
		if in != c.in || (in && date != c.night) {
			t.Errorf("%+v at %s: %q %v, want %q %v", c.q, c.now.Format("15:04"), date, in, c.night, c.in)
		}
	}
}
