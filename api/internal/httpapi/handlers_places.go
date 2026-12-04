package httpapi

import (
	"net/http"

	"github.com/google/uuid"

	"goodwind/api/internal/domain"
	"goodwind/api/internal/scoring"
	"goodwind/api/internal/service"
)

// ---- locations ---------------------------------------------------------

type createLocationRequest struct {
	Label       string   `json:"label" validate:"required,min=1,max=60"`
	Latitude    *float64 `json:"latitude" validate:"required,gte=-90,lte=90"`
	Longitude   *float64 `json:"longitude" validate:"required,gte=-180,lte=180"`
	DisplayName string   `json:"display_name" validate:"max=200"`
}

func (h *Handler) listLocations(w http.ResponseWriter, r *http.Request) {
	ls, err := h.svc.ListLocations(r.Context(), userIDFrom(r))
	if err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": toLocations(ls)})
}

func (h *Handler) createLocation(w http.ResponseWriter, r *http.Request) {
	var req createLocationRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	loc, err := h.svc.CreateLocation(r.Context(), userIDFrom(r), service.CreateLocationInput{
		Label: req.Label, Latitude: *req.Latitude, Longitude: *req.Longitude, DisplayName: req.DisplayName,
	})
	if err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusCreated, toLocation(loc))
}

type reorderRequest struct {
	LocationIDs []uuid.UUID `json:"location_ids" validate:"required,min=1,max=50,unique"`
}

func (h *Handler) reorderLocations(w http.ResponseWriter, r *http.Request) {
	var req reorderRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	ls, err := h.svc.ReorderLocations(r.Context(), userIDFrom(r), req.LocationIDs)
	if err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": toLocations(ls)})
}

func (h *Handler) getLocation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	loc, err := h.svc.GetLocation(r.Context(), userIDFrom(r), id)
	if err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toLocation(loc))
}

type renameRequest struct {
	Label *string `json:"label" validate:"required,min=1,max=60"`
}

func (h *Handler) renameLocation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var req renameRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	loc, err := h.svc.RenameLocation(r.Context(), userIDFrom(r), id, *req.Label)
	if err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toLocation(loc))
}

func (h *Handler) deleteLocation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteLocation(r.Context(), userIDFrom(r), id); err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- forecast ----------------------------------------------------------

func (h *Handler) getForecast(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	act := domain.Activity(r.URL.Query().Get("activity"))
	if !service.ValidActivity(act) {
		writeError(w, r, http.StatusBadRequest, codeValidation, "The request is not valid.",
			fieldError{Field: "activity", Message: "must be one of: walk, run, cycle, dining"})
		return
	}
	view, err := h.svc.Forecast(r.Context(), userIDFrom(r), id, act)
	if err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toForecast(view))
}

type activityItemRequest struct {
	Activity  string `json:"activity" validate:"required,oneof=walk run cycle dining"`
	Enabled   bool   `json:"enabled"`
	Tolerance string `json:"tolerance" validate:"required,oneof=strict standard relaxed"`
}

type previewRequest struct {
	LocationID uuid.UUID             `json:"location_id" validate:"required"`
	Activities []activityItemRequest `json:"activities" validate:"required,min=1,max=4,dive"`
}

type previewResponse struct {
	LocationID     uuid.UUID          `json:"location_id"`
	ScoringVersion string             `json:"scoring_version"`
	Results        []previewResultDTO `json:"results"`
}

type previewResultDTO struct {
	Activity string            `json:"activity"`
	Before   previewOutcomeDTO `json:"before"`
	After    previewOutcomeDTO `json:"after"`
}

