package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"
	"github.com/go-chi/chi/v5"

	"goodwind/api/internal/auth"
	"goodwind/api/internal/cache"
	"goodwind/api/internal/httpapi"
	"goodwind/api/internal/model"
	"goodwind/api/internal/observability"
	"goodwind/api/internal/provider/mock"
	"goodwind/api/internal/ratelimit"
	"goodwind/api/internal/service"
	"goodwind/api/internal/store"
	"goodwind/api/internal/testutil"
	"goodwind/api/openapi"
)

var logger = slog.New(slog.NewTextHandler(io.Discard, nil))

// env is a running API with real PostgreSQL and Redis (in memory) and mocked providers.
// Every response is checked against api/openapi/openapi.yaml, so the contract tests fail
// when handlers and the spec disagree.
type env struct {
	t      *testing.T
	srv    *httptest.Server
	router routers.Router
	mux    *chi.Mux
	st     *store.Store
}

func newEnv(t *testing.T, limiter *ratelimit.Limiter) *env {
	t.Helper()
	st := testutil.Store(t)
	rdb, _ := testutil.Redis(t)

	ist, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatalf("load zone: %v", err)
	}
	fc := &mock.Forecast{Fn: func(_ context.Context, _, _ float64) (model.Forecast, error) {
		f := mock.Hours(time.Now().In(ist))
		f.Provider = "open-meteo"
		return f, nil
	}}
	aq := &mock.AirQuality{Fn: func(_ context.Context, _, _ float64) (model.AirQuality, error) {
		now := time.Now().In(ist)
		eaqi := 22.0
		aq := model.AirQuality{Provider: "mock", FetchedAt: time.Now()}
		for i := 0; i < 72; i++ {
			aq.Hours = append(aq.Hours, model.AirQualityHour{Time: now.Truncate(time.Hour).Add(time.Duration(i) * time.Hour), EAQI: &eaqi})
		}
		return aq, nil
	}}
	c := cache.New(rdb, fc, aq, cache.DefaultOptions(), nil, logger)
	tokens, err := auth.NewManager([]byte("integration-test-signing-key-32bytes!!"))
	if err != nil {
		t.Fatal(err)
	}
	svc := service.New(service.Deps{
		Store: st, Cache: c, Geo: &mock.Geocoder{}, Tokens: tokens, Log: logger,
	})

	doc, err := openapi3.NewLoader().LoadFromData(openapi.Spec)
	if err != nil {
		t.Fatalf("load spec: %v", err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		t.Fatalf("spec is invalid: %v", err)
	}
	router, err := legacy.NewRouter(doc)
	if err != nil {
		t.Fatalf("spec router: %v", err)
	}

	mux := httpapi.NewRouter(httpapi.Deps{
		Service:     svc,
		Tokens:      tokens,
		Limiter:     limiter,
		Metrics:     observability.NewMetrics(),
		Log:         logger,
		CORSOrigins: []string{"https://app.goodwindow.test"},
		Spec:        openapi.Spec,
		Readiness: map[string]func(context.Context) error{
			"postgres": func(ctx context.Context) error { return st.Pool().Ping(ctx) },
			"redis":    func(ctx context.Context) error { return rdb.Ping(ctx).Err() },
		},
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &env{t: t, srv: srv, router: router, mux: mux, st: st}
}

// localServer is the local development server in openapi.yaml.
const localServer = "http://localhost:8080"

func mustParse(raw string) *url.URL {
	u, err := url.Parse(raw)
	if err != nil {
		panic(err)
	}
	return u
}

// resp is a decoded response.
type resp struct {
	status int
	header http.Header
	body   []byte
}

func (r resp) json(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.body, v); err != nil {
		t.Fatalf("decode response (status %d): %v\n%s", r.status, err, r.body)
	}
}

// do sends a request and validates the response against the spec.
func (e *env) do(method, path string, body any, token string) resp {
	e.t.Helper()
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			e.t.Fatal(err)
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, e.srv.URL+path, rdr)
	if err != nil {
		e.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	httpResp, err := e.srv.Client().Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = httpResp.Body.Close() }()
	raw, _ := io.ReadAll(httpResp.Body)
	out := resp{status: httpResp.StatusCode, header: httpResp.Header, body: raw}
	e.validate(req, out)
	return out
}

