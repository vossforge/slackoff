// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package push

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// FCMBase is Google's address for Firebase Cloud Messaging.
const FCMBase = "https://fcm.googleapis.com"

const fcmScope = "https://www.googleapis.com/auth/firebase.messaging"

// FCM sends to Android phones with the service account of the developer's
// own Firebase project (the HTTP v1 API).
type FCM struct {
	project, email, tokenURI string
	key                      *rsa.PrivateKey

	// Base is Google's address; tests put their own.
	Base   string
	Client *http.Client
	now    func() time.Time

	mu     sync.Mutex
	access string
	until  time.Time
}

// LoadFCM reads the service account file the developer downloaded from
// their Firebase project.
func LoadFCM(credentialsFile string) (*FCM, error) {
	data, err := os.ReadFile(credentialsFile)
	if err != nil {
		return nil, errors.New("the Firebase service account file could not be read")
	}
	var account struct {
		Type       string `json:"type"`
		ProjectID  string `json:"project_id"`
		Email      string `json:"client_email"`
		PrivateKey string `json:"private_key"`
		TokenURI   string `json:"token_uri"`
	}
	if err := json.Unmarshal(data, &account); err != nil || account.Type != "service_account" || account.ProjectID == "" || account.Email == "" {
		return nil, errors.New("the Firebase file is not a service account key (Project settings, Service accounts, Generate new private key)")
	}
	block, _ := pem.Decode([]byte(account.PrivateKey))
	if block == nil {
		return nil, errors.New("the Firebase service account file holds no key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	key, ok := parsed.(*rsa.PrivateKey)
	if err != nil || !ok {
		return nil, errors.New("the Firebase service account file holds no key")
	}
	f := NewFCM(key, account.ProjectID, account.Email)
	if account.TokenURI != "" {
		f.tokenURI = account.TokenURI
	}
	return f, nil
}

// NewFCM sends with a key already read.
func NewFCM(key *rsa.PrivateKey, project, email string) *FCM {
	return &FCM{project: project, email: email, tokenURI: "https://oauth2.googleapis.com/token", key: key, Base: FCMBase,
		Client: &http.Client{Timeout: SendTimeout}, now: time.Now}
}

// TokenURI changes where the access token is asked for; for tests.
func (f *FCM) TokenURI(u string) { f.tokenURI = u }

// Send delivers one note to one Android phone. It is a data message: the
// app shows it itself, in its own channel, and opens the item when tapped.
func (f *FCM) Send(ctx context.Context, d Device, n Note) error {
	access, err := f.accessToken(ctx)
	if err != nil {
		return err
	}
	body, _ := json.Marshal(map[string]any{"message": map[string]any{
		"token":   d.Token,
		"data":    map[string]string{"title": n.Title, "body": n.Body, "open": n.Open, "id": n.ID},
		"android": map[string]any{"priority": "HIGH", "collapse_key": "attention"},
	}})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.Base+"/v1/projects/"+url.PathEscape(f.project)+"/messages:send", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+access)
	req.Header.Set("Content-Type", "application/json")
	res, err := f.Client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusOK {
		return nil
	}
	answer, _ := io.ReadAll(io.LimitReader(res.Body, 8192))
	switch {
	case res.StatusCode == http.StatusNotFound, bytes.Contains(answer, []byte("UNREGISTERED")):
		return ErrGone
	case res.StatusCode == http.StatusUnauthorized:
		f.mu.Lock()
		f.access = ""
		f.mu.Unlock()
	}
	return fmt.Errorf("Firebase did not take the notification: %d", res.StatusCode)
}

// accessToken trades a signed assertion for an access token, kept until
// shortly before it ends.
func (f *FCM) accessToken(ctx context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now()
	if f.access != "" && now.Before(f.until) {
		return f.access, nil
	}
	head, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT"})
	claims, _ := json.Marshal(map[string]any{"iss": f.email, "scope": fcmScope, "aud": f.tokenURI, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix()})
	unsigned := b64(head) + "." + b64(claims)
	sum := sha256.Sum256([]byte(unsigned))
	sig, err := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {unsigned + "." + b64(sig)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.tokenURI, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := f.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var answer struct {
		Access  string `json:"access_token"`
		Expires int    `json:"expires_in"`
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 8192)).Decode(&answer) != nil || answer.Access == "" {
		return "", fmt.Errorf("Google did not give an access token for the service account: %d", res.StatusCode)
	}
	if answer.Expires <= 0 {
		answer.Expires = 3600
	}
	f.access, f.until = answer.Access, now.Add(time.Duration(answer.Expires)*time.Second-5*time.Minute)
	return f.access, nil
}
