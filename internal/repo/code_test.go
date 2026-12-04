// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package repo

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheCodeOfACommitIsReadNotTheFolder(t *testing.T) {
	_, r := shop(t)
	if err := os.Mkdir(filepath.Join(r.Dir, "price"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, r.Dir, "price/round.go", "package price\n\n// Round rounds half up.\nfunc Round(cents int) int { return cents }\n")
	write(t, r.Dir, "price/total.go", "package price\n\nfunc Total(a, b int) int { return Round(a) + Round(b) }\n\nvar Rounded = true\n")
	write(t, r.Dir, "logo.bin", "PNG\x00\x01")
	run(t, r.Dir, "add", ".")
	run(t, r.Dir, "commit", "-q", "-m", "prices")
	write(t, r.Dir, "price/later.go", "package price\n\nvar later = Round(1)\n") // not committed: not part of the commit

	if !Has(r.Dir, "HEAD") || Has(r.Dir, "0123456789012345678901234567890123456789") || Has(r.Dir, "--all") {
		t.Fatal("which commits the repository holds")
	}
	files, err := Files(r.Dir, "HEAD")
	if err != nil || !strings.Contains(strings.Join(files, " "), "price/round.go price/total.go") || strings.Contains(strings.Join(files, " "), "later") {
		t.Fatalf("files = %v, %v", files, err)
	}

	text, err := File(r.Dir, "HEAD", "price/round.go")
	if err != nil || !strings.HasPrefix(text, "package price\n") {
		t.Fatalf("the file: %q, %v", text, err)
	}
	if _, err := File(r.Dir, "HEAD", "logo.bin"); !errors.Is(err, ErrNotText) {
		t.Errorf("a file that is not text: %v", err)
	}
	for _, path := range []string{"", "price/later.go", "../" + r.Name + "/price/round.go", "/etc/hosts", "price/round.go\n"} {
		if _, err := File(r.Dir, "HEAD", path); err == nil {
			t.Errorf("%q was read", path)
		}
	}

	found, more, err := Uses(r.Dir, "HEAD", "Round")
	if err != nil || more || len(found) != 3 { // "rounds" in the comment and "Rounded" are other words
		t.Fatalf("uses = %+v, more %v, %v", found, more, err)
	}
	if found[1] != (Found{File: "price/round.go", Line: 4, Text: "func Round(cents int) int { return cents }"}) || found[2].File != "price/total.go" || found[2].Line != 3 {
		t.Errorf("uses = %+v", found)
	}
	if found, _, err := Uses(r.Dir, "HEAD", "Nowhere"); err != nil || len(found) != 0 {
		t.Errorf("a name nobody uses: %+v, %v", found, err)
	}
	for _, word := range []string{"", "a", "two words", "-e", "x; rm", strings.Repeat("a", MaxWord+1)} {
		if _, _, err := Uses(r.Dir, "HEAD", word); err == nil && word != "-e" {
			t.Errorf("%q was looked for", word)
		}
	}
}
