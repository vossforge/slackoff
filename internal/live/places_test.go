// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/model"
)

// Every kind of conversation an agent works in leads to a page.
func TestEachConversationLeadsWhereItsWorkShows(t *testing.T) {
	f := newLive(t)
	_ = f.keepDocuments(func([]document) []document {
		return []document{{ID: "doc-1", Project: "lantern", Title: "Summary: the checkout"}}
	})
	for name, want := range map[string]model.Place{
		taskScope("T-7"):                    {Kind: "task", ID: "T-7", Name: "T-7"},
		taskScope("T-7") + errandMark + "3": {Kind: "task", ID: "T-7", Name: "T-7"},
		pullScope("shop/web#12"):            {Kind: "changes", ID: "shop/web#12", Name: "shop/web#12"},
		testScope("shop/web#12"):            {Kind: "changes", ID: "shop/web#12", Name: "shop/web#12"},
		scopeConflict + "shop/web#12":       {Kind: "changes", ID: "shop/web#12", Name: "shop/web#12"},
		reviewScope("shop/api#4"):           {Kind: "review", ID: "shop/api#4", Name: "shop/api#4"},
		scopeOverview + "lantern":           {Kind: "project", ID: "lantern", Name: "lantern"},
		scopeDocument + "doc-1":             {Kind: "note", ID: "doc-1", Project: "lantern", Name: "Summary: the checkout"},
		scopeGeneral:                        {Kind: "assistant", Name: "Assistant"},
		scopeGeneral + errandMark + "1":     {Kind: "assistant", Name: "Assistant"},
		scopeApp:                            {Kind: "app", Name: "Change this app"},
		scopeKnowledge:                      {Kind: "knowledge", Name: "What it knows"},
		scopeLearning:                       {Kind: "learned", Name: "What it learned"},
	} {
		if got := f.placeOf(name); got == nil || *got != want {
			t.Errorf("%s: %+v, want %+v", name, got, want)
		}
	}
	for _, name := range []string{scopeDocument + "doc-gone", "mystery"} {
		if got := f.placeOf(name); got != nil {
			t.Errorf("%s leads to %+v", name, got)
		}
	}
}

// A read of the chat or the alerts through an agent is shown as work, and leads to the page it fills.
func TestAReadThroughAnAgentLeadsToThePageItFills(t *testing.T) {
	f := newLive(t)
	at := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	f.mu.Lock()
	f.feeds[feedChat], f.fedSince[feedChat] = true, at.Add(time.Minute)
	f.feeds[feedAlerts+":sentry-shop"], f.fedSince[feedAlerts+":sentry-shop"] = true, at
	f.feeds[plugFeed] = true // learning a connector's tools is no read of a page
	f.mu.Unlock()
	got := f.Facts().Assistant.Agents
	if len(got) != 2 {
		t.Fatalf("agents %+v", got)
	}
	if got[0].Text != "Reading the alerts" || *got[0].Place != (model.Place{Kind: "errors", Name: "Errors"}) || !got[0].Since.Equal(at) {
		t.Errorf("the alerts: %+v %+v", got[0], got[0].Place)
	}
	if got[1].Text != "Reading the team chat" || *got[1].Place != (model.Place{Kind: "colleagues", Name: "Colleagues ask"}) {
		t.Errorf("the chat: %+v %+v", got[1], got[1].Place)
	}
}
