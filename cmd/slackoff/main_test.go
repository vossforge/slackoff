// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package main

import (
	"path/filepath"
	"testing"
)

func TestPushIsOffWithoutTheDevelopersKeys(t *testing.T) {
	senders, err := pushSenders("", "", "", "com.vossforge.slackoff", "")
	if err != nil || len(senders) != 0 {
		t.Fatalf("%v %v", senders, err)
	}
	if _, err := pushSenders("", "KEY", "TEAM", "com.vossforge.slackoff", ""); err == nil {
		t.Fatal("a key ID without the key is taken")
	}
	missing := filepath.Join(t.TempDir(), "missing")
	if _, err := pushSenders(missing, "KEY", "TEAM", "com.vossforge.slackoff", ""); err == nil {
		t.Fatal("a missing APNs key is taken")
	}
	if _, err := pushSenders("", "", "", "com.vossforge.slackoff", missing); err == nil {
		t.Fatal("a missing Firebase file is taken")
	}
}
