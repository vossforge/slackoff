// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"regexp"
	"slices"
	"strings"

	"github.com/vossforge/slackoff/internal/model"
)

// One piece of work often shows up three times: someone asks for it in the
// chat, it is an issue in the tracker, and a pull request does it. They
// name the same tracker key (PAY-12): in the message, in the branch or in
// the title. linkByKey joins them on that key, so the owner sees one item.

// trackerKey is a tracker's issue key: a project's letters, a dash, a number.
var trackerKey = regexp.MustCompile(`\b[A-Z][A-Z0-9]{1,9}-[0-9]{1,6}\b`)

// keysIn finds the tracker keys a text names, at most a few, each once.
func keysIn(text string) []string {
	var out []string
	for _, k := range trackerKey.FindAllString(text, 5) {
		if !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}

// keysOf keeps the keys the agent says a message names that really have
// the shape of one, and adds those its summary names.
func keysOf(said []string, summary string) []string {
	var out []string
	for _, k := range said {
		if k = strings.ToUpper(strings.TrimSpace(k)); k != "" && trackerKey.FindString(k) == k && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	for _, k := range keysIn(summary) {
		if !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	if len(out) > 5 {
		out = out[:5]
	}
	return out
}

// prKey finds the tracker key a pull request's branch, title or description names,
// among the keys known: a branch is written in small letters
// (pay-12-rounding), and a number like fix-2024 is no key unless a task or
// a message names it.
func prKey(p model.PullRequest, known map[string]bool) string {
	for _, k := range slices.Concat(keysIn(strings.ToUpper(p.Head)), keysIn(p.Title), keysIn(p.Description)) {
		if known[k] {
			return k
		}
	}
	return ""
}

// linkByKey joins what names the same tracker key: a message that asks for
// work a task already covers gets that task, and a message about a pull
// request gets the pull request; a pull request no task holds is linked to
// the task of its key, and stays on Home.
func linkByKey(f *model.Facts, chatKeys map[string][]string) {
	tasks, known := map[string]bool{}, map[string]bool{}
	for _, t := range f.Tasks {
		tasks[t.Key], known[t.Key] = true, true
	}
	for _, keys := range chatKeys {
		for _, k := range keys {
			known[k] = true
		}
	}
	prs := map[string]string{} // a key, and the pull request of it
	for i := range f.PullRequests {
		p := &f.PullRequests[i]
		key := p.Task
		if key == "" {
			key = prKey(*p, known)
			if tasks[key] {
				p.Key = key
			}
		}
		if key != "" && prs[key] == "" {
			prs[key] = p.ID
		}
	}
	for i := range f.Chat.Items {
		c := &f.Chat.Items[i]
		for _, k := range chatKeys[c.ID] {
			if c.Task == "" && tasks[k] {
				c.Task = k
			}
			if c.PR == "" && prs[k] != "" {
				c.PR = prs[k]
			}
		}
	}
}
