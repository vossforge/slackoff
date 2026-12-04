// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package diff turns unified diff text into files and numbered lines.
package diff

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/vossforge/slackoff/internal/model"
)

// MaxLines is how many lines of one file are kept; the rest is replaced by
// one line saying how many were cut.
const MaxLines = 1500

var hunk = regexp.MustCompile(`^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@`)

// Parse reads the output of a unified diff.
func Parse(text string) []model.DiffFile {
	files := []model.DiffFile{}
	var cur *model.DiffFile
	var oldName string
	oldLine, newLine, cut, inHunk := 0, 0, 0, false

	finish := func() {
		if cur != nil && cut > 0 {
			cur.Lines = append(cur.Lines, model.DiffLine{Kind: "cut", Text: fmt.Sprintf("%d more lines are not shown", cut)})
		}
		cut = 0
	}
	add := func(l model.DiffLine) {
		if len(cur.Lines) >= MaxLines {
			cut++
			return
		}
		cur.Lines = append(cur.Lines, l)
	}

	for _, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			finish()
			cur, inHunk = nil, false
		case !inHunk && strings.HasPrefix(line, "--- "):
			oldName = fileName(line[4:])
		case !inHunk && strings.HasPrefix(line, "+++ "):
			finish()
			name := fileName(line[4:])
			if name == "" {
				name = oldName // a deleted file
			}
			files = append(files, model.DiffFile{Name: name, Lines: []model.DiffLine{}})
			cur = &files[len(files)-1]
		case cur != nil && hunk.MatchString(line):
			m := hunk.FindStringSubmatch(line)
			oldLine, _ = strconv.Atoi(m[1])
			newLine, _ = strconv.Atoi(m[2])
			inHunk = true
		case cur == nil || !inHunk:
			// file headers such as "new file mode" or "index"
		case strings.HasPrefix(line, "+"):
			cur.Added++
			add(model.DiffLine{Kind: "add", New: newLine, Text: line[1:]})
			newLine++
		case strings.HasPrefix(line, "-"):
			cur.Removed++
			add(model.DiffLine{Kind: "del", Old: oldLine, Text: line[1:]})
			oldLine++
		case strings.HasPrefix(line, `\`):
			// "\ No newline at end of file"
		default:
			add(model.DiffLine{Kind: "ctx", Old: oldLine, New: newLine, Text: strings.TrimPrefix(line, " ")})
			oldLine++
			newLine++
		}
	}
	finish()
	return files
}

func fileName(s string) string {
	s = strings.TrimSpace(s)
	if s == "/dev/null" {
		return ""
	}
	if strings.HasPrefix(s, "a/") || strings.HasPrefix(s, "b/") {
		return s[2:]
	}
	return s
}
