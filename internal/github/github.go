// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package github asks GitHub who a token belongs to, reads the owner's
// pull requests (file pulls.go) and makes the few changes the owner asks for
// with a click (file write.go). It is the only place that sends the owner's
// GitHub sign-in anywhere, and it sends it to GitHub alone.
package github

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/host"
)

// API is the address of GitHub's API.
const API = "https://api.github.com"

const (
	timeout = 30 * time.Second
	maxBody = 1 << 20
)

// The words GitHub's answers are given in are the ones every code host
// uses (package host).
type (
	Account = host.Account
	Check   = host.Check
	Review  = host.Review
	Asked   = host.Asked
	Thread  = host.Thread
	Pull    = host.Pull
	Pulls   = host.Pulls
)

const (
	CheckOk      = host.CheckOk
	CheckFail    = host.CheckFail
	CheckRunning = host.CheckRunning
	CheckSkipped = host.CheckSkipped

	ReviewApproved  = host.ReviewApproved
	ReviewChanges   = host.ReviewChanges
	ReviewCommented = host.ReviewCommented

	// MaxText is how much of a description or a comment is kept.
	MaxText = host.MaxText
)

var (
	// ErrRejected means GitHub does not accept the token.
	ErrRejected = host.ErrRejected
	// ErrUnreachable means no answer came, so nothing is known about the token.
	ErrUnreachable = host.ErrUnreachable
	// ErrRefused means GitHub knows the token and does not let it read this.
	ErrRefused = host.ErrRefused
)

var _ host.Client = Client{}

// Client talks to one GitHub address.
type Client struct {
	Base string       // API when empty
	HTTP *http.Client // a client with a timeout when nil
}

// Whoami returns the account a token belongs to. No error it returns
// contains the token.
func (c Client) Whoami(ctx context.Context, token string) (Account, error) {
	res, err := c.send(ctx, http.MethodGet, "/user", token, "application/vnd.github+json", nil)
	if errors.Is(err, ErrRefused) { // for this question a refusal means the token itself is not accepted
		err = ErrRejected
	}
	if err != nil {
		return Account{}, err
	}
	defer res.Body.Close()
	var body struct {
		Login string `json:"login"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(&body); err != nil || !validLogin(body.Login) {
		return Account{}, ErrUnreachable
	}
	return Account{Login: body.Login, Expires: parseExpiry(res.Header.Get("GitHub-Authentication-Token-Expiration"))}, nil
}

// send asks GitHub one thing and returns its answer when GitHub said yes.
// The caller closes the body.
func (c Client) send(ctx context.Context, method, path, token, accept string, body io.Reader) (*http.Response, error) {
	res, err := c.do(ctx, method, path, token, accept, body)
	if err != nil {
		return nil, err
	}
	switch {
	case res.StatusCode == http.StatusOK:
		return res, nil
	case res.StatusCode == http.StatusUnauthorized:
		err = ErrRejected
	case ssoBlocked(res):
		err = SSORequired{Org: ssoOrg(res.Header.Get("X-GitHub-SSO"))}
	case res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusNotFound:
		err = ErrRefused // GitHub also answers "not found" for what a token may not see
	default:
		err = ErrUnreachable
	}
	res.Body.Close()
	return nil, err
}

// SSONote is what to do when an organisation with SAML single sign-on
// hides its repositories from a token that is not authorised for it.
const SSONote = "Your organisation uses single sign-on: on GitHub's token page, click Configure SSO, then Authorize next to this token, or its repositories stay hidden."

// PendingNote is what may be wrong when a fine-grained token sees none of
// an organisation's repositories: the organisation has not approved it yet.
const PendingNote = "If your repositories belong to an organisation, it may still need to approve this token: until then GitHub shows it as pending there and hides the repositories."

// ssoBlocked says whether GitHub refused because the token is not
// authorised for an organisation's single sign-on.
func ssoBlocked(res *http.Response) bool {
	return res.StatusCode == http.StatusForbidden && strings.HasPrefix(res.Header.Get("X-GitHub-SSO"), "required")
}

// SSORequired is GitHub's no because the token is not authorised for an
// organisation's single sign-on. It is a host.Refused with SSONote; Org is
// the organisation when GitHub named it, empty otherwise.
type SSORequired struct{ Org string }

func (e SSORequired) Error() string { return host.Refused{Reason: SSONote}.Error() }
func (e SSORequired) Unwrap() error { return host.Refused{Reason: SSONote} }

var ssoURLOrg = regexp.MustCompile(`url=https://github\.com/orgs/([^/?\s;]+)/sso`)

// ssoOrg reads the organisation from GitHub's
// "required; url=https://github.com/orgs/example-org/sso?…", or nothing.
func ssoOrg(header string) string {
	if m := ssoURLOrg.FindStringSubmatch(header); m != nil && validLogin(m[1]) {
		return m[1]
	}
	return ""
}

// fineGrained says whether a token is a fine-grained one, by the prefix
// GitHub gives them; nothing else of the token is looked at.
func fineGrained(token string) bool { return strings.HasPrefix(token, "github_pat_") }

// do sends one request and returns whatever GitHub answered. GitHub never
// redirects these requests, so a redirect is not followed: the token goes
// to the address asked and nowhere else.
func (c Client) do(ctx context.Context, method, path, token, accept string, body io.Reader) (*http.Response, error) {
	base := c.Base
	if base == "" {
		base = API
	}
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(base, "/")+path, body)
	if err != nil {
		return nil, ErrUnreachable
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", accept)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "slackoff")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, ErrUnreachable // the original error may quote the request
	}
	return res, nil
}

// ValidLogin says whether a text can be a GitHub login.
func ValidLogin(s string) bool { return validLogin(s) }

// validLogin accepts what a GitHub login can be: letters, digits and
// hyphens, at most 39 characters (a bot's name may end in "[bot]").
func validLogin(s string) bool {
	s = strings.TrimSuffix(s, "[bot]")
	if s == "" || len(s) > 39 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// parseExpiry reads the header GitHub sends for a token that ends. An
// unreadable value is treated as no value.
func parseExpiry(v string) *time.Time {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	for _, layout := range []string{"2006-01-02 15:04:05 MST", "2006-01-02 15:04:05 -0700", time.RFC3339} {
		if t, err := time.Parse(layout, v); err == nil {
			u := t.UTC()
			return &u
		}
	}
	return nil
}
