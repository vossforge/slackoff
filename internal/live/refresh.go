// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"strings"
	"sync"
	"time"

	"github.com/vossforge/slackoff/internal/model"
)

// The owner's refresh answers at once. Every read it starts runs by itself,
// side by side with the others, and each block of the pages fills when its
// own read lands: the pull requests in seconds, the chat when the agent is
// done. What was read a moment ago is not read again.

// FreshFor is how new a good read of the tracker or the chat is that a
// refresh does not read again: pressing refresh twice reads once.
const FreshFor = 2 * time.Minute

// CheckEvery is how often a refresh asks a code host whether the saved
// token still works. A read refused by the host says so anyway; the check
// only brings the account name and the token's end date up to date.
const CheckEvery = time.Hour

// refresh is the owner's refresh: everything is read again in the
// background, and the pages are told as each read lands.
func (l *Live) refresh() {
	l.lookAgain()
	l.readHubsSoon()
	l.readFeeds()
	l.lookPlugs(true) // the feeds' list, when they listed: it is shared
	go func() {
		defer l.changed()
		l.check(false)
		l.lookSigned(false) // the chosen agent's sign-in comes with its connectors
	}()
}

// stale says whether a feed is read again on the owner's refresh: unless
// its last read was good and landed less than FreshFor ago.
func (l *Live) stale(id string) bool {
	s := l.fed(id)
	return s.At == nil || s.Failed || s.Missing || olderThan(s.At, l.o.Now().UTC(), FreshFor)
}

// readHubsSoon starts a read of every connected code host, side by side, and
// tells the pages as each lands.
func (l *Live) readHubsSoon() {
	now := l.o.Now().UTC()
	for _, s := range sites {
		if _, ok := connected(s, l.integration(s.id), now); !ok {
			continue
		}
		l.mu.Lock()
		h := l.hubs[s.id]
		busy, turn := h.loading, h.turn
		h.loading, h.asked = true, true
		l.hubs[s.id] = h
		l.mu.Unlock()
		if !busy {
			go func(id string) {
				defer l.changed()
				l.fetchHub(id, turn)
			}(s.id)
		}
	}
	go l.changed() // the blocks say they are reading
}

// readingNow says which blocks are being read now.
func (l *Live) readingNow() model.Reading {
	l.mu.Lock()
	defer l.mu.Unlock()
	var r model.Reading
	for _, h := range l.hubs { // not the quiet reading every HubEvery: only one asked for, or the first
		r.Code = r.Code || h.loading && (h.asked || h.read.IsZero())
	}
	r.Tracker, r.Chat = l.feeds[feedTracker], l.feeds[feedChat]
	for id, on := range l.feeds {
		r.Alerts = r.Alerts || on && strings.HasPrefix(id, feedAlerts+":")
	}
	return r
}

// each runs do for every item at once and waits for all.
func each[T any](items []T, do func(T)) {
	var wg sync.WaitGroup
	for _, it := range items {
		wg.Add(1)
		go func() {
			defer wg.Done()
			do(it)
		}()
	}
	wg.Wait()
}
