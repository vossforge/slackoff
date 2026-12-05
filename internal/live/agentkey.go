// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/vossforge/slackoff/internal/agents"
)

// Gemini signs in with Google only in a terminal: its sign-in asks for a
// code on the terminal itself and refuses to start without one. So on the
// page it takes a key from Google AI Studio instead. The key is sealed and
// kept like the code hosts' tokens, and given to Gemini only in the
// environment of the program the app starts; it is never printed, logged
// or shown.

// GeminiKeyPage is where a key for Gemini is made.
const GeminiKeyPage = "https://aistudio.google.com/apikey"

// geminiKeyName is the name the key is kept under.
const geminiKeyName = "agent.gemini"

// errKeyRefused is a key the maker of the agent does not accept.
var errKeyRefused = errors.New("refused")

// CheckGeminiKey asks Google whether a key works, by listing one model.
func CheckGeminiKey(ctx context.Context, key string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://generativelanguage.googleapis.com/v1beta/models?pageSize=1", nil)
	if err != nil {
		return err
	}
	req.Header.Set("x-goog-api-key", key)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return errors.New("not reached")
	}
	res.Body.Close()
	switch {
	case res.StatusCode == http.StatusOK:
		return nil
	case res.StatusCode == http.StatusBadRequest, res.StatusCode == http.StatusUnauthorized, res.StatusCode == http.StatusForbidden:
		return errKeyRefused
	}
	return errors.New("not reached")
}

// saveAgentKey checks a key with its maker and keeps it, sealed.
func (l *Live) saveAgentKey(id, key string) error {
	if id != "gemini" {
		return refuse("only Gemini takes a key here; the others sign in")
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return refuse("the key is empty")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	switch err := l.o.CheckGeminiKey(ctx, key); {
	case errors.Is(err, errKeyRefused):
		return refuse("Google did not accept this key; nothing was saved")
	case err != nil:
		return refuse("Google could not be reached to check the key; nothing was saved")
	}
	sealed, err := l.o.Vault.Seal(geminiKeyName, []byte(key))
	if err != nil {
		return refuse("the key could not be sealed; nothing was saved")
	}
	if err := l.o.Store.SetSecret(geminiKeyName, sealed, l.o.Now().UTC()); err != nil {
		return refuse("the key could not be saved")
	}
	l.forgetSigned(id)
	return nil
}

// removeAgentKey forgets the key kept for an agent.
func (l *Live) removeAgentKey(id string) error {
	if id != "gemini" {
		return refuse("only Gemini takes a key here")
	}
	if err := l.o.Store.DeleteSecret(geminiKeyName); err != nil {
		return refuse("the key could not be deleted")
	}
	l.forgetSigned(id)
	return nil
}

// agentKey opens the key kept for an agent, or gives "".
func (l *Live) agentKey(id string) string {
	if id != "gemini" {
		return ""
	}
	sealed, ok, err := l.o.Store.Secret(geminiKeyName)
	if err != nil || !ok {
		return ""
	}
	plain, err := l.o.Vault.Open(geminiKeyName, sealed)
	if err != nil {
		return ""
	}
	return string(plain)
}

// keySaved says whether a key is kept for an agent, without opening it.
func (l *Live) keySaved(id string) bool {
	if id != "gemini" {
		return false
	}
	_, ok, err := l.o.Store.Secret(geminiKeyName)
	return err == nil && ok
}

// agentEnv is what the app adds to an agent's environment: the key it
// keeps for it, if any.
func (l *Live) agentEnv(id string) []string {
	if key := l.agentKey(id); key != "" {
		return []string{"GEMINI_API_KEY=" + key}
	}
	return nil
}

// signedIn asks an agent how it is signed in; a key the app keeps for it
// counts as signed in.
func (l *Live) signedIn(ctx context.Context, id, program string) string {
	if l.keySaved(id) {
		return agents.SignedYes
	}
	return l.o.SignedIn(ctx, id, program)
}

// forgetSigned drops how an agent was last seen signed in, and looks again.
func (l *Live) forgetSigned(id string) {
	l.mu.Lock()
	delete(l.signs, id)
	l.mu.Unlock()
	l.lookSigned(true)
	l.lookPlugs(true)
}
