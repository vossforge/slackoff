// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package github

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"
	"unicode"
)

// A field the question does not ask for never comes back, so an invented
// answer that has one tests nothing: the reviews asked of the owner went
// missing once because the answer had reviewRequests where the question no
// longer asked for them.

// selection is what one level of a question asks for, by the key each
// field comes back under (its alias, or its name).
type selection map[string]*picked

type picked struct {
	name string
	sub  selection // nil for a field with no fields of its own
}

// gqlItem is one entry of a selection set as written.
type gqlItem struct {
	key, name string
	sub       []gqlItem // the field's own selection; nil when it has none
	spread    string    // ...Fragment
	inline    []gqlItem // ...on Type { }
	hasSub    bool
}

type gqlParser struct {
	toks []string
	at   int
}

func lexGQL(s string) ([]string, error) {
	var out []string
	for i := 0; i < len(s); {
		c := rune(s[i])
		switch {
		case unicode.IsSpace(c) || c == ',':
			i++
		case c == '#':
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case strings.HasPrefix(s[i:], "..."):
			out = append(out, "...")
			i += 3
		case strings.ContainsRune("{}():[]!$@=", c):
			out = append(out, string(c))
			i++
		case c == '"':
			j := i + 1
			for j < len(s) && s[j] != '"' {
				if s[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(s) {
				return nil, fmt.Errorf("a string is not closed")
			}
			out = append(out, s[i:j+1])
			i = j + 1
		case c == '_' || c == '-' || unicode.IsLetter(c) || unicode.IsDigit(c):
			j := i
			for j < len(s) && (s[j] == '_' || s[j] == '-' || s[j] == '.' || unicode.IsLetter(rune(s[j])) || unicode.IsDigit(rune(s[j]))) {
				j++
			}
			out = append(out, s[i:j])
			i = j
		default:
			return nil, fmt.Errorf("unexpected %q", c)
		}
	}
	return out, nil
}

func (p *gqlParser) peek() string {
	if p.at < len(p.toks) {
		return p.toks[p.at]
	}
	return ""
}

func (p *gqlParser) next() string { t := p.peek(); p.at++; return t }

func (p *gqlParser) expect(t string) error {
	if got := p.next(); got != t {
		return fmt.Errorf("want %q, got %q at token %d", t, got, p.at-1)
	}
	return nil
}

func (p *gqlParser) skipArgs() error {
	if p.peek() != "(" {
		return nil
	}
	depth := 0
	for {
		switch p.next() {
		case "(":
			depth++
		case ")":
			if depth--; depth == 0 {
				return nil
			}
		case "":
			return fmt.Errorf("arguments are not closed")
		}
	}
}

func (p *gqlParser) set() ([]gqlItem, error) {
	if err := p.expect("{"); err != nil {
		return nil, err
	}
	var out []gqlItem
	for p.peek() != "}" {
		if p.peek() == "" {
			return nil, fmt.Errorf("a selection is not closed")
		}
		if p.peek() == "..." {
			p.next()
			if p.peek() == "on" {
				p.next()
				p.next() // the type
				sub, err := p.set()
				if err != nil {
					return nil, err
				}
				out = append(out, gqlItem{inline: sub})
			} else {
				out = append(out, gqlItem{spread: p.next()})
			}
			continue
		}
		key := p.next()
		name := key
		if p.peek() == ":" {
			p.next()
			name = p.next()
		}
		if err := p.skipArgs(); err != nil {
			return nil, err
		}
		it := gqlItem{key: key, name: name}
		if p.peek() == "{" {
			sub, err := p.set()
			if err != nil {
				return nil, err
			}
			it.sub, it.hasSub = sub, true
		}
		out = append(out, it)
	}
	p.next()
	return out, nil
}

// parseQuery reads a question of one operation and its fragments.
func parseQuery(q string) (op []gqlItem, frags map[string][]gqlItem, err error) {
	toks, err := lexGQL(q)
	if err != nil {
		return nil, nil, err
	}
	p := &gqlParser{toks: toks}
	frags = map[string][]gqlItem{}
	for p.peek() != "" {
		switch p.next() {
		case "query":
			if p.peek() != "(" && p.peek() != "{" {
				p.next() // its name
			}
			if err := p.skipArgs(); err != nil {
				return nil, nil, err
			}
			if op, err = p.set(); err != nil {
				return nil, nil, err
			}
		case "fragment":
			name := p.next()
			if err := p.expect("on"); err != nil {
				return nil, nil, err
			}
			p.next()
			sel, err := p.set()
			if err != nil {
				return nil, nil, err
			}
			frags[name] = sel
		default:
			return nil, nil, fmt.Errorf("unexpected %q at token %d", p.toks[p.at-1], p.at-1)
		}
	}
	return op, frags, nil
}

// expand lays fragments into the fields they add, merging fields asked
// for twice.
func expand(items []gqlItem, frags map[string][]gqlItem, into selection) error {
	for _, it := range items {
		switch {
		case it.spread != "":
			f, ok := frags[it.spread]
			if !ok {
				return fmt.Errorf("no fragment %s", it.spread)
			}
			if err := expand(f, frags, into); err != nil {
				return err
			}
		case it.inline != nil:
			if err := expand(it.inline, frags, into); err != nil {
				return err
			}
		default:
			pk := into[it.key]
			if pk == nil {
				pk = &picked{name: it.name}
				into[it.key] = pk
			} else if pk.name != it.name {
				return fmt.Errorf("%s is both %s and %s", it.key, pk.name, it.name)
			}
			if it.hasSub {
				if pk.sub == nil {
					pk.sub = selection{}
				}
				if err := expand(it.sub, frags, pk.sub); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func selectionOf(t *testing.T, q string) selection {
	t.Helper()
	op, frags, err := parseQuery(q)
	if err != nil {
		t.Fatalf("the question does not read: %v", err)
	}
	sel := selection{}
	if err := expand(op, frags, sel); err != nil {
		t.Fatal(err)
	}
	return sel
}

// unasked lists where an answer has a field the question does not ask for.
func unasked(v any, sel selection, at string) []string {
	var out []string
	switch v := v.(type) {
	case []any:
		for _, e := range v {
			out = append(out, unasked(e, sel, at+"[]")...)
		}
	case map[string]any:
		for k, e := range v {
			pk, ok := sel[k]
			if !ok {
				out = append(out, at+"."+k)
				continue
			}
			if pk.sub != nil {
				out = append(out, unasked(e, pk.sub, at+"."+k)...)
			}
		}
	}
	return out
}

// answered checks an invented answer against the question: every field in
// it must be one the question asks for.
func answered(t *testing.T, query, answer string) {
	t.Helper()
	var a struct {
		Data any `json:"data"`
	}
	if err := json.Unmarshal([]byte(answer), &a); err != nil {
		t.Fatal(err)
	}
	if extra := unasked(a.Data, selectionOf(t, query), "data"); len(extra) > 0 {
		sort.Strings(extra)
		t.Errorf("the invented answer has fields the question does not ask for, so GitHub never sends them: %v", slices.Compact(extra))
	}
}

// fieldsOf lists every field name a selection asks for, at any depth.
func fieldsOf(sel selection, into map[string]bool) {
	for _, pk := range sel {
		into[pk.name] = true
		if pk.sub != nil {
			fieldsOf(pk.sub, into)
		}
	}
}

// githubFields are the fields of GitHub's GraphQL schema the questions
// use, as the schema names them; a field that is not one is refused, and
// the whole answer with it.
var githubFields = strings.Fields(`
search nodes
number title url body isDraft merged createdAt updatedAt baseRefName headRefName headRefOid mergeable
author login repository nameWithOwner defaultBranchRef name viewerPermission
timelineItems requestedReviewer reviewRequests __typename
reviewDecision mergeStateStatus latestReviews state submittedAt
commits commit messageHeadline statusCheckRollup contexts status conclusion detailsUrl context description targetUrl
reviewThreads id isResolved isOutdated path line originalLine diffSide comments diffHunk
oid abbreviatedOid committedDate user totalCount`)

func TestThePullsQuestionIsWhole(t *testing.T) {
	for _, l := range []string{"MAX_", "$mine", "$merged", "$asked"} {
		body := pullsQuery[strings.Index(pullsQuery, "{"):]
		if l == "MAX_" && strings.Contains(pullsQuery, l) || l != "MAX_" && !strings.Contains(body, l) {
			t.Errorf("%s: every limit is written in and every variable used", l)
		}
	}
	sel := selectionOf(t, pullsQuery)
	all := map[string]bool{}
	fieldsOf(sel, all)
	for f := range all {
		if !slices.Contains(githubFields, f) {
			t.Errorf("%s is not a field GitHub knows", f)
		}
	}
	// what the asked list is read by: who is asked, and when
	asked := sel["asked"].sub["nodes"].sub
	for _, f := range []string{"reviewRequests", "timelineItems", "repository", "number"} {
		if asked[f] == nil {
			t.Errorf("the reviews asked of the owner do not ask for %s", f)
		}
	}
	if rr := asked["reviewRequests"]; rr != nil && rr.sub["nodes"].sub["requestedReviewer"].sub["name"] == nil {
		t.Error("a review asked of a team does not ask for the team's name")
	}
}

func TestTheInventedAnswersAreOnesGitHubWouldGive(t *testing.T) {
	answered(t, pullsQuery, pullsAnswer)
}

func TestTheQuestionCheckCatchesAFieldNotAskedFor(t *testing.T) {
	sel := selectionOf(t, `query { asked: search(first: 1) { nodes { ...pull } } } fragment pull on PullRequest { number }`)
	got := unasked(map[string]any{"asked": map[string]any{"nodes": []any{map[string]any{"number": 1, "reviewRequests": map[string]any{}}}}}, sel, "data")
	if !slices.Equal(got, []string{"data.asked.nodes[].reviewRequests"}) {
		t.Errorf("found %v", got)
	}
	if _, _, err := parseQuery(`query { a { b }`); err == nil {
		t.Error("a question not closed reads")
	}
}
