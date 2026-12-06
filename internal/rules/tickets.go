// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package rules

import (
	"regexp"
	"slices"
	"strings"

	"github.com/vossforge/slackoff/internal/model"
)

// One ticket of the tracker is often done in several pull requests, one in
// each repository, and one pull request sometimes does a couple of tickets.
// The owner reads their pull requests by ticket: the key a pull request
// names (ABC-12, in Jira or YouTrack) is found here, once, for every page.

// keyShape is a tracker key as written: a project's letters, a dash, a number.
// Where it begins and ends is checked by hand, as RE2 cannot look around:
// ABC-12 is a key in "feature/abc-12_fix" and in "(ABC-12)", not in "XABC-12".
var keyShape = regexp.MustCompile(`[A-Z][A-Z0-9_]{0,19}-[0-9]{1,9}`)

// notTickets are words of the trade with the shape of a key.
var notTickets = map[string]bool{"UTF": true, "SHA": true, "ISO": true, "RFC": true, "CVE": true, "TLS": true, "SSL": true,
	"HTTP": true, "AES": true, "RSA": true, "ECMA": true, "ES": true, "IPV": true, "PEP": true, "GO": true, "JDK": true, "API": true}

// keysIn finds the keys a text names, in order, each once. A key whose
// project is not known counts only where loose is true: in a title, written
// in capitals. Elsewhere (a branch, a description, a commit) a number like
// fix-2024 is no ticket unless its project is known.
func keysIn(text string, known map[string]bool, loose bool) []string {
	var out []string
	upper := asciiUpper(text) // the same length as the text, so a place in one is the place in the other
	for _, at := range keyShape.FindAllStringIndex(upper, -1) {
		if at[0] > 0 && isWordByte(upper[at[0]-1]) {
			continue
		}
		if at[1] < len(upper) && upper[at[1]] >= '0' && upper[at[1]] <= '9' {
			continue
		}
		// feature_abc-12: the parts after an underscore are tried too
		whole := upper[at[0]:at[1]]
		tries := []string{whole}
		for i := 0; i < len(whole); i++ {
			if whole[i] == '_' && i+1 < len(whole) && whole[i+1] >= 'A' && whole[i+1] <= 'Z' {
				tries = append(tries, whole[i+1:])
			}
		}
		for _, k := range tries {
			project, _, _ := strings.Cut(k, "-")
			ok := known[project] || (loose && len(project) >= 2 && !notTickets[project] && text[at[0]:at[1]] == whole)
			if ok {
				if !slices.Contains(out, k) {
					out = append(out, k)
				}
				break
			}
		}
	}
	return out
}

func asciiUpper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 'a' + 'A'
		}
	}
	return string(b)
}

func isWordByte(b byte) bool {
	return b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z' || b >= '0' && b <= '9'
}

// projectOf is the project part of a key: ABC of ABC-12.
func projectOf(key string) string {
	p, _, _ := strings.Cut(strings.ToUpper(key), "-")
	return p
}

// PullTickets says which tracker tickets each pull request is for, the main
// one first: the task that holds it, the task of its key, the task whose
// tracker links it, then the keys its title, branch, description and commit
// messages name. A project is known when a task, a review request or the
// title of one of the owner's pull requests names it.
func PullTickets(f *model.Facts) map[string][]string {
	known := map[string]bool{}
	for _, t := range f.Tasks {
		if t.Key != "" {
			known[projectOf(t.Key)] = true
		}
	}
	for _, r := range f.ReviewRequests {
		for _, k := range r.Tickets {
			known[projectOf(k)] = true
		}
	}
	all := slices.Concat(f.PullRequests, f.OtherPulls)
	for _, p := range all {
		for _, k := range append(keysIn(p.Title, nil, true), p.Task, p.Key) {
			if k != "" {
				known[projectOf(k)] = true
			}
		}
	}
	linked := map[string][]string{} // a pull request's address -> the tasks whose tracker links it
	for _, t := range f.Tasks {
		for _, l := range t.TrackerPulls {
			linked[l] = append(linked[l], t.Key)
		}
	}
	out := map[string][]string{}
	for _, p := range all {
		if _, done := out[p.ID]; done {
			continue
		}
		var keys []string
		add := func(ks ...string) {
			for _, k := range ks {
				if k != "" && !slices.Contains(keys, k) {
					keys = append(keys, k)
				}
			}
		}
		add(p.Task, p.Key)
		if p.Link != "" {
			add(linked[p.Link]...)
		}
		add(keysIn(p.Title, known, true)...)
		add(keysIn(p.Head, known, false)...)
		add(keysIn(p.Description, known, false)...)
		for _, c := range p.CommitTitles {
			add(keysIn(c, known, false)...)
		}
		if len(keys) > 0 {
			out[p.ID] = keys
		}
	}
	return out
}
