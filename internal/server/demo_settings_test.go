// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package server

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Settings on the test data is drawn from the test data's own snapshot; the
// check of the page is in JavaScript and needs node.
func TestSettingsOnTheTestDataAreFilled(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	ts, _ := newServer(t)
	r := call(t, ts, "GET", "/api/snapshot", "")
	snap := filepath.Join(t.TempDir(), "snapshot.json")
	if err := os.WriteFile(snap, []byte(r.raw), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, "../../web/testdata/demosettings.mjs", snap).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestATestDataPickChangesOnlyTheTestData(t *testing.T) {
	ts, src := newServer(t)
	if r := call(t, ts, "POST", "/api/action", `{"type":"pick.set","scope":"repo","id":"lantern/docs","mode":"working"}`); r.status != 200 {
		t.Fatalf("pick.set = %d %s", r.status, r.raw)
	}
	list := src.Facts().Setup.Picks.Repos
	for _, i := range list.Items {
		if i.ID == "lantern/docs" && i.State != "working" {
			t.Fatalf("not picked: %+v", i)
		}
	}
	if len(list.Proposals) != 0 {
		t.Fatalf("a picked proposal is still proposed: %+v", list.Proposals)
	}
}
