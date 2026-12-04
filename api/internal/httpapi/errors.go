package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"goodwind/api/internal/observability"
	"goodwind/api/internal/service"
)

// Error codes are the enum in api/openapi/openapi.yaml (Error.code).
const (
	codeValidation  = "validation_failed"
	codeUnauth      = "unauthorized"
	codeNotFound    = "not_found"
	codeConflict    = "conflict"
	codeUnprocess   = "unprocessable"
	codeRateLimited = "rate_limited"
	codeProvider    = "provider_unavailable"
	codeInternal    = "internal"
)

type errorBody struct {
	Error errorPayload `json:"error"`
}

type errorPayload struct {
	Code      string       `json:"code"`
	Message   string       `json:"message"`
	RequestID string       `json:"request_id"`
	Details   []fieldError `json:"details,omitempty"`
}

type fieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// writeError sends the standard error envelope. It never includes internal error text.
func writeError(w http.ResponseWriter, r *http.Request, status int, code, msg string, details ...fieldError) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errorBody{Error: errorPayload{
		Code: code, Message: msg, RequestID: requestID(r), Details: details,
	}})
}

// writeServiceError maps a service error to a status and a safe message.
func writeServiceError(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) {
	var ve *service.ValidationError
	switch {
	case errors.As(err, &ve):
		details := make([]fieldError, 0, len(ve.Fields))
		for _, f := range ve.Fields {
			details = append(details, fieldError{Field: f.Field, Message: f.Message})
		}
		writeError(w, r, http.StatusBadRequest, codeValidation, "The request is not valid.", details...)
	case errors.Is(err, service.ErrNotFound):
		writeError(w, r, http.StatusNotFound, codeNotFound, "Not found.")
	case errors.Is(err, service.ErrConflict):
		writeError(w, r, http.StatusConflict, codeConflict, "This already exists.")
	case errors.Is(err, service.ErrUnauthorized):
		w.Header().Set("WWW-Authenticate", `Bearer realm="goodwind"`)
		writeError(w, r, http.StatusUnauthorized, codeUnauth, "Sign in again.")
	case errors.Is(err, service.ErrUnprocessable):
		writeError(w, r, http.StatusUnprocessableEntity, codeUnprocess, unprocessableMessage(err))
	case errors.Is(err, service.ErrProviderUnavailable):
		writeError(w, r, http.StatusBadGateway, codeProvider, "Weather data is unavailable right now. Try again soon.")
	default:
		log.Error("request failed", "request_id", requestID(r), "route", r.URL.Path, "err", err)
		observability.CaptureError(err, map[string]string{"request_id": requestID(r)})
		writeError(w, r, http.StatusInternalServerError, codeInternal, "Something went wrong. Please try again.")
	}
}

// unprocessableMessage shows the wrapped reason (limits, no coverage) but no internals.
func unprocessableMessage(err error) string {
	msg := err.Error()
	// Errors look like "unprocessable: at most 20 saved places"; keep the human part.
	const prefix = "unprocessable: "
	if len(msg) > len(prefix) && msg[:len(prefix)] == prefix {
		return capitalize(msg[len(prefix):])
	}
	return "This request cannot be completed."
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
