package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"goodwind/api/internal/service"
)

// ---- ops ---------------------------------------------------------------

func (h *Handler) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) readyz(w http.ResponseWriter, r *http.Request) {
	checks := map[string]string{}
	ok := true
	for name, check := range h.ready {
		if err := check(r.Context()); err != nil {
			checks[name] = "error"
			ok = false
			h.log.Warn("readiness check failed", "check", name, "err", err)
		} else {
			checks[name] = "ok"
		}
	}
	status, code := "ok", http.StatusOK
	if !ok {
		status, code = "unavailable", http.StatusServiceUnavailable
	}
	writeJSON(w, code, map[string]any{"status": status, "checks": checks})
}

func (h *Handler) openapi(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/yaml")
	_, _ = w.Write(h.spec)
}

// ---- auth --------------------------------------------------------------

type refreshRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required,min=32,max=256"`
}

func (h *Handler) createAnonymous(w http.ResponseWriter, r *http.Request) {
	tokens, err := h.svc.CreateAnonymous(r.Context())
	if err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusCreated, toAuthTokens(tokens))
}

func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	tokens, err := h.svc.Refresh(r.Context(), req.RefreshToken)
	if err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toAuthTokens(tokens))
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.svc.Logout(r.Context(), req.RefreshToken); err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- account -----------------------------------------------------------

func (h *Handler) getMe(w http.ResponseWriter, r *http.Request) {
	acc, err := h.svc.Me(r.Context(), userIDFrom(r))
	if err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, accountDTO{UserID: acc.UserID, CreatedAt: acc.CreatedAt})
}

func (h *Handler) deleteMe(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.DeleteAccount(r.Context(), userIDFrom(r)); err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) exportMe(w http.ResponseWriter, r *http.Request) {
	ex, err := h.svc.ExportAccount(r.Context(), userIDFrom(r))
	if err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	out := exportDTO{
		ExportedAt:  ex.ExportedAt,
		Account:     accountDTO{UserID: ex.Account.UserID, CreatedAt: ex.Account.CreatedAt},
		Preferences: toPreferences(ex.Preferences),
		Activities:  toActivitySettings(ex.Activities),
		Locations:   toLocations(ex.Locations),
		Alerts:      make([]alertDTO, 0, len(ex.Alerts)),
		Devices:     make([]deviceDTO, 0, len(ex.Devices)),
	}
	for _, a := range ex.Alerts {
		out.Alerts = append(out.Alerts, toAlert(a))
	}
	for _, d := range ex.Devices {
		out.Devices = append(out.Devices, toDevice(d))
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) listSources(w http.ResponseWriter, _ *http.Request) {
	items := make([]sourceDTO, 0, len(service.Sources))
	for _, s := range service.Sources {
		items = append(items, sourceDTO{
			ID: s.ID, Role: s.Role, Name: s.Name, Attribution: s.Attribution,
			LicenseURL: s.LicenseURL, URL: s.URL,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// ---- geocode -----------------------------------------------------------

type geocodeQuery struct {
	Q     string `validate:"required,min=2,max=120"`
	Limit int    `validate:"omitempty,min=1,max=10"`
}

func (h *Handler) geocode(w http.ResponseWriter, r *http.Request) {
	q := geocodeQuery{Q: r.URL.Query().Get("q"), Limit: 5}
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			writeError(w, r, http.StatusBadRequest, codeValidation, "The request is not valid.",
				fieldError{Field: "limit", Message: "must be an integer"})
			return
		}
		q.Limit = n
	}
	if !validateStruct(w, r, &q) {
		return
	}
	res, err := h.svc.Geocode(r.Context(), q.Q, q.Limit)
	if err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	items := make([]geocodeDTO, 0, len(res))
	for _, g := range res {
		items = append(items, toGeocode(g))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// ---- shared helpers ----------------------------------------------------

// pathUUID reads a UUID path parameter. It writes a 400 and returns false when the value is malformed.
func pathUUID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		writeError(w, r, http.StatusBadRequest, codeValidation, "The request is not valid.",
			fieldError{Field: name, Message: "must be a UUID"})
		return uuid.Nil, false
	}
	return id, true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
