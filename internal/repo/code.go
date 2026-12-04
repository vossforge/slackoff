// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package repo

import (
	"errors"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// What reading the code of a commit is held to, so that one odd repository
// cannot fill the page or the memory.
const (
	MaxFiles = 20_000    // files listed
	MaxFile  = 1_000_000 // bytes of one file shown
	MaxFound = 300       // lines found for one name
	MaxWord  = 100       // letters of a name that is looked for
)

// ErrNotText is returned for a file that is not text or too large to show.
var ErrNotText = errors.New("this file is not text, or too large to show")

// Has says whether the repository in dir holds this commit.
func Has(dir, rev string) bool {
	return rev != "" && !strings.HasPrefix(rev, "-") && exists(dir, rev+"^{commit}")
}

// Files lists the files a commit holds.
func Files(dir, rev string) ([]string, error) {
	out, err := git(dir, "ls-tree", "-r", "--name-only", "-z", rev)
	if err != nil {
		return nil, err
	}
	names := strings.Split(strings.TrimRight(out, "\x00"), "\x00")
	if len(names) == 1 && names[0] == "" {
		return nil, nil
	}
	return names[:min(len(names), MaxFiles)], nil
}

// File returns one file as the commit holds it. The path is one inside the
// commit: git knows nothing outside it.
func File(dir, rev, path string) (string, error) {
	if path == "" || strings.ContainsAny(path, "\x00\n") {
		return "", errors.New("no such file")
	}
	text, err := git(dir, "show", rev+":"+path)
	switch {
	case err != nil:
		return "", errors.New("no such file")
	case len(text) > MaxFile || strings.ContainsRune(text, 0) || !utf8.ValidString(text):
		return "", ErrNotText
	}
	return text, nil
}

// Found is one line on which a name stands.
type Found struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

// Word says whether text can be looked for as a name: one word of letters,
// digits and the signs names are made of.
func Word(text string) bool {
	if n := utf8.RuneCountInString(text); n < 2 || n > MaxWord {
		return false
	}
	for _, r := range text {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("_$.-", r) {
			return false
		}
	}
	return true
}

// Uses finds the lines of a commit on which a name stands as a whole word,
// and says whether there were more than it returns.
func Uses(dir, rev, word string) ([]Found, bool, error) {
	if !Word(word) {
		return nil, false, errors.New("this is not a name that can be looked for")
	}
	out, err := git(dir, "grep", "-n", "-w", "-F", "-I", "-z", "-e", word, rev, "--")
	if err != nil { // git grep fails when nothing is found
		return nil, false, nil
	}
	var found []Found
	for _, line := range strings.Split(out, "\n") {
		// rev:path NUL line NUL text
		parts := strings.SplitN(strings.TrimPrefix(line, rev+":"), "\x00", 3)
		if len(parts) != 3 {
			continue
		}
		n, err := strconv.Atoi(parts[1])
		if err != nil {
			continue
		}
		if len(found) == MaxFound {
			return found, true, nil
		}
		text := strings.TrimRight(parts[2], "\r")
		if len(text) > 300 {
			text = strings.ToValidUTF8(text[:300], "")
		}
		found = append(found, Found{File: parts[0], Line: n, Text: text})
	}
	return found, false, nil
}
