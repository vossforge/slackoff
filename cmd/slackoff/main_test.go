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

// In the container /repos is a folder of the image until a folder of the
// host is mounted there; only then is it a mount point of its own.
func TestReposIsMountedOnlyWhenListedAsAMountPoint(t *testing.T) {
	const info = "22 1 0:21 / / rw - overlay overlay rw\n" +
		"30 22 254:1 /volumes/data/_data /data rw - ext4 /dev/vda1 rw\n" +
		"31 22 0:44 /code /repos rw - fakeowner shared rw\n" +
		"32 22 0:44 /my\\040notes /agent/my\\040notes ro - fakeowner shared rw\n"
	if !mountPoint(info, "/repos/") || !mountPoint(info, "/agent/my notes") {
		t.Error("a mounted folder is not seen")
	}
	if mountPoint(info, "/backup") || mountPoint("22 1 0:21 / / rw - overlay overlay rw\n", "/repos") {
		t.Error("a folder of the image is seen as mounted")
	}
}
