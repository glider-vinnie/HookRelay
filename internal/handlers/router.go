package handlers

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"hookrelay/internal/health"
)

// Router builds the application's HTTP routes.
func Router() http.Handler {
	router := chi.NewRouter()
	router.Get("/health", health.Live)
	router.Get("/ready", health.Ready)

	return router
}
