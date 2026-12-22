package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"hookrelay/internal/auth"
	"hookrelay/internal/tenant"
)

// TenantService defines the tenant operations exposed by the HTTP API.
type TenantService interface {
	Register(context.Context, string) (tenant.Tenant, tenant.CreatedAPIKey, error)
	CreateKey(context.Context, uuid.UUID, string) (tenant.CreatedAPIKey, error)
	Authenticate(context.Context, string) (tenant.Tenant, error)
	ListKeys(context.Context, uuid.UUID) ([]tenant.APIKey, error)
	RevokeKey(context.Context, uuid.UUID, uuid.UUID) error
}

// API serves tenant and API-key endpoints.
type API struct {
	service TenantService
	auth    auth.Middleware
}

// NewAPI constructs the tenant API handlers.
func NewAPI(service TenantService) *API { return &API{service: service, auth: auth.New(service)} }

func (a *API) routes(router chi.Router) {
	router.Post("/api/v1/tenants", a.registerTenant)
	router.Group(func(protected chi.Router) {
		protected.Use(a.auth.Require)
		protected.Get("/api/v1/me", a.me)
		protected.Post("/api/v1/api-keys", a.createKey)
		protected.Get("/api/v1/api-keys", a.listKeys)
		protected.Delete("/api/v1/api-keys/{id}", a.revokeKey)
	})
}

func (a *API) registerTenant(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	createdTenant, createdKey, err := a.service.Register(r.Context(), request.Name)
	if errors.Is(err, tenant.ErrInvalidName) {
		badRequest(w)
		return
	}
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		Tenant tenant.Tenant        `json:"tenant"`
		APIKey tenant.CreatedAPIKey `json:"api_key"`
	}{createdTenant, createdKey})
}

func (a *API) me(w http.ResponseWriter, r *http.Request) {
	verified, ok := auth.TenantFromContext(r.Context())
	if !ok {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, verified)
}

func (a *API) createKey(w http.ResponseWriter, r *http.Request) {
	verified, ok := auth.TenantFromContext(r.Context())
	if !ok {
		internalError(w)
		return
	}
	var request struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	key, err := a.service.CreateKey(r.Context(), verified.ID, request.Name)
	if errors.Is(err, tenant.ErrInvalidName) {
		badRequest(w)
		return
	}
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusCreated, key)
}

func (a *API) listKeys(w http.ResponseWriter, r *http.Request) {
	verified, ok := auth.TenantFromContext(r.Context())
	if !ok {
		internalError(w)
		return
	}
	keys, err := a.service.ListKeys(r.Context(), verified.ID)
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		APIKeys []tenant.APIKey `json:"api_keys"`
	}{keys})
}

func (a *API) revokeKey(w http.ResponseWriter, r *http.Request) {
	verified, ok := auth.TenantFromContext(r.Context())
	if !ok {
		internalError(w)
		return
	}
	keyID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		badRequest(w)
		return
	}
	if err := a.service.RevokeKey(r.Context(), verified.ID, keyID); errors.Is(err, tenant.ErrNotFound) {
		http.NotFound(w, r)
		return
	} else if err != nil {
		internalError(w)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		badRequest(w)
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		badRequest(w)
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		http.Error(w, `{"error":"internal server error"}`, http.StatusInternalServerError)
	}
}
func badRequest(w http.ResponseWriter) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
}
func internalError(w http.ResponseWriter) {
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal server error"})
}
