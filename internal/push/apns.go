// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package push

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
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

// Apple's servers for notifications.
const (
	APNsLive    = "https://api.push.apple.com"
	APNsSandbox = "https://api.sandbox.push.apple.com"
)

// apnsTokenLife is how long one signed token is used; Apple takes one for
// an hour and wants it renewed no more often than every twenty minutes.
const apnsTokenLife = 40 * time.Minute

// APNs sends to iPhones with the developer's own key (token authentication).
type APNs struct {
	keyID, team, topic string
	key                *ecdsa.PrivateKey

	// Live and Sandbox are Apple's addresses; tests put their own.
	Live, Sandbox string
	Client        *http.Client
	now           func() time.Time

	mu     sync.Mutex
	signed string
	at     time.Time
}

// LoadAPNs reads the developer's .p8 key. keyID is the key's ID, team the
// developer's team ID, topic the app's bundle ID; all three are Apple's
// names for them and come from the developer's own account.
func LoadAPNs(keyFile, keyID, team, topic string) (*APNs, error) {
	if keyID == "" || team == "" || topic == "" {
		return nil, errors.New("an APNs key needs its key ID, the team ID and the app's bundle ID as well")
	}
	data, err := os.ReadFile(keyFile)
	if err != nil {
		return nil, errors.New("the APNs key file could not be read")
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("the APNs key file is not a .p8 key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, errors.New("the APNs key file is not a .p8 key")
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("the APNs key file is not a .p8 key")
	}
	return NewAPNs(key, keyID, team, topic), nil
}

// NewAPNs sends with a key already read.
func NewAPNs(key *ecdsa.PrivateKey, keyID, team, topic string) *APNs {
	return &APNs{keyID: keyID, team: team, topic: topic, key: key, Live: APNsLive, Sandbox: APNsSandbox,
		Client: &http.Client{Timeout: SendTimeout}, now: time.Now}
}

// Send delivers one note to one iPhone.
func (a *APNs) Send(ctx context.Context, d Device, n Note) error {
	token, err := a.token()
	if err != nil {
		return err
	}
	body, _ := json.Marshal(map[string]any{
		"aps":  map[string]any{"alert": map[string]string{"title": n.Title, "body": n.Body}, "sound": "default", "thread-id": "attention"},
		"open": n.Open,
		"id":   n.ID,
	})
	base := a.Live
	if d.Sandbox {
		base = a.Sandbox
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/3/device/"+url.PathEscape(d.Token), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("authorization", "bearer "+token)
	req.Header.Set("apns-topic", a.topic)
	req.Header.Set("apns-push-type", "alert")
	req.Header.Set("apns-priority", "10")
	if len(n.ID) <= 64 {
		req.Header.Set("apns-collapse-id", n.ID) // the same thing told twice shows once
	}
	res, err := a.Client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusOK {
		return nil
	}
	var answer struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&answer)
	switch {
	case res.StatusCode == http.StatusGone, answer.Reason == "BadDeviceToken", answer.Reason == "Unregistered", answer.Reason == "DeviceTokenNotForTopic":
		return ErrGone
	case answer.Reason == "ExpiredProviderToken":
		a.mu.Lock()
		a.signed = ""
		a.mu.Unlock()
	}
	return fmt.Errorf("Apple did not take the notification: %d %s", res.StatusCode, answer.Reason)
}

// token is the signed JSON Web Token Apple asks for, made again when old.
func (a *APNs) token() (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	if a.signed != "" && now.Sub(a.at) < apnsTokenLife {
		return a.signed, nil
	}
	head, _ := json.Marshal(map[string]string{"alg": "ES256", "kid": a.keyID})
	claims, _ := json.Marshal(map[string]any{"iss": a.team, "iat": now.Unix()})
	unsigned := b64(head) + "." + b64(claims)
	sum := sha256.Sum256([]byte(unsigned))
	r, s, err := ecdsa.Sign(rand.Reader, a.key, sum[:])
	if err != nil {
		return "", err
	}
	size := (a.key.Curve.Params().BitSize + 7) / 8
	sig := make([]byte, 2*size)
	r.FillBytes(sig[:size])
	s.FillBytes(sig[size:])
	a.signed, a.at = unsigned+"."+b64(sig), now
	return a.signed, nil
}

func b64(b []byte) string { return strings.TrimRight(base64.URLEncoding.EncodeToString(b), "=") }
