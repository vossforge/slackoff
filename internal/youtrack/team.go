// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package youtrack

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"
)

// TeamIssue is one issue of anyone in the projects worked on, for the team
// lead's view.
type TeamIssue struct {
	Issue
	Assignee string    // the login of whom it is assigned to, empty when nobody
	Resolved time.Time // when it was resolved; zero while it is open
}

const teamFields = "idReadable,summary,updated,resolved,project(shortName),customFields(name,value(name,login))"

// TeamIssues reads everyone's open issues in the projects named, and the
// ones resolved since the moment given. It only reads.
func (c Client) TeamIssues(ctx context.Context, token string, projects []string, resolvedSince time.Time) ([]TeamIssue, bool, error) {
	var in []string
	for _, p := range projects {
		if shortName(p) {
			in = append(in, p)
		}
	}
	if len(in) == 0 {
		return []TeamIssue{}, false, nil
	}
	where := "project: " + strings.Join(in, ", ")
	var out []TeamIssue
	cut := false
	for _, query := range []string{
		where + " #Unresolved sort by: updated desc",
		where + " resolved date: " + resolvedSince.UTC().Format("2006-01-02") + " .. Today sort by: resolved desc",
	} {
		all, more, err := list[rawIssue](ctx, c, "/api/issues", url.Values{"query": {query}, "fields": {teamFields}}, token)
		if err != nil {
			return nil, false, err
		}
		cut = cut || more
		for _, r := range all {
			out = append(out, teamIssue(r))
		}
	}
	return out, cut, nil
}

func teamIssue(r rawIssue) TeamIssue {
	t := TeamIssue{Issue: Issue{ID: r.IDReadable, Summary: r.Summary, Project: r.Project.ShortName, Updated: time.UnixMilli(r.Updated).UTC()}}
	if r.Resolved > 0 {
		t.Resolved = time.UnixMilli(r.Resolved).UTC()
	}
	for _, f := range r.CustomFields {
		var v struct {
			Name  string `json:"name"`
			Login string `json:"login"`
		}
		if json.Unmarshal(f.Value, &v) != nil {
			continue // a field with many values, or none
		}
		switch {
		case strings.EqualFold(f.Name, "State"):
			t.State = v.Name
		case strings.EqualFold(f.Name, "Assignee"):
			t.Assignee = v.Login
		}
	}
	return t
}
