// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/rules"
)

// Someone in the team chat asks the owner to look at a pull request: the
// message links it, or names it (PR #12). linkPulls finds which pull
// request that is among those read from the code host, and the ticket it
// is for (from its title, branch or description, else from the message).
// The message then shows the pull request's link and the ticket's key, with
// a quiet mark when the ticket is assigned to the owner. A ticket that is
// someone else's is shown all the same: the message is never dropped for it.

const maxPulls = 3

var (
	// pullAddress is a pull request's address on GitHub, or a merge
	// request's on a GitLab: the host, the repository's path, the number.
	pullAddress = regexp.MustCompile(`^https://([a-z0-9][a-z0-9.-]{0,120})/((?:[\w.-]+/)+[\w.-]+?)/(pull|-/merge_requests)/(\d{1,7})(?:[/?#].*)?$`)
	// pullNamed is a pull request named by number: acme/shop#12, or #12.
	pullNamed = regexp.MustCompile(`^(?:([\w.-]+/[\w.-]+))?[#!](\d{1,7})$`)
	// closesIssue is a description's "Fixes #12" or "closes acme/shop#12".
	closesIssue = regexp.MustCompile(`(?i)\b(?:close[sd]?|fix(?:e[sd])?|resolve[sd]?)\s+([\w.-]+/[\w.-]+)?#(\d{1,7})\b`)
)

// pullRef is one pull request a message links or names.
type pullRef struct {
	host, repo string // empty when the message gave only a number
	number     int
	link       string // the address, rebuilt from its parts; empty when named by number
}

// pullsOf keeps the pull requests the agent says a message links or names
// that really have the shape of one, each once, at most a few.
func pullsOf(said []string) []string {
	var out []string
	for _, s := range said {
		r, ok := parsePull(s)
		if !ok {
			continue
		}
		k := r.link
		if k == "" {
			k = r.repo + "#" + strconv.Itoa(r.number)
		}
		if !slices.Contains(out, k) {
			out = append(out, k)
		}
		if len(out) == maxPulls {
			break
		}
	}
	return out
}

func parsePull(s string) (pullRef, bool) {
	s = strings.Trim(strings.TrimSpace(s), "<>()[].,;")
	if m := pullAddress.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[4])
		host, repo := strings.ToLower(m[1]), m[2]
		if n == 0 || strings.Contains(host, "..") {
			return pullRef{}, false
		}
		return pullRef{host: host, repo: repo, number: n, link: "https://" + host + "/" + repo + "/" + m[3] + "/" + m[4]}, true
	}
	if m := pullNamed.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[2])
		if n == 0 {
			return pullRef{}, false
		}
		return pullRef{repo: m[1], number: n}, true
	}
	return pullRef{}, false
}

// knownPull is a pull request read from the code host: the owner's own, or
// one someone asked the owner to review.
type knownPull struct {
	id      string // set for the owner's own: the app opens it
	repo    string
	number  int
	link    string
	tickets []string
}

// sameRepo says whether two names are one repository: acme/shop and shop
// are, when only the one is written in full.
func sameRepo(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	return a == b || strings.HasSuffix(a, "/"+b) || strings.HasSuffix(b, "/"+a)
}

// find is the pull request a reference means: by its address, or by its
// repository and number; a bare number only when one pull request alone has it.
func (r pullRef) find(known []knownPull) (knownPull, bool) {
	var hits []knownPull
	for _, p := range known {
		switch {
		case r.link != "" && strings.EqualFold(strings.TrimRight(p.link, "/"), r.link):
			return p, true
		case p.number != r.number:
		case r.repo != "" && sameRepo(p.repo, r.repo):
			if r.host == "" || strings.Contains(strings.ToLower(p.link), "://"+r.host+"/") {
				return p, true
			}
		case r.repo == "":
			hits = append(hits, p)
		}
	}
	if len(hits) == 1 {
		return hits[0], true
	}
	return knownPull{}, false
}