func (h *Handler) previewScores(w http.ResponseWriter, r *http.Request) {
	var req previewRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	rows, err := h.svc.Preview(r.Context(), userIDFrom(r), req.LocationID, toActivitySettingItems(req.Activities))
	if err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	out := previewResponse{LocationID: req.LocationID, ScoringVersion: scoring.Version, Results: []previewResultDTO{}}
	for _, row := range rows {
		out.Results = append(out.Results, previewResultDTO{
			Activity: string(row.Activity),
			Before:   toPreviewOutcome(row.Before),
			After:    toPreviewOutcome(row.After),
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// ---- preferences and activities ------------------------------------------

type quietHoursRequest struct {
	Enabled bool   `json:"enabled"`
	Start   string `json:"start" validate:"required,datetime=15:04"`
	End     string `json:"end" validate:"required,datetime=15:04"`
}

type preferencesRequest struct {
	Units      string            `json:"units" validate:"required,oneof=metric imperial"`
	QuietHours quietHoursRequest `json:"quiet_hours" validate:"required"`
	Timezone   string            `json:"timezone" validate:"required,max=64"`
}

func (h *Handler) getPreferences(w http.ResponseWriter, r *http.Request) {
	p, err := h.svc.GetPreferences(r.Context(), userIDFrom(r))
	if err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toPreferences(p))
}

func (h *Handler) putPreferences(w http.ResponseWriter, r *http.Request) {
	var req preferencesRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	p, err := h.svc.PutPreferences(r.Context(), userIDFrom(r), domain.Preferences{
		Units:      domain.Units(req.Units),
		QuietHours: domain.QuietHours{Enabled: req.QuietHours.Enabled, Start: req.QuietHours.Start, End: req.QuietHours.End},
		Timezone:   req.Timezone,
	})
	if err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toPreferences(p))
}

type activitySettingsRequest struct {
	Items []activityItemRequest `json:"items" validate:"required,len=4,dive"`
}

func (h *Handler) getActivities(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.GetActivities(r.Context(), userIDFrom(r))
	if err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toActivitySettings(items))
}

func (h *Handler) putActivities(w http.ResponseWriter, r *http.Request) {
	var req activitySettingsRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	items, err := h.svc.PutActivities(r.Context(), userIDFrom(r), toActivitySettingItems(req.Items))
	if err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toActivitySettings(items))
}

func toActivitySettingItems(in []activityItemRequest) []domain.ActivitySetting {
	out := make([]domain.ActivitySetting, 0, len(in))
	for _, it := range in {
		out = append(out, domain.ActivitySetting{
			Activity: domain.Activity(it.Activity), Enabled: it.Enabled, Tolerance: domain.Tolerance(it.Tolerance),
		})
	}
	return out
}

// ---- alerts ----------------------------------------------------------------

type createAlertRequest struct {
	LocationID uuid.UUID `json:"location_id" validate:"required"`
	Activity   string    `json:"activity" validate:"required,oneof=walk run cycle dining"`
	MinScore   *int      `json:"min_score" validate:"omitempty,oneof=50 60 70 80"`
	MinHours   *int      `json:"min_hours" validate:"omitempty,min=1,max=4"`
	Enabled    *bool     `json:"enabled"`
}

func (h *Handler) listAlerts(w http.ResponseWriter, r *http.Request) {
	as, err := h.svc.ListAlerts(r.Context(), userIDFrom(r))
	if err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	items := make([]alertDTO, 0, len(as))
	for _, a := range as {
		items = append(items, toAlert(a))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createAlert(w http.ResponseWriter, r *http.Request) {
	var req createAlertRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	in := service.CreateAlertInput{
		LocationID: req.LocationID,
		Activity:   domain.Activity(req.Activity),
		MinScore:   60,
		MinHours:   2,
		Enabled:    true,
	}
	if req.MinScore != nil {
		in.MinScore = *req.MinScore
	}
	if req.MinHours != nil {
		in.MinHours = *req.MinHours
	}
	if req.Enabled != nil {
		in.Enabled = *req.Enabled
	}
	a, err := h.svc.CreateAlert(r.Context(), userIDFrom(r), in)
	if err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusCreated, toAlert(a))
}

type updateAlertRequest struct {
	MinScore *int  `json:"min_score" validate:"omitempty,oneof=50 60 70 80"`
	MinHours *int  `json:"min_hours" validate:"omitempty,min=1,max=4"`
	Enabled  *bool `json:"enabled"`
}

func (h *Handler) updateAlert(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var req updateAlertRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.MinScore == nil && req.MinHours == nil && req.Enabled == nil {
		writeError(w, r, http.StatusBadRequest, codeValidation, "The request is not valid.",
			fieldError{Field: "body", Message: "must change at least one field"})
		return
	}
	a, err := h.svc.UpdateAlert(r.Context(), userIDFrom(r), id, service.UpdateAlertInput{
		MinScore: req.MinScore, MinHours: req.MinHours, Enabled: req.Enabled,
	})
	if err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toAlert(a))
}

func (h *Handler) deleteAlert(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteAlert(r.Context(), userIDFrom(r), id); err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- devices ---------------------------------------------------------------

type registerDeviceRequest struct {
	Platform  string `json:"platform" validate:"required,oneof=ios android"`
	PushToken string `json:"push_token" validate:"required,min=8,max=4096"`
}

func (h *Handler) registerDevice(w http.ResponseWriter, r *http.Request) {
	var req registerDeviceRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	d, inserted, err := h.svc.RegisterDevice(r.Context(), userIDFrom(r), domain.Platform(req.Platform), req.PushToken)
	if err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	status := http.StatusOK
	if inserted {
		status = http.StatusCreated
	}
	writeJSON(w, status, toDevice(d))
}

func (h *Handler) deleteDevice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if err := h.svc.UnregisterDevice(r.Context(), userIDFrom(r), id); err != nil {
		writeServiceError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
