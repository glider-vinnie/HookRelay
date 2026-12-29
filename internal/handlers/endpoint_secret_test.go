package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"hookrelay/internal/apikey"
	"hookrelay/internal/endpoint"
	"hookrelay/internal/tenant"
)

type rotationFake struct {
	fakeEndpointService
	owner, seenTenant, seenEndpoint uuid.UUID
}

func (f *rotationFake) RotateSecret(_ context.Context, tenantID, id uuid.UUID) (string, error) {
	f.seenTenant = tenantID
	f.seenEndpoint = id
	if tenantID != f.owner {
		return "", endpoint.ErrNotFound
	}
	return "test-value", nil
}

func TestRotateEndpointSecret(t *testing.T) {
	owner, id := uuid.New(), uuid.New()
	fake := &rotationFake{owner: owner}
	authenticator := &fakeTenantService{authenticated: tenant.Tenant{ID: owner}}
	router := Router(nil, NewAPI(authenticator, fake, nil))
	key, err := apikey.Generate()
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/endpoints/"+id.String()+"/rotate-secret", nil)
	request.Header.Set("Authorization", "Bearer "+key)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK || fake.seenTenant != owner || fake.seenEndpoint != id || response.Header().Get("Cache-Control") != "no-store" || !strings.Contains(response.Body.String(), `"signing_secret":"test-value"`) {
		t.Fatalf("unexpected response: %d %s", response.Code, response.Body.String())
	}
	authenticator.authenticated.ID = uuid.New()
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound || strings.Contains(response.Body.String(), "test-value") {
		t.Fatal("foreign tenant accessed signing secret")
	}
	request = httptest.NewRequest(http.MethodPost, "/api/v1/endpoints/"+id.String()+"/rotate-secret", nil)
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatal("unauthenticated rotation accepted")
	}
}