// ticketsOf finds the tickets a pull request is for: the tracker keys its
// title names; those its branch or description names, when their project
// is one the owner's tasks or messages know (UTF-8 is no ticket); and, with
// GitHub or GitLab as the tracker, the issues it says it closes.
func ticketsOf(title, head, body, repo, system string, projects map[string]bool) []string {
	var out []string
	add := func(k string) {
		if k != "" && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	for _, k := range keysIn(title) {
		add(k)
	}
	for _, k := range append(keysIn(strings.ToUpper(head)), keysIn(body)...) {
		if p, _, _ := strings.Cut(k, "-"); projects[p] {
			add(k)
		}
	}
	if system == "github" || system == "gitlab" {
		for _, m := range closesIssue.FindAllStringSubmatch(title+"\n"+body, 5) {
			r := m[1]
			if r == "" {
				r = repo
			}
			if r != "" {
				add(r + "#" + m[2])
			}
		}
	}
	return out
}

// linkPulls gives each message that links or names a pull request its link
// and its ticket. ticket says where a key is read and whether it is the owner's.
func linkPulls(f *model.Facts, pulls, keys map[string][]string, system string, ticket func(key string) (link string, mine bool)) {
	if len(pulls) == 0 {
		return
	}
	projects, hosts := map[string]bool{}, map[string]bool{"github.com": true, "gitlab.com": true}
	for _, t := range f.Tasks {
		p, _, _ := strings.Cut(t.Key, "-")
		projects[p] = true
	}
	for _, ks := range keys {
		for _, k := range ks {
			p, _, _ := strings.Cut(k, "-")
			projects[p] = true
		}
	}
	var known []knownPull
	note := func(p knownPull) {
		if u, err := url.Parse(p.link); err == nil && u.Scheme == "https" && u.Host != "" {
			hosts[strings.ToLower(u.Host)] = true
		}
		known = append(known, p)
	}
	for _, p := range f.PullRequests {
		t := ticketsOf(p.Title, p.Head, p.Description, p.Repo, system, projects)
		for _, k := range []string{p.Key, p.Task} {
			if k != "" && !slices.Contains(t, k) {
				t = append([]string{k}, t...)
			}
		}
		note(knownPull{id: p.ID, repo: p.Repo, number: p.Number, link: p.Link, tickets: t})
	}
	for _, r := range f.ReviewRequests {
		t := slices.Clone(r.Tickets)
		for _, k := range ticketsOf(r.Title, r.Head, r.Description, r.Repo, system, projects) {
			if !slices.Contains(t, k) {
				t = append(t, k)
			}
		}
		note(knownPull{repo: r.Repo, number: r.Number, link: r.Link, tickets: t})
	}
	for i := range f.Chat.Items {
		c := &f.Chat.Items[i]
		var tickets []string
		for _, s := range pulls[c.ID] {
			r, ok := parsePull(s)
			if !ok {
				continue
			}
			if p, ok := r.find(known); ok {
				// the pull request the message links wins over one of the same key
				c.PRLink, c.PR, tickets = p.link, p.id, p.tickets
				break
			}
			// not read from the code host: its address is shown where the
			// host is one the owner's pull requests come from, or a public one
			if r.link != "" && hosts[r.host] {
				c.PRLink, c.PR = r.link, ""
				break
			}
		}
		if c.PRLink == "" {
			continue
		}
		for _, k := range append(slices.Clone(tickets), keys[c.ID]...) {
			c.Ticket = k
			c.TicketLink, c.TicketMine = ticket(k)
			break
		}
	}
}

// ticketLinks opens in the tracker each ticket a pull request is for that is
// no task of the owner's; nil when there is none it knows the address of.
func ticketLinks(f *model.Facts, ticket func(key string) (link string, mine bool)) map[string]string {
	var out map[string]string
	add := func(k string) {
		if link, mine := ticket(k); !mine && strings.HasPrefix(link, "https://") {
			if out == nil {
				out = map[string]string{}
			}
			out[k] = link
		}
	}
	for _, keys := range rules.PullTickets(f) {
		for _, k := range keys {
			add(k)
		}
	}
	for _, r := range f.ReviewRequests {
		for _, k := range r.Tickets {
			add(k)
		}
	}
	return out
}

// ticketWhere says of a tracker key where it is read and whether it is the
// owner's: a task of theirs is, any other one is not, and is linked in the
// tracker the owner chose where its address is known.
func (l *Live) ticketWhere(f *model.Facts) (system string, where func(string) (string, bool)) {
	mine := map[string]string{}
	for _, t := range f.Tasks {
		mine[t.Key] = t.Link
	}
	var t tracked
	if k, ok := trackerFeed(f.Settings); ok {
		if s := l.fed(k.id); len(s.Data) > 0 && json.Unmarshal(s.Data, &t) == nil {
			t.Site = t.checkedSite()
		}
	}
	if t.System == "" {
		if k, ok := trackerKindOf(f.Settings.Tracker); ok {
			t.System = k.id
		}
	}
	return t.System, func(key string) (string, bool) {
		if link, ok := mine[key]; ok {
			if link == "" {
				link = issueLink(tracked{System: t.System, Site: t.Site}, key)
			}
			return link, true
		}
		return issueLink(tracked{System: t.System, Site: t.Site}, key), false
	}
}
