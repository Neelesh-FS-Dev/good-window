package push

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	apnsProdURL    = "https://api.push.apple.com"
	apnsSandboxURL = "https://api.sandbox.push.apple.com"
	// APNs accepts a provider token for up to one hour; refresh well before that.
	apnsTokenLife = 40 * time.Minute
)

// APNs sends alerts over HTTP/2 with token-based (.p8) authentication.
type APNs struct {
	baseURL string
	topic   string
	keyID   string
	teamID  string
	key     *ecdsa.PrivateKey
	client  *http.Client
	now     func() time.Time

	mu       sync.Mutex
	jwtCache string
	jwtAt    time.Time
}

// NewAPNs loads the .p8 key. Set baseURL to override the endpoint (tests).
func NewAPNs(keyPath, keyID, teamID, bundleID string, production bool, baseURL string) (*APNs, error) {
	raw, err := os.ReadFile(keyPath) //nolint:gosec // keyPath is operator-provided configuration
	if err != nil {
		return nil, fmt.Errorf("read APNs key: %w", err)
	}
	key, err := parseP8(raw)
	if err != nil {
		return nil, err
	}
	if baseURL == "" {
		baseURL = apnsSandboxURL
		if production {
			baseURL = apnsProdURL
		}
	}
	return &APNs{
		baseURL: baseURL, topic: bundleID, keyID: keyID, teamID: teamID, key: key,
		client: &http.Client{Timeout: 10 * time.Second}, now: time.Now,
	}, nil
}

func parseP8(raw []byte) (*ecdsa.PrivateKey, error) {
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, errors.New("APNs key is not PEM")
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse APNs key: %w", err)
	}
	ec, ok := k.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("APNs key must be an EC key")
	}
	return ec, nil
}

// providerToken returns a cached ES256 JWT, refreshed every 40 minutes.
func (a *APNs) providerToken() (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.jwtCache != "" && a.now().Sub(a.jwtAt) < apnsTokenLife {
		return a.jwtCache, nil
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{
		"iss": a.teamID,
		"iat": a.now().Unix(),
	})
	tok.Header["kid"] = a.keyID
	signed, err := tok.SignedString(a.key)
	if err != nil {
		return "", err
	}
	a.jwtCache, a.jwtAt = signed, a.now()
	return signed, nil
}

type apnsPayload struct {
	APS  apsBody           `json:"aps"`
	Data map[string]string `json:"data,omitempty"`
}

type apsBody struct {
	Alert apsAlert `json:"alert"`
	Sound string   `json:"sound"`
}

type apsAlert struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

// Send delivers one alert. 410 and BadDeviceToken map to ErrInvalidToken.
func (a *APNs) Send(ctx context.Context, token string, msg Message) error {
	bearer, err := a.providerToken()
	if err != nil {
		return err
	}
	body, err := json.Marshal(apnsPayload{
		APS:  apsBody{Alert: apsAlert{Title: msg.Title, Body: msg.Body}, Sound: "default"},
		Data: msg.Data,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/3/device/"+token, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("authorization", "bearer "+bearer)
	req.Header.Set("apns-topic", a.topic)
	req.Header.Set("apns-push-type", "alert")
	req.Header.Set("apns-priority", "10")
	req.Header.Set("content-type", "application/json")

	resp, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrTransient, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusOK {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	var reason struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&reason)
	switch {
	case resp.StatusCode == http.StatusGone:
		return ErrInvalidToken
	case resp.StatusCode == http.StatusBadRequest && (reason.Reason == "BadDeviceToken" || reason.Reason == "DeviceTokenNotForTopic"):
		return ErrInvalidToken
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		return fmt.Errorf("%w: apns status %d", ErrTransient, resp.StatusCode)
	}
	return fmt.Errorf("apns status %d reason %q", resp.StatusCode, reason.Reason)
}
