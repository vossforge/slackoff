// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/vossforge/slackoff/internal/action"
)

// Handled elsewhere before an action reaches live.Do: the switch between the
// test data and one's own (mode.Switch) and the backup (backup.Source).
var wrapped = map[string]string{
	"mode.set":     "../mode/mode.go",
	"setup.finish": "../mode/mode.go",
	"backup.run":   "../backup/source.go",
}

// Every action the server takes works with one's own data, or is one only
// the test data's pages send. That list is the one web/testdata/reach.mjs
// keeps: it presses every button of one's own pages and fails when any of
// them sends one.
func TestEveryActionWorksWithOnesOwnDataOrIsNeverOfferedThere(t *testing.T) {
	src, err := os.ReadFile("live.go")
	if err != nil {
		t.Fatal(err)
	}
	body := string(src)
	start := strings.Index(body, "func (l *Live) Do(")
	end := strings.Index(body, "default: // what only the test data has")
	if start < 0 || end < start {
		t.Fatal("live.Do's switch is not where this test looks for it")
	}
	handled := map[string]bool{}
	for _, c := range regexp.MustCompile(`(?m)^\tcase ([^:]+):`).FindAllStringSubmatch(body[start:end], -1) {
		for _, s := range regexp.MustCompile(`"([\w.]+)"`).FindAllStringSubmatch(c[1], -1) {
			handled[s[1]] = true
		}
	}

	js, err := os.ReadFile("../../web/testdata/reach.mjs")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`TEST_DATA_ONLY = \[([^\]]*)\]`).FindSubmatch(js)
	if m == nil {
		t.Fatal("reach.mjs has no TEST_DATA_ONLY")
	}
	testDataOnly := map[string]bool{}
	for _, s := range regexp.MustCompile(`"([\w.]+)"`).FindAllSubmatch(m[1], -1) {
		testDataOnly[string(s[1])] = true
	}

	for ty, file := range wrapped {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(src), `"`+ty+`"`) {
			t.Errorf("%s is said to be handled in %s, and is not", ty, file)
		}
	}

	types := action.Types()
	sort.Strings(types)
	var lost []string
	for _, ty := range types {
		n := 0
		for _, in := range []bool{handled[ty], wrapped[ty] != "", testDataOnly[ty]} {
			if in {
				n++
			}
		}
		switch {
		case n == 0:
			lost = append(lost, ty)
		case n > 1:
			t.Errorf("%s is both handled and listed as test data only", ty)
		}
	}
	if len(lost) > 0 {
		t.Errorf("these actions are refused with one's own data, and no test keeps them off its pages: %v\n"+
			"handle them in live.Do, or add them to TEST_DATA_ONLY in web/testdata/reach.mjs", lost)
	}
	for ty := range testDataOnly {
		if !slices.Contains(types, ty) {
			t.Errorf("TEST_DATA_ONLY names %s, which is no action", ty)
		}
	}
}

// The file chooser sends knowledge.try only when the knowledge says it
// pretends; one's own never does, so a file is really uploaded.
func TestOnesOwnKnowledgeDoesNotPretend(t *testing.T) {
	f, _, _ := working(t)
	if k := f.Facts().Knowledge; k != nil && k.Pretend {
		t.Error("one's own knowledge pretends: a chosen file would not be uploaded")
	}
}
