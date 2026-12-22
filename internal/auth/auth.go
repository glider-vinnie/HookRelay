// Package auth provides API-key authentication middleware.
package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"hookrelay/internal/apikey"
	"hookrelay/internal/tenant"
)

type contextKey struct{}

// Authenticator resolves a tenant from a raw API key.
type Authenticator interface {
	Authenticate(context.Context, string) (tenant.Tenant, error)
}

// Middleware authenticates Bearer API keys.
type Middleware struct{ authenticator Authenticator }

// New constructs API-key authentication middleware.
func New(authenticator Authenticator) Middleware { return Middleware{authenticator: authenticator} }

// Require enforces valid API-key authentication.
func (m Middleware) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r.Header.Get("Authorization"))
		if !ok || !apikey.Valid(token) {
			unauthorized(w)
			return
		}
		verified, err := m.authenticator.Authenticate(r.Context(), token)
		if errors.Is(err, tenant.ErrInvalidCredentials) {
			unauthorized(w)
			return
		}
		if err != nil {
			http.Error(w, `{"error":"internal server error"}`, http.StatusInternalServerError)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), contextKey{}, verified)))
	})
}

// TenantFromContext returns the verified tenant identity, if present.
func TenantFromContext(ctx context.Context) (tenant.Tenant, bool) {
	value, ok := ctx.Value(contextKey{}).(tenant.Tenant)
	return value, ok
}

func bearerToken(header string) (string, bool) {
	parts := strings.Fields(header)
	if len(parts) != 2 || parts[0] != "Bearer" || parts[1] == "" {
		return "", false
	}
	return parts[1], true
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
}
