package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"openruntimes/handler/internal/platform/httpx"
)

const EdgeCacheControl = "public, s-maxage=300, stale-while-revalidate=600"

type successResponse struct {
	Success bool `json:"success"`
	Data    any  `json:"data"`
}

type failureResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error"`
}

type appError struct {
	status  int
	message string
}

func (e appError) Error() string {
	return e.message
}

func badRequest(message string) error {
	return appError{status: http.StatusBadRequest, message: message}
}

func (s *server) write(w http.ResponseWriter, cacheControl string, data any) {
	w.Header().Set("Cache-Control", cacheControl)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	s.encode(w, successResponse{Success: true, Data: data})
}

func (s *server) fail(w http.ResponseWriter, err error) {
	status, message := failure(err)
	if status >= http.StatusInternalServerError {
		s.logger.Error("request failed", "status", status, "err", httpx.Redact(err.Error()))
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	s.encode(w, failureResponse{Success: false, Error: message})
}

func (s *server) encode(w http.ResponseWriter, payload any) {
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		s.logger.Error("response encode failed", "err", err.Error())
	}
}

func failure(err error) (int, string) {
	var expected appError
	if errors.As(err, &expected) {
		return expected.status, expected.message
	}

	var upstream *httpx.Error
	if errors.As(err, &upstream) {
		if upstream.Status == http.StatusNotFound {
			return http.StatusNotFound, "Not Found"
		}
		return http.StatusBadGateway, "Upstream service unavailable"
	}

	return http.StatusInternalServerError, "Internal server error"
}
