// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package youtrack

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// A made-up YouTrack whose fields are named as its admins liked: the state
// is "Stage", the owner is the "Developer" of some issues and in the
// "Team" of another, and no field is called Assignee, so "for: me" is not
// a search it takes. Its work is issues with subtasks.

const (
	stage  = `{"name":"Stage","$type":"StateIssueCustomField","value":{"name":"%s","isResolved":%v,"$type":"StateBundleElement"}}`
	dev    = `{"name":"Developer","$type":"SingleUserIssueCustomField","value":{"login":"%s","fullName":"%s","$type":"User"}}`
	team   = `{"name":"Team","$type":"MultiUserIssueCustomField","value":[{"login":"someone-else","$type":"User"},{"login":"%s","$type":"User"}]}`
	nobody = `{"name":"Developer","$type":"SingleUserIssueCustomField","value":null}`
)

func fields(f ...string) string { return `"customFields":[` + strings.Join(f, ",") + `]` }

// The owner's issue holds two subtasks, one open and assigned to a
// colleague, one resolved.
var (
	openSub     = `{"idReadable":"APP-11","summary":"Draw the form","updated":1764892800000,"project":{"shortName":"APP"},` + fields(fmt.Sprintf(stage, "Open", false), fmt.Sprintf(dev, "someone-else", "A Colleague")) + `}`
	doneSub     = `{"idReadable":"APP-12","summary":"Agree on the fields","updated":1764892800000,"resolved":1764892800000,"project":{"shortName":"APP"},` + fields(fmt.Sprintf(stage, "Done", true)) + `}`
	otherRef    = `{"idReadable":"OPS-3","summary":"Move the servers"}`
	parentIssue = `{"idReadable":"APP-10","summary":"Sign up with a phone number","updated":1764979200000,"project":{"shortName":"APP"},` +
		fields(fmt.Sprintf(stage, "In Progress", false), fmt.Sprintf(dev, "example-user", "Example User"))
	// the owner's subtask under a parent of someone else's, in another project
	mineUnderOther = `{"idReadable":"APP-20","summary":"Check the backups","updated":1764806400000,"project":{"shortName":"APP"},` +
		fields(fmt.Sprintf(stage, "Open", false), fmt.Sprintf(team, "example-user"))
	notMine = `{"idReadable":"APP-30","summary":"Not the owner's","updated":1764720000000,"project":{"shortName":"APP"},` + fields(fmt.Sprintf(stage, "Open", false), nobody)
)

// issuesFake answers the searches; newer says whether it knows the parent
// and subtasks fields, and assignee whether "for: me" is a search it takes.
type issuesFake struct {
	newer, assignee bool
	mu              sync.Mutex
	asked           []string
}

func (f *issuesFake) server(t *testing.T) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q, fl := r.URL.Query().Get("query"), r.URL.Query().Get("fields")
		f.mu.Lock()
		f.asked = append(f.asked, q)
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		bad := func(why string) {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprintf(w, `{"error":"bad_request","error_description":%q}`, why)
		}
		if strings.Contains(q, "for: me") && !f.assignee {
			bad("Unknown field: Assignee")
			return
		}
		if strings.Contains(fl, "parent(") && !f.newer {
			bad("Unknown field: parent")
			return
		}
		var parent, mine string
		if f.newer {
			parent = parentIssue + `,"parent":{"issues":[]},"subtasks":{"issues":[` + openSub + `,` + doneSub + `]}}`
			mine = mineUnderOther + `,"parent":{"issues":[` + otherRef + `]},"subtasks":{"issues":[]}}`
		} else {
			link := `{"name":"Subtask","sourceToTarget":"parent for","targetToSource":"subtask of"}`
			relates := `{"direction":"BOTH","linkType":{"name":"Relates"},"issues":[` + otherRef + `]}`
			parent = parentIssue + `,"links":[` + relates + `,{"direction":"OUTWARD","linkType":` + link + `,"issues":[` + openSub + `,` + doneSub + `]},{"direction":"INWARD","linkType":` + link + `,"issues":[]}]}`
			mine = mineUnderOther + `,"links":[{"direction":"INWARD","linkType":` + link + `,"issues":[` + otherRef + `]}]}`
		}
		fmt.Fprint(w, "["+parent+","+mine+","+notMine+`}]`)
	}))
	t.Cleanup(s.Close)
	return s
}

func TestTheOwnersIssuesAreFoundByAnyUserFieldWithTheirSubtasks(t *testing.T) {
	for _, newer := range []bool{true, false} {
		f := &issuesFake{newer: newer}
		got, _, err := Client{Base: f.server(t).URL}.Issues(context.Background(), token, "example-user", []string{"APP"})
		if err != nil {
			t.Fatalf("newer %v: %v", newer, err)
		}
		if len(got) != 2 || got[0].ID != "APP-10" || got[1].ID != "APP-20" {
			t.Fatalf("newer %v: read %+v; want the owner's two issues, the newest first", newer, got)
		}
		p, sub := got[0], got[1]
		if p.State != "In Progress" || p.Assignee != "Example User" || p.Project != "APP" || p.Parent != nil || !p.Open() {
			t.Errorf("newer %v: the parent is %+v", newer, p)
		}
		if len(p.Subtasks) != 2 || p.Subtasks[0].ID != "APP-11" || p.Subtasks[0].Assignee != "A Colleague" || !p.Subtasks[0].Open() ||
			p.Subtasks[0].Parent == nil || p.Subtasks[0].Parent.ID != "APP-10" || p.Subtasks[1].Open() || p.Subtasks[1].Resolved.Year() != 2025 {
			t.Errorf("newer %v: its subtasks are %+v", newer, p.Subtasks)
		}
		if sub.Parent == nil || sub.Parent.ID != "OPS-3" || sub.Parent.Summary != "Move the servers" || sub.State != "Open" {
			t.Errorf("newer %v: the owner's subtask is %+v", newer, sub)
		}
		// "for: me" was tried, and the open issues of the project searched
		var assigned, open bool
		for _, q := range f.asked {
			assigned = assigned || strings.HasPrefix(q, "project: APP for: me")
			open = open || q == "project: APP #Unresolved sort by: updated desc"
		}
		if !assigned || !open {
			t.Errorf("newer %v: asked %q", newer, f.asked)
		}
	}
}

func TestASearchNotTakenIsNotAWrongAddress(t *testing.T) {
	f := &issuesFake{newer: true}
	// without the owner's login only "for: me" is left, and this YouTrack does not take it
	_, _, err := Client{Base: f.server(t).URL}.Issues(context.Background(), token, "", []string{"APP"})
	if !errors.Is(err, ErrQuery) {
		t.Errorf("err = %v; want the search not taken", err)
	}
	f = &issuesFake{newer: true, assignee: true}
	got, _, err := Client{Base: f.server(t).URL}.Issues(context.Background(), token, "", []string{"APP"})
	if err != nil || len(got) != 3 {
		t.Errorf("with an Assignee field: %d issues, %v; want what \"for: me\" found", len(got), err)
	}
}

func TestInvolvementCountsTheOwnerInAnyUserField(t *testing.T) {
	f := &issuesFake{newer: true}
	got, err := Client{Base: f.server(t).URL}.Involvement(context.Background(), token, "example-user", time.UnixMilli(1764806400000))
	if err != nil {
		t.Fatal(err)
	}
	// two of the owner's issues; the comments read only what changed since the day
	if got["APP"].Tasks != 2 || got["APP"].Commented != 2 {
		t.Errorf("involvement = %+v", got)
	}
}
