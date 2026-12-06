// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package hosttest has a code host that cannot be reached, for tests to
// build their own on: a test overrides the calls it cares about.
package hosttest

import (
	"context"
	"time"

	"github.com/vossforge/slackoff/internal/host"
)

// Silent answers nothing to anything.
type Silent struct{}

var _ host.Client = Silent{}

func (Silent) Whoami(context.Context, string) (host.Account, error) {
	return host.Account{}, host.ErrUnreachable
}

func (Silent) Pulls(context.Context, string, string, time.Time) (host.Pulls, error) {
	return host.Pulls{}, host.ErrUnreachable
}

func (Silent) Diff(context.Context, string, string, int) (string, error) {
	return "", host.ErrUnreachable
}

func (Silent) Head(context.Context, string, host.Pull) (string, error) {
	return "", host.ErrUnreachable
}

func (Silent) Reply(context.Context, string, host.Pull, string, string) error {
	return host.ErrUnreachable
}

func (Silent) Comment(context.Context, string, host.Pull, host.Place, string) error {
	return host.ErrUnreachable
}

func (Silent) Review(context.Context, string, host.Pull, host.NewReview) error {
	return host.ErrUnreachable
}

func (Silent) Merge(context.Context, string, host.Pull) error { return host.ErrUnreachable }

func (Silent) AskReviewers(context.Context, string, host.Pull, []string) error {
	return host.ErrUnreachable
}

func (Silent) Close(context.Context, string, host.Pull, string) error { return host.ErrUnreachable }

func (Silent) RerunChecks(context.Context, string, host.Pull) error { return host.ErrUnreachable }