// validate checks the response against the operation in the spec.
func (e *env) validate(req *http.Request, r resp) {
	e.t.Helper()
	// The spec's servers are absolute URLs; match against the local one, using the same path.
	probe := req.Clone(req.Context())
	probe.URL = mustParse(localServer + req.URL.Path)
	route, params, err := e.router.FindRoute(probe)
	req = probe
	if err != nil {
		// Routes outside the public contract (for example /healthz on the spec path) are not validated.
		if strings.HasPrefix(req.URL.Path, "/v1/") {
			e.t.Errorf("%s %s is not in the OpenAPI spec: %v", req.Method, req.URL.Path, err)
		}
		return
	}
	in := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{
			Request: req, PathParams: params, Route: route,
		},
		Status:  r.status,
		Header:  r.header,
		Options: &openapi3filter.Options{ExcludeRequestBody: true},
	}
	in.SetBodyBytes(r.body)
	if err := openapi3filter.ValidateResponse(context.Background(), in); err != nil {
		e.t.Errorf("%s %s -> %d violates the spec: %v\nbody: %s", req.Method, req.URL.Path, r.status, err, r.body)
	}
}

func mustStatus(t *testing.T, r resp, want int) {
	t.Helper()
	if r.status != want {
		t.Fatalf("status = %d, want %d; body: %s", r.status, want, r.body)
	}
}

// signIn creates an anonymous account and returns its tokens.
func signIn(t *testing.T, e *env) (access, refresh string, userID string) {
	t.Helper()
	r := e.do(http.MethodPost, "/v1/auth/anonymous", nil, "")
	mustStatus(t, r, http.StatusCreated)
	var tok struct {
		UserID       string `json:"user_id"`
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	r.json(t, &tok)
	return tok.AccessToken, tok.RefreshToken, tok.UserID
}

func TestSpecIsValidAndRoutesMatchHandlers(t *testing.T) {
	doc, err := openapi3.NewLoader().LoadFromData(openapi.Spec)
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		t.Fatalf("spec invalid: %v", err)
	}

	// Routes in the spec, as "METHOD /path".
	want := map[string]bool{}
	for path, item := range doc.Paths.Map() {
		for method := range item.Operations() {
			want[method+" "+path] = true
		}
	}

	// Routes registered on the router. Only /v1 and the ops endpoints belong in the spec.
	got := map[string]bool{}
	mux := httpapi.NewRouter(httpapi.Deps{
		Service: service.New(service.Deps{Store: nil, Cache: nil, Tokens: mustTokens(t), Log: logger}),
		Tokens:  mustTokens(t), Log: logger, Spec: openapi.Spec,
		Metrics: observability.NewMetrics(),
	})
	_ = chi.Walk(mux, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		route = strings.TrimSuffix(route, "/")
		if route == "" || route == "/openapi.yaml" {
			return nil
		}
		got[method+" "+route] = true
		return nil
	})

	for k := range want {
		if !got[k] {
			t.Errorf("spec has %s but no handler is registered", k)
		}
	}
	for k := range got {
		if !want[k] {
			t.Errorf("handler %s is not documented in the spec", k)
		}
	}
}

