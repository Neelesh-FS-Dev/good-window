package push

import (
	"bytes"
	"context"
	"crypto/rsa"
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

	"github.com/golang-jwt/jwt/v5"
)

const (
	fcmScope     = "https://www.googleapis.com/auth/firebase.messaging"
	fcmBaseURL   = "https://fcm.googleapis.com"
	fcmGrantType = "urn:ietf:params:oauth:grant-type:jwt-bearer"
)

// FCM sends alerts through the FCM HTTP v1 API using a service account.
type FCM struct {
	baseURL   string
	projectID string
	email     string
	tokenURI  string
	key       *rsa.PrivateKey
	client    *http.Client
	now       func() time.Time

	mu          sync.Mutex
	accessToken string
	expiresAt   time.Time
}

type serviceAccount struct {
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
	TokenURI    string `json:"token_uri"`
}

// NewFCM reads a service-account JSON file. baseURL and tokenURI override the defaults (tests).
func NewFCM(projectID, credsPath, baseURL, tokenURI string) (*FCM, error) {
	raw, err := os.ReadFile(credsPath) //nolint:gosec // credsPath is operator-provided configuration
	if err != nil {
		return nil, fmt.Errorf("read FCM credentials: %w", err)
	}
	var sa serviceAccount
	if err := json.Unmarshal(raw, &sa); err != nil {
		return nil, fmt.Errorf("parse FCM credentials: %w", err)
	}
	block, _ := pem.Decode([]byte(sa.PrivateKey))
	if block == nil {
		return nil, errors.New("FCM private key is not PEM")
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse FCM private key: %w", err)
	}
	rk, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("FCM private key must be RSA")
	}
	if baseURL == "" {
		baseURL = fcmBaseURL
	}
	if tokenURI == "" {
		tokenURI = sa.TokenURI
	}
	return &FCM{
		baseURL: baseURL, projectID: projectID, email: sa.ClientEmail, tokenURI: tokenURI,
		key: rk, client: &http.Client{Timeout: 10 * time.Second}, now: time.Now,
	}, nil
}

// bearer returns a cached OAuth access token, exchanged from a signed JWT assertion.
func (f *FCM) bearer(ctx context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.accessToken != "" && f.now().Before(f.expiresAt.Add(-5*time.Minute)) {
		return f.accessToken, nil
	}
	now := f.now()
	assertion, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss":   f.email,
		"scope": fcmScope,
		"aud":   f.tokenURI,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	}).SignedString(f.key)
	if err != nil {
		return "", err
	}
	form := url.Values{"grant_type": {fcmGrantType}, "assertion": {assertion}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.tokenURI, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := f.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: oauth: %w", ErrTransient, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("%w: oauth status %d", ErrTransient, resp.StatusCode)
	}
	var tok struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&tok); err != nil {
		return "", err
	}
	f.accessToken = tok.AccessToken
	f.expiresAt = now.Add(time.Duration(tok.ExpiresIn) * time.Second)
	return f.accessToken, nil
}

// Send delivers one message. 404 UNREGISTERED maps to ErrInvalidToken.
func (f *FCM) Send(ctx context.Context, token string, msg Message) error {
	bearer, err := f.bearer(ctx)
	if err != nil {
		return err
	}
	body, err := json.Marshal(map[string]any{
		"message": map[string]any{
			"token":        token,
			"notification": map[string]string{"title": msg.Title, "body": msg.Body},
			"data":         msg.Data,
		},
	})
	if err != nil {
		return err
	}
	endpoint := fmt.Sprintf("%s/v1/projects/%s/messages:send", f.baseURL, url.PathEscape(f.projectID))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	req.Header.Set("Content-Type", "application/json")
	resp, err := f.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrTransient, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusOK {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	switch {
	case resp.StatusCode == http.StatusNotFound || strings.Contains(string(raw), "UNREGISTERED"):
		return ErrInvalidToken
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		return fmt.Errorf("%w: fcm status %d", ErrTransient, resp.StatusCode)
	}
	return fmt.Errorf("fcm status %d", resp.StatusCode)
}
