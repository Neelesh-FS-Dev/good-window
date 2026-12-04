package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync"

	"github.com/go-playground/validator/v10"
)

const maxBodyBytes = 64 << 10 // 64 KiB is far above any request in the API

var (
	validatorOnce sync.Once
	validateInst  *validator.Validate
)

func validatorInstance() *validator.Validate {
	validatorOnce.Do(func() {
		validateInst = validator.New(validator.WithRequiredStructEnabled())
		// Use JSON names in error details so clients can map errors to fields.
		validateInst.RegisterTagNameFunc(func(f reflect.StructField) string {
			name := strings.Split(f.Tag.Get("json"), ",")[0]
			if name == "-" {
				return ""
			}
			return name
		})
	})
	return validateInst
}

// decodeJSON reads one JSON object with unknown fields rejected and a size cap, then validates it.
// On failure it writes the 400 response and returns false.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	body := http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var msg string
		if errors.Is(err, io.EOF) {
			msg = "A JSON body is required."
		} else {
			msg = "The JSON body is not valid."
		}
		writeError(w, r, http.StatusBadRequest, codeValidation, msg)
		return false
	}
	if dec.More() {
		writeError(w, r, http.StatusBadRequest, codeValidation, "The JSON body must contain one object.")
		return false
	}
	return validateStruct(w, r, dst)
}

// validateStruct runs struct tags and writes the 400 response on failure.
func validateStruct(w http.ResponseWriter, r *http.Request, s any) bool {
	err := validatorInstance().Struct(s)
	if err == nil {
		return true
	}
	var verrs validator.ValidationErrors
	if !errors.As(err, &verrs) {
		writeError(w, r, http.StatusBadRequest, codeValidation, "The request is not valid.")
		return false
	}
	details := make([]fieldError, 0, len(verrs))
	for _, fe := range verrs {
		details = append(details, fieldError{Field: fe.Field(), Message: describe(fe)})
	}
	writeError(w, r, http.StatusBadRequest, codeValidation, "The request is not valid.", details...)
	return false
}

func describe(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "is required"
	case "oneof":
		return "must be one of: " + fe.Param()
	case "min", "gte":
		return "is too small"
	case "max", "lte":
		return "is too large"
	case "uuid", "uuid4":
		return "must be a UUID"
	case "unique":
		return "must not contain duplicates"
	case "datetime":
		return "must be a time as HH:MM"
	}
	return "is not valid"
}
