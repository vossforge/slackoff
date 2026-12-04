// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package gitlab asks one GitLab who a token belongs to, reads the owner's
// merge requests (file pulls.go) and makes the few changes the owner asks
// for with a click (file write.go). It answers in the words every code host
// uses (package host), so the rest of the app treats a merge request like a
// pull request. It is the only place that sends the owner's GitLab sign-in
// anywhere, and it sends it to the GitLab the owner named and nowhere else.
package gitlab

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/host"
)

// Address is where GitLab's own service lives; a company's GitLab has its
// own address.
const Address = "https://gitlab.com"

const (
	timeout = 30 * time.Second
	maxBody = 4 << 20
	// perPage is how many items one page of a list holds, and maxPages how
	// many pages of one list are read.
	perPage  = 100
	maxPages = 10
)

var _ host.Client = Client{}

// Client talks to one GitLab.
type Client struct {
	Base string       // Address when empty
	HTTP *http.Client // a client with a timeout when nil
}

// CleanAddress turns what the owner typed into the address of a GitLab, or
// says in plain words why it cannot be one. The sign-in travels only over
// https; plain http is accepted for this machine alone.
func CleanAddress(typed string) (string, error) {
	typed = strings.TrimSpace(typed)
	if typed == "" {
		return Address, nil
	}
	if !strings.Contains(typed, "://") {
		typed = "https://" + typed
	}
	u, err := url.Parse(typed)
	switch {
	case err != nil || u.Host == "" || len(typed) > 200:
		return "", errors.New("this is not the address of a GitLab")
	case u.User != nil || u.RawQuery != "" || u.Fragment != "":
		return "", errors.New("give the plain address of the GitLab, without a name, a password or a question mark")
	case u.Scheme == "http" && !local(u.Hostname()):
		return "", errors.New("the address must begin with https://, so the token travels encrypted")
	case u.Scheme != "https" && u.Scheme != "http":
		return "", errors.New("the address must begin with https://")
	}
	return u.Scheme + "://" + strings.ToLower(u.Host) + strings.TrimRight(u.EscapedPath(), "/"), nil
}

func local(name string) bool {
	if name == "localhost" {
		return true
	}
	ip := net.ParseIP(name)
	return ip != nil && ip.IsLoopback()
}

// Host returns the host name in a GitLab's address, lower case.
func Host(address string) string {
	if address == "" {
		address = Address
	}
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// --- one request ---

// do sends one request to the REST API and returns whatever GitLab
// answered. A redirect is not followed: the token goes to the address asked
// and nowhere else.
func (c Client) do(ctx context.Context, method, path, token string, in any) (*http.Response, error) {
	return c.send(ctx, method, "/api/v4"+path, token, in)
}

func (c Client) send(ctx context.Context, method, path, token string, in any) (*http.Response, error) {
	base := c.Base
	if base == "" {
		base = Address
	}
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	var body io.Reader
	if in != nil {
		text, err := json.Marshal(in)
		if err != nil {
			return nil, host.ErrUnreachable
		}
		body = bytes.NewReader(text)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(base, "/")+path, body)
	if err != nil {
		return nil, host.ErrUnreachable
	}
	if strings.HasPrefix(path, "/api/graphql") { // the two APIs take the same token under different names
		req.Header.Set("Authorization", "Bearer "+token)
	} else {
		req.Header.Set("PRIVATE-TOKEN", token)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "slackoff")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, host.ErrUnreachable // the original error may quote the request
	}
	return res, nil
}

// get reads one thing. GitLab's no comes back as host.ErrRejected (the
// token is not accepted) or host.ErrRefused (it may not read this).
func (c Client) get(ctx context.Context, path, token string, out any) (http.Header, error) {
	res, err := c.do(ctx, http.MethodGet, path, token, nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return nil, host.ErrRejected
	case http.StatusForbidden, http.StatusNotFound:
		return nil, host.ErrRefused // GitLab also answers "not found" for what a token may not see
	default:
		return nil, host.ErrUnreachable
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(out); err != nil {
		return nil, host.ErrUnreachable
	}
	return res.Header, nil
}

// list reads every page of a list, up to maxPages.
func list[T any](ctx context.Context, c Client, path, token string) ([]T, error) {
	var all []T
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	for page := 1; page <= maxPages; page++ {
		var some []T
		head, err := c.get(ctx, path+sep+"per_page="+strconv.Itoa(perPage)+"&page="+strconv.Itoa(page), token, &some)
		if err != nil {
			return nil, err
		}
		all = append(all, some...)
		if head.Get("X-Next-Page") == "" || len(some) == 0 {
			break
		}
	}
	return all, nil
}

// --- who a token belongs to ---

type user struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Bot      bool   `json:"bot"`
}

// automation says whether an account is a machine: GitLab marks some, and
// names the tokens of projects and groups in a way of its own.
func (u user) automation() bool {
	if u.Bot {
		return true
	}
	for _, kind := range []string{"project_", "group_"} {
		if rest, ok := strings.CutPrefix(u.Username, kind); ok {
			if id, tail, ok := strings.Cut(rest, "_bot"); ok && id != "" && strings.Trim(id, "0123456789") == "" && (tail == "" || tail[0] == '_') {
				return true
			}
		}
	}
	return false
}

// Whoami returns the account a token belongs to and, when GitLab says it,
// the day the token ends. No error it returns contains the token.
func (c Client) Whoami(ctx context.Context, token string) (host.Account, error) {
	var me user
	_, err := c.get(ctx, "/user", token, &me)
	if errors.Is(err, host.ErrRefused) { // for this question a refusal means the token itself is not accepted
		err = host.ErrRejected
	}
	if err != nil {
		return host.Account{}, err
	}
	if !ValidLogin(me.Username) {
		return host.Account{}, host.ErrUnreachable
	}
	account := host.Account{Login: me.Username}
	var self struct {
		Expires string `json:"expires_at"`
	}
	if _, err := c.get(ctx, "/personal_access_tokens/self", token, &self); err == nil { // other kinds of token do not answer this
		if day, err := time.Parse("2006-01-02", self.Expires); err == nil {
			account.Expires = &day
		}
	}
	return account, nil
}

// ValidLogin accepts what a GitLab user name can be.
func ValidLogin(s string) bool {
	if s == "" || len(s) > 255 || strings.HasPrefix(s, "-") || strings.HasSuffix(s, ".") {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.') {
			return false
		}
	}
	return true
}

// ValidProject accepts the full path of a project: a group, any subgroups
// and the project, each made of letters, digits, dots, hyphens and
// underscores.
func ValidProject(path string) bool {
	parts := strings.Split(path, "/")
	if len(parts) < 2 || len(path) > 500 {
		return false
	}
	for _, p := range parts {
		if !ValidLogin(p) || p == "." || p == ".." {
			return false
		}
	}
	return true
}

// mrPath is where one merge request lives in the API.
func mrPath(repo string, number int) (string, bool) {
	if !ValidProject(repo) || number <= 0 {
		return "", false
	}
	return "/projects/" + url.PathEscape(repo) + "/merge_requests/" + strconv.Itoa(number), true
}
