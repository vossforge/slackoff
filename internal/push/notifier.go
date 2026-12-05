// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package push

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/vossforge/slackoff/internal/attention"
)

// Note is one notification. It says only what kind of thing waits.
type Note struct {
	Title string
	Body  string
	// Open is where the phone opens it (attention.Item.Open).
	Open string
	// ID is the item's id: a phone shows one notification per id.
	ID string
}

// Sender delivers a note to one device through Apple or Google.
type Sender interface {
	Send(ctx context.Context, d Device, n Note) error
}

// ErrGone says that the device's push token is no longer taken.
var ErrGone = errors.New("the phone no longer takes notifications at this token")

// Real is the mode of the owner's own data; the other is the demo.
const Real = "real"

// MaxNotes is how many new things are told one by one; more are told in one note.
const MaxNotes = 3

// SendTimeout bounds one delivery.
const SendTimeout = 15 * time.Second

// Notifier tells the devices about what is new among what waits.
type Notifier struct {
	devices *Devices
	senders map[string]Sender

	mu sync.Mutex
	// before is what waited at the last look, by mode: the demo's and the
	// owner's own are told apart, so a switch tells nothing.
	before map[string][]attention.Item
}

// NewNotifier sends through senders, by platform; a platform without one is
// not sent to (its phones ask by themselves).
func NewNotifier(devices *Devices, senders map[string]Sender) *Notifier {
	s := map[string]Sender{}
	for platform, sender := range senders {
		if sender != nil {
			s[platform] = sender
		}
	}
	return &Notifier{devices: devices, senders: s, before: map[string][]attention.Item{}}
}

// Sends says whether phones of the platform are told at once; those of a
// platform it does not send to ask by themselves.
func (n *Notifier) Sends(platform string) bool {
	return n != nil && n.senders[platform] != nil
}

// Active says whether there is a device to send to at all.
func (n *Notifier) Active() bool {
	if n == nil || len(n.senders) == 0 {
		return false
	}
	for _, d := range n.devices.All() {
		if d.Token != "" && n.senders[d.Platform] != nil {
			return true
		}
	}
	return false
}

// Look takes what waits now, in mode, and sends what is new since the last
// look. The first look in a mode only notes what waits.
func (n *Notifier) Look(mode string, items []attention.Item) {
	n.mu.Lock()
	defer n.mu.Unlock()
	before, looked := n.before[mode]
	n.before[mode] = items
	if !looked {
		return
	}
	notes := Notes(attention.New(before, items))
	if len(notes) == 0 {
		return
	}
	for _, d := range n.devices.All() {
		sender := n.senders[d.Platform]
		if d.Token == "" || sender == nil || mode == Real && !d.Signed {
			continue
		}
		for _, note := range notes {
			ctx, cancel := context.WithTimeout(context.Background(), SendTimeout)
			err := sender.Send(ctx, d, note)
			cancel()
			if errors.Is(err, ErrGone) {
				_ = n.devices.Gone(d.ID, d.Token)
				break
			}
		}
	}
}

// Notes words the new items: one note each, or one for all of them when
// there are more than MaxNotes.
func Notes(fresh []attention.Item) []Note {
	if len(fresh) == 0 {
		return nil
	}
	if len(fresh) > MaxNotes {
		return []Note{{Title: "Slackoff", Body: fmt.Sprintf("%d new things wait for you", len(fresh)), Open: "home", ID: "attention"}}
	}
	notes := make([]Note, 0, len(fresh))
	for _, it := range fresh {
		notes = append(notes, Note{Title: "Slackoff", Body: it.Text, Open: it.Open, ID: it.ID})
	}
	return notes
}
