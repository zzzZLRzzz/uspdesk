package restapi

import (
	"errors"
	"net/http"

	"uspdesk/internal/entity"
)

// writeUsecaseError maps business errors to HTTP responses.
func writeUsecaseError(w http.ResponseWriter, err error) {
	var validationErr *entity.ValidationError
	if errors.As(err, &validationErr) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": validationErr.Message})
		return
	}
	var requestErr *entity.RequestError
	if errors.As(err, &requestErr) {
		writeJSON(w, requestErr.Status, map[string]string{"error": requestErr.Message})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
}
