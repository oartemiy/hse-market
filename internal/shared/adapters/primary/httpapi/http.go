package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"hse-market/internal/shared/domain"
)

const UserHeader = "X-User-ID"

func UserID(w http.ResponseWriter, r *http.Request) (domain.ID, bool) {
	id, err := domain.ParseID(r.Header.Get(UserHeader))
	if err != nil {
		Problem(w, http.StatusBadRequest, "X-User-ID must be a non-nil UUID")
		return domain.ID{}, false
	}
	return id, true
}

func Decode(w http.ResponseWriter, r *http.Request, dest any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	err := decoder.Decode(dest)
	if err == nil {
		var extra any
		err = decoder.Decode(&extra)
		if err == io.EOF {
			return true
		}
	}

	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		Problem(w, http.StatusRequestEntityTooLarge, "JSON body exceeds 8 KiB")
		return false
	}
	Problem(w, http.StatusBadRequest, "invalid JSON request body")
	return false
}

func JSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		slog.Warn("write HTTP response", "error", err)
	}
}

func Problem(w http.ResponseWriter, status int, message string) {
	JSON(w, status, map[string]string{"error": message})
}

func InternalError(w http.ResponseWriter, r *http.Request, err error) {
	slog.Error("HTTP request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	Problem(w, http.StatusInternalServerError, "internal server error")
}

func Health(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
