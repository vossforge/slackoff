// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package diff

import (
	"fmt"
	"strings"
	"testing"
)

const sample = `diff --git a/pricing/tax.go b/pricing/tax.go
index 1111111..2222222 100644
--- a/pricing/tax.go
+++ b/pricing/tax.go
@@ -12,5 +12,6 @@ import "math"
 func Total() int {
 	var net int
+	var tax int
-	return net
+	return net + tax
 }
diff --git a/notes.md b/notes.md
new file mode 100644
--- /dev/null
+++ b/notes.md
@@ -0,0 +1,2 @@
+# Notes
+--- not a header, just text
diff --git a/old.txt b/old.txt
deleted file mode 100644
--- a/old.txt
+++ /dev/null
@@ -1 +0,0 @@
-gone
\ No newline at end of file
`

func TestParse(t *testing.T) {
	files := Parse(sample)
	if len(files) != 3 {
		t.Fatalf("files = %d, want 3", len(files))
	}
	f := files[0]
	if f.Name != "pricing/tax.go" || f.Added != 2 || f.Removed != 1 {
		t.Fatalf("file = %s +%d -%d", f.Name, f.Added, f.Removed)
	}
	want := []string{"ctx 12 12", "ctx 13 13", "add 0 14", "del 14 0", "add 0 15", "ctx 15 16"}
	for i, l := range f.Lines {
		if got := fmt.Sprintf("%s %d %d", l.Kind, l.Old, l.New); got != want[i] {
			t.Fatalf("line %d = %q, want %q", i, got, want[i])
		}
	}
	if files[1].Name != "notes.md" || files[1].Added != 2 || files[1].Lines[1].Text != "--- not a header, just text" {
		t.Fatalf("new file = %+v", files[1])
	}
	if files[2].Name != "old.txt" || files[2].Removed != 1 || len(files[2].Lines) != 1 {
		t.Fatalf("deleted file = %+v", files[2])
	}
}

func TestLongFileIsCutAt1500LinesWithOneLineSayingHowMany(t *testing.T) {
	var b strings.Builder
	b.WriteString("--- /dev/null\n+++ b/big.txt\n@@ -0,0 +1,1600 @@\n")
	for i := 0; i < 1600; i++ {
		b.WriteString("+line\n")
	}
	f := Parse(b.String())[0]
	if len(f.Lines) != MaxLines+1 {
		t.Fatalf("lines = %d, want %d", len(f.Lines), MaxLines+1)
	}
	last := f.Lines[MaxLines]
	if last.Kind != "cut" || !strings.HasPrefix(last.Text, "100 ") {
		t.Fatalf("last line = %+v, want a note that 100 lines were cut", last)
	}
	if f.Added != 1600 {
		t.Fatalf("added = %d: the count covers the whole file", f.Added)
	}
}

func TestFileOfExactly1500LinesIsNotCut(t *testing.T) {
	text := "--- /dev/null\n+++ b/big.txt\n@@ -0,0 +1,1500 @@\n" + strings.Repeat("+line\n", 1500)
	if f := Parse(text)[0]; len(f.Lines) != 1500 || f.Lines[1499].Kind != "add" {
		t.Fatalf("lines = %d", len(f.Lines))
	}
}

func TestEmptyDiff(t *testing.T) {
	if files := Parse(""); len(files) != 0 {
		t.Fatalf("files = %v", files)
	}
}
