// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package host

import (
	"strings"
	"testing"
)

// The code above a comment is the last few lines of its changes, with their
// marks, the line of the comment last; the hunk's header and blank ends go.
func TestCodeAboveKeepsTheLastLinesWithTheirMarks(t *testing.T) {
	hunk := "@@ -1,7 +1,8 @@\r\n a := 1\r\n b := 2\n-c := 3\n+c := 4\n+d := 5   \n\\ No newline at end of file\n e := 6\n\n"
	if got, want := CodeAbove(hunk), "-c := 3\n+c := 4\n+d := 5\n e := 6"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := CodeAbove(""); got != "" {
		t.Errorf("nothing to show: %q", got)
	}
	if got := CodeAbove("+" + strings.Repeat("x", 500)); len([]rune(got)) != 200 {
		t.Errorf("a long line is clipped: %d", len(got))
	}
}