func mustTokens(t *testing.T) *auth.Manager {
	t.Helper()
	m, err := auth.NewManager([]byte("integration-test-signing-key-32bytes!!"))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestAccountLifecycle(t *testing.T) {
	e := newEnv(t, nil)
	access, refresh, userID := signIn(t, e)

	// Protected route needs a token.
	mustStatus(t, e.do(http.MethodGet, "/v1/me", nil, ""), http.StatusUnauthorized)
	mustStatus(t, e.do(http.MethodGet, "/v1/me", nil, "not-a-token"), http.StatusUnauthorized)

	var me struct {
		UserID string `json:"user_id"`
	}
	r := e.do(http.MethodGet, "/v1/me", nil, access)
	mustStatus(t, r, http.StatusOK)
	r.json(t, &me)
	if me.UserID != userID {
		t.Fatalf("me.user_id = %s, want %s", me.UserID, userID)
	}

	// Refresh rotates the token and the new one works.
	r = e.do(http.MethodPost, "/v1/auth/refresh", map[string]string{"refresh_token": refresh}, "")
	mustStatus(t, r, http.StatusOK)
	var rotated struct {
		RefreshToken string `json:"refresh_token"`
		TokenType    string `json:"token_type"`
	}
	r.json(t, &rotated)
	if rotated.RefreshToken == refresh || rotated.TokenType != "Bearer" {
		t.Fatalf("refresh did not rotate: %+v", rotated)
	}
	// Presenting a used token within the grace window is rejected.
	mustStatus(t, e.do(http.MethodPost, "/v1/auth/refresh", map[string]string{"refresh_token": refresh}, ""), http.StatusUnauthorized)

	// Logout revokes the family.
	mustStatus(t, e.do(http.MethodPost, "/v1/auth/logout", map[string]string{"refresh_token": rotated.RefreshToken}, ""), http.StatusNoContent)
	mustStatus(t, e.do(http.MethodPost, "/v1/auth/refresh", map[string]string{"refresh_token": rotated.RefreshToken}, ""), http.StatusUnauthorized)

	// Export, then delete. After deletion the token resolves to not found.
	mustStatus(t, e.do(http.MethodGet, "/v1/me/export", nil, access), http.StatusOK)
	mustStatus(t, e.do(http.MethodDelete, "/v1/me", nil, access), http.StatusNoContent)
	mustStatus(t, e.do(http.MethodGet, "/v1/me", nil, access), http.StatusNotFound)
}

func TestLocationsForecastPreviewAlertsAndDevices(t *testing.T) {
	e := newEnv(t, nil)
	access, _, _ := signIn(t, e)

	// Save two places. Geocoding is covered separately.
	home := createLocation(t, e, access, "Home", 18.5204, 73.8567)
	work := createLocation(t, e, access, "Work", 19.0760, 72.8777)
	if home.Timezone != "Asia/Kolkata" {
		t.Fatalf("timezone = %q, want Asia/Kolkata (from forecast)", home.Timezone)
	}

	// Order: reverse, then check the list.
	r := e.do(http.MethodPut, "/v1/locations/order", map[string]any{"location_ids": []string{work.ID, home.ID}}, access)
	mustStatus(t, r, http.StatusOK)
	var list struct {
		Items []struct {
			ID       string `json:"id"`
			Position int    `json:"position"`
		} `json:"items"`
	}
	r.json(t, &list)
	if len(list.Items) != 2 || list.Items[0].ID != work.ID || list.Items[0].Position != 0 {
		t.Fatalf("order not applied: %+v", list.Items)
	}

	// Order must name every place exactly once.
	mustStatus(t, e.do(http.MethodPut, "/v1/locations/order", map[string]any{"location_ids": []string{work.ID}}, access), http.StatusBadRequest)

	// Rename.
	r = e.do(http.MethodPatch, "/v1/locations/"+home.ID, map[string]string{"label": "Home base"}, access)
	mustStatus(t, r, http.StatusOK)

	// Forecast: 48 hours, scored, with attribution and a scoring version.
	r = e.do(http.MethodGet, "/v1/locations/"+home.ID+"/forecast?activity=walk", nil, access)
	mustStatus(t, r, http.StatusOK)
	var fc struct {
		ScoringVersion string `json:"scoring_version"`
		HorizonHours   int    `json:"horizon_hours"`
		Summary        string `json:"summary"`
		Hours          []struct {
			Score *int `json:"score"`
		} `json:"hours"`
		Source struct {
			ForecastProvider string   `json:"forecast_provider"`
			Attribution      []string `json:"attribution"`
		} `json:"source"`
	}
	r.json(t, &fc)
	if fc.ScoringVersion != "1.0.0" || fc.HorizonHours != 48 || len(fc.Hours) != 48 {
		t.Fatalf("forecast shape: version=%s horizon=%d hours=%d", fc.ScoringVersion, fc.HorizonHours, len(fc.Hours))
	}
	if fc.Source.ForecastProvider != "open-meteo" || len(fc.Source.Attribution) == 0 {
		t.Fatalf("missing attribution: %+v", fc.Source)
	}
	if fc.Summary == "" {
		t.Fatal("summary is empty")
	}

	mustStatus(t, e.do(http.MethodGet, "/v1/locations/"+home.ID+"/forecast?activity=swim", nil, access), http.StatusBadRequest)
	mustStatus(t, e.do(http.MethodGet, "/v1/locations/not-a-uuid/forecast?activity=walk", nil, access), http.StatusBadRequest)

	// Preferences and activities.
	r = e.do(http.MethodPut, "/v1/preferences", map[string]any{
		"units": "metric", "timezone": "Asia/Kolkata",
		"quiet_hours": map[string]any{"enabled": true, "start": "22:30", "end": "07:00"},
	}, access)
	mustStatus(t, r, http.StatusOK)
	mustStatus(t, e.do(http.MethodPut, "/v1/preferences", map[string]any{
		"units": "metric", "timezone": "Mars/Olympus",
		"quiet_hours": map[string]any{"enabled": false, "start": "22:30", "end": "07:00"},
	}, access), http.StatusBadRequest)

	acts := map[string]any{"items": []map[string]any{
		{"activity": "walk", "enabled": true, "tolerance": "standard"},
		{"activity": "run", "enabled": true, "tolerance": "standard"},
		{"activity": "cycle", "enabled": true, "tolerance": "relaxed"},
		{"activity": "dining", "enabled": false, "tolerance": "strict"},
	}}
	mustStatus(t, e.do(http.MethodPut, "/v1/activities", acts, access), http.StatusOK)
	mustStatus(t, e.do(http.MethodPut, "/v1/activities", map[string]any{"items": acts["items"].([]map[string]any)[:3]}, access), http.StatusBadRequest)

	// Preview: proposed relaxed wind for cycling. Nothing is saved.
	r = e.do(http.MethodPost, "/v1/scores/preview", map[string]any{
		"location_id": home.ID,
		"activities":  []map[string]any{{"activity": "cycle", "enabled": true, "tolerance": "strict"}},
	}, access)
	mustStatus(t, r, http.StatusOK)

	// Alerts: default min score and hours, duplicates conflict, and PATCH changes.
	r = e.do(http.MethodPost, "/v1/alerts", map[string]any{"location_id": home.ID, "activity": "walk"}, access)
	mustStatus(t, r, http.StatusCreated)
	var alert struct {
		ID       string `json:"id"`
		MinScore int    `json:"min_score"`
		MinHours int    `json:"min_hours"`
	}
	r.json(t, &alert)
	if alert.MinScore != 60 || alert.MinHours != 2 {
		t.Fatalf("alert defaults = %+v", alert)
	}
	mustStatus(t, e.do(http.MethodPost, "/v1/alerts", map[string]any{"location_id": home.ID, "activity": "walk"}, access), http.StatusConflict)
	mustStatus(t, e.do(http.MethodPatch, "/v1/alerts/"+alert.ID, map[string]any{"min_hours": 3}, access), http.StatusOK)
	mustStatus(t, e.do(http.MethodPatch, "/v1/alerts/"+alert.ID, map[string]any{}, access), http.StatusBadRequest)
	mustStatus(t, e.do(http.MethodPost, "/v1/alerts", map[string]any{"location_id": home.ID, "activity": "walk", "min_score": 55}, access), http.StatusBadRequest)

	// Devices: first registration is 201, the same token is 200.
	dev := map[string]any{"platform": "ios", "push_token": "apns-token-0123456789abcdef"}
	r = e.do(http.MethodPost, "/v1/devices", dev, access)
	mustStatus(t, r, http.StatusCreated)
	var device struct {
		ID string `json:"id"`
	}
	r.json(t, &device)
	mustStatus(t, e.do(http.MethodPost, "/v1/devices", dev, access), http.StatusOK)
	mustStatus(t, e.do(http.MethodDelete, "/v1/devices/"+device.ID, nil, access), http.StatusNoContent)

	// Deleting a place removes its alerts.
	mustStatus(t, e.do(http.MethodDelete, "/v1/locations/"+home.ID, nil, access), http.StatusNoContent)
	r = e.do(http.MethodGet, "/v1/alerts", nil, access)
	mustStatus(t, r, http.StatusOK)
	var alerts struct {
		Items []any `json:"items"`
	}
	r.json(t, &alerts)
	if len(alerts.Items) != 0 {
		t.Fatalf("alerts after place delete = %d, want 0", len(alerts.Items))
	}
	// Another user's place is invisible.
	other, _, _ := signIn(t, e)
	mustStatus(t, e.do(http.MethodGet, "/v1/locations/"+work.ID, nil, other), http.StatusNotFound)
}

type locationBody struct {
	ID       string `json:"id"`
	Timezone string `json:"timezone"`
}

func createLocation(t *testing.T, e *env, token, label string, lat, lon float64) locationBody {
	t.Helper()
	r := e.do(http.MethodPost, "/v1/locations", map[string]any{
		"label": label, "latitude": lat, "longitude": lon,
	}, token)
	mustStatus(t, r, http.StatusCreated)
	var loc locationBody
	r.json(t, &loc)
	return loc
}

func TestErrorsAreSafeAndValidated(t *testing.T) {
	e := newEnv(t, nil)
	access, _, _ := signIn(t, e)

	// Malformed JSON and unknown fields.
	raw := func(method, path, body string, token string) resp {
		req, _ := http.NewRequest(method, e.srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		httpResp, err := e.srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = httpResp.Body.Close() }()
		b, _ := io.ReadAll(httpResp.Body)
		out := resp{status: httpResp.StatusCode, header: httpResp.Header, body: b}
		e.validate(req, out)
		return out
	}
	mustStatus(t, raw(http.MethodPost, "/v1/locations", "{not json", access), http.StatusBadRequest)
	mustStatus(t, raw(http.MethodPost, "/v1/locations", `{"label":"x","latitude":1,"longitude":1,"extra":true}`, access), http.StatusBadRequest)

	// Field errors name the field.
	r := e.do(http.MethodPost, "/v1/locations", map[string]any{"label": "", "latitude": 95, "longitude": 10}, access)
	mustStatus(t, r, http.StatusBadRequest)
	var errBody struct {
		Error struct {
			Code      string `json:"code"`
			RequestID string `json:"request_id"`
			Details   []struct {
				Field string `json:"field"`
			} `json:"details"`
		} `json:"error"`
	}
	r.json(t, &errBody)
	fields := map[string]bool{}
	for _, d := range errBody.Error.Details {
		fields[d.Field] = true
	}
	if errBody.Error.Code != "validation_failed" || errBody.Error.RequestID == "" || !fields["latitude"] || !fields["label"] {
		t.Fatalf("validation error shape: %+v", errBody)
	}

	// Unauthenticated error has no internals.
	r = e.do(http.MethodGet, "/v1/locations", nil, "")
	mustStatus(t, r, http.StatusUnauthorized)
	if strings.Contains(string(r.body), "jwt") || strings.Contains(string(r.body), "sql") {
		t.Fatalf("error leaks internals: %s", r.body)
	}
	if r.header.Get("WWW-Authenticate") == "" {
		t.Fatal("401 missing WWW-Authenticate")
	}

	// Oversized body is rejected.
	big := `{"label":"` + strings.Repeat("a", 70<<10) + `"}`
	mustStatus(t, raw(http.MethodPost, "/v1/locations", big, access), http.StatusBadRequest)
}

func TestLocationLimitAndGeocode(t *testing.T) {
	e := newEnv(t, nil)
	access, _, _ := signIn(t, e)
	for i := 0; i < service.MaxLocationsPerUser; i++ {
		createLocation(t, e, access, fmt.Sprintf("Place %d", i), 10+float64(i)*0.01, 20)
	}
	r := e.do(http.MethodPost, "/v1/locations", map[string]any{"label": "Too many", "latitude": 30, "longitude": 30}, access)
	mustStatus(t, r, http.StatusUnprocessableEntity)
	if !strings.Contains(string(r.body), "saved places") {
		t.Fatalf("limit message = %s", r.body)
	}

	r = e.do(http.MethodGet, "/v1/geocode?q=pun", nil, access)
	mustStatus(t, r, http.StatusOK)
	mustStatus(t, e.do(http.MethodGet, "/v1/geocode?q=p", nil, access), http.StatusBadRequest)
}

func TestPublicEndpointsAndHeaders(t *testing.T) {
	e := newEnv(t, nil)

	r := e.do(http.MethodGet, "/v1/sources", nil, "")
	mustStatus(t, r, http.StatusOK)
	if !strings.Contains(string(r.body), "Weather data by Open-Meteo.com") {
		t.Fatal("attribution missing from /v1/sources")
	}

	r = e.do(http.MethodGet, "/readyz", nil, "")
	mustStatus(t, r, http.StatusOK)
	mustStatus(t, e.do(http.MethodGet, "/healthz", nil, ""), http.StatusOK)

	// Security headers on every response.
	for _, h := range []string{"Strict-Transport-Security", "X-Content-Type-Options", "Referrer-Policy", "Content-Security-Policy", "X-Request-ID"} {
		if r.header.Get(h) == "" {
			t.Errorf("missing header %s", h)
		}
	}

	// CORS: only configured origins are allowed.
	req, _ := http.NewRequest(http.MethodOptions, e.srv.URL+"/v1/sources", nil)
	req.Header.Set("Origin", "https://app.goodwindow.test")
	cr, _ := e.srv.Client().Do(req)
	_ = cr.Body.Close()
	if cr.Header.Get("Access-Control-Allow-Origin") != "https://app.goodwindow.test" || cr.StatusCode != http.StatusNoContent {
		t.Fatalf("allowed origin: status %d header %q", cr.StatusCode, cr.Header.Get("Access-Control-Allow-Origin"))
	}
	req, _ = http.NewRequest(http.MethodGet, e.srv.URL+"/v1/sources", nil)
	req.Header.Set("Origin", "https://evil.example")
	cr, _ = e.srv.Client().Do(req)
	_ = cr.Body.Close()
	if cr.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("disallowed origin received CORS header")
	}

	// Request ID is echoed when valid and replaced when not.
	req, _ = http.NewRequest(http.MethodGet, e.srv.URL+"/healthz", nil)
	req.Header.Set("X-Request-ID", "abc-12345678")
	rr, _ := e.srv.Client().Do(req)
	_ = rr.Body.Close()
	if rr.Header.Get("X-Request-ID") != "abc-12345678" {
		t.Fatalf("request id not echoed: %q", rr.Header.Get("X-Request-ID"))
	}
	req.Header.Set("X-Request-ID", "bad id with spaces")
	rr, _ = e.srv.Client().Do(req)
	_ = rr.Body.Close()
	if id := rr.Header.Get("X-Request-ID"); id == "" || strings.Contains(id, " ") {
		t.Fatalf("invalid request id not replaced: %q", id)
	}
}

func TestRateLimitReturns429WithRetryAfter(t *testing.T) {
	rdb, _ := testutil.Redis(t)
	limiter := ratelimit.New(rdb, logger)
	e := newEnv(t, limiter)
	// Anonymous account creation allows 5 per hour per IP.
	for i := 0; i < 5; i++ {
		mustStatus(t, e.do(http.MethodPost, "/v1/auth/anonymous", nil, ""), http.StatusCreated)
	}
	r := e.do(http.MethodPost, "/v1/auth/anonymous", nil, "")
	mustStatus(t, r, http.StatusTooManyRequests)
	if r.header.Get("Retry-After") == "" {
		t.Fatal("429 without Retry-After")
	}
}
