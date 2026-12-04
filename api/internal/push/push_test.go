package push

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/golang-jwt/jwt/v5"
)

func writeP8(t *testing.T) string {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "AuthKey.p8")
	if err := os.WriteFile(p, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAPNsStatusMapping(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		body    string
		wantErr error
	}{
		{"ok", 200, "", nil},
		{"gone is invalid token", 410, `{"reason":"Unregistered"}`, ErrInvalidToken},
		{"bad device token is invalid", 400, `{"reason":"BadDeviceToken"}`, ErrInvalidToken},
		{"429 is transient", 429, `{"reason":"TooManyRequests"}`, ErrTransient},
		{"503 is transient", 503, ``, ErrTransient},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotAuth, gotTopic, gotPath string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotAuth, gotTopic, gotPath = r.Header.Get("authorization"), r.Header.Get("apns-topic"), r.URL.Path
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			a, err := NewAPNs(writeP8(t), "KEYID12345", "TEAMID1234", "app.goodwind", false, srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			err = a.Send(context.Background(), "abcdef0123456789", Message{Title: "t", Body: "b"})
			if tc.wantErr == nil && err != nil {
				t.Fatalf("err = %v, want nil", err)
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if gotPath != "/3/device/abcdef0123456789" || gotTopic != "app.goodwind" {
				t.Fatalf("path/topic = %q/%q", gotPath, gotTopic)
			}
			if len(gotAuth) < 20 || gotAuth[:7] != "bearer " {
				t.Fatalf("authorization header = %q", gotAuth)
			}
		})
	}
}

func TestAPNsProviderTokenIsES256WithKid(t *testing.T) {
	a, err := NewAPNs(writeP8(t), "KEYID12345", "TEAMID1234", "app.goodwind", true, "http://unused")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := a.providerToken()
	if err != nil {
		t.Fatal(err)
	}
	tok, _, err := jwt.NewParser().ParseUnverified(raw, jwt.MapClaims{})
	if err != nil {
		t.Fatal(err)
	}
	if tok.Method.Alg() != "ES256" || tok.Header["kid"] != "KEYID12345" {
		t.Fatalf("header alg=%v kid=%v", tok.Method.Alg(), tok.Header["kid"])
	}
	if iss, _ := tok.Claims.(jwt.MapClaims)["iss"].(string); iss != "TEAMID1234" {
		t.Fatalf("iss = %q", iss)
	}
}

func TestFCMExchangesTokenAndMapsErrors(t *testing.T) {
	rk, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(rk)
	pemKey := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))

	status := http.StatusOK
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("grant_type") != fcmGrantType {
			w.WriteHeader(400)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ya29.test", "expires_in": 3600})
	})
	mux.HandleFunc("/v1/projects/proj/messages:send", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ya29.test" { //nolint:gosec // test fixture, not a credential
			w.WriteHeader(401)
			return
		}
		w.WriteHeader(status)
		if status == 404 {
			_, _ = w.Write([]byte(`{"error":{"status":"NOT_FOUND","details":[{"errorCode":"UNREGISTERED"}]}}`))
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	dir := t.TempDir()
	credsPath := filepath.Join(dir, "sa.json")
	creds, _ := json.Marshal(map[string]string{
		"client_email": "svc@proj.iam.gserviceaccount.com",
		"private_key":  pemKey,
		"token_uri":    srv.URL + "/token",
	})
	if err := os.WriteFile(credsPath, creds, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := NewFCM("proj", credsPath, srv.URL, srv.URL+"/token")
	if err != nil {
		t.Fatal(err)
	}

	status = 200
	if err := f.Send(context.Background(), "fcm-token-123456", Message{Title: "a", Body: "b"}); err != nil {
		t.Fatalf("ok send: %v", err)
	}
	status = 404
	if err := f.Send(context.Background(), "fcm-token-123456", Message{}); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("UNREGISTERED err = %v, want ErrInvalidToken", err)
	}
	status = 503
	if err := f.Send(context.Background(), "fcm-token-123456", Message{}); !errors.Is(err, ErrTransient) {
		t.Fatalf("503 err = %v, want ErrTransient", err)
	}
}
