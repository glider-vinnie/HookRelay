package health

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

const readinessTimeout = 3 * time.Second

// DependencyStatus represents the availability of external infrastructure.
type DependencyStatus string

const (
	// DependencyAvailable identifies a reachable dependency.
	DependencyAvailable DependencyStatus = "ok"
	// DependencyUnavailable identifies a dependency that could not be reached.
	DependencyUnavailable DependencyStatus = "unavailable"
)

// Dependencies describes the availability of required infrastructure.
type Dependencies struct {
	Postgres DependencyStatus `json:"postgres"`
	Redis    DependencyStatus `json:"redis"`
}

// Ready reports whether every required dependency is available.
func (d Dependencies) Ready() bool {
	return d.Postgres == DependencyAvailable && d.Redis == DependencyAvailable
}

// ReadinessChecker checks external dependency availability.
type ReadinessChecker interface {
	Check(context.Context) Dependencies
}

type response struct {
	Status string `json:"status"`
}

type readinessResponse struct {
	Status       string       `json:"status"`
	Dependencies Dependencies `json:"dependencies"`
}

// Handler serves health and readiness responses.
type Handler struct {
	checker ReadinessChecker
}

// New constructs a health handler that uses checker for readiness checks.
func New(checker ReadinessChecker) Handler {
	return Handler{checker: checker}
}

// Live reports whether the process is running.
func (Handler) Live(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, response{Status: "ok"})
}

// Ready reports whether the application can receive traffic.
func (h Handler) Ready(w http.ResponseWriter, r *http.Request) {
	dependencies := Dependencies{
		Postgres: DependencyUnavailable,
		Redis:    DependencyUnavailable,
	}
	if h.checker != nil {
		ctx, cancel := context.WithTimeout(r.Context(), readinessTimeout)
		defer cancel()
		dependencies = h.checker.Check(ctx)
	}

	if dependencies.Ready() {
		writeJSON(w, http.StatusOK, readinessResponse{Status: "ready", Dependencies: dependencies})
		return
	}

	writeJSON(w, http.StatusServiceUnavailable, readinessResponse{Status: "not_ready", Dependencies: dependencies})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		http.Error(w, "write response", http.StatusInternalServerError)
	}
}
