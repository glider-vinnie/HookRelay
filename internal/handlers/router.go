package handlers

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"hookrelay/internal/health"
)

// Router builds the application's HTTP routes.
func Router(checker health.ReadinessChecker, api *API) http.Handler {
	router := chi.NewRouter()
	healthHandler := health.New(checker)
	router.Get("/health", healthHandler.Live)
	router.Get("/ready", healthHandler.Ready)
	api.routes(router)

	return router
}
