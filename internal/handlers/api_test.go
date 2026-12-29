package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"hookrelay/internal/apikey"
	"hookrelay/internal/endpoint"
	"hookrelay/internal/tenant"
)

type fakeTenantService struct {
	authenticated                       tenant.Tenant
	listTenant, revokeTenant, revokeKey uuid.UUID
}

func (f *fakeTenantService) Register(context.Context, string) (tenant.Tenant, tenant.CreatedAPIKey, error) {
	return tenant.Tenant{}, tenant.CreatedAPIKey{}, nil
}
func (f *fakeTenantService) CreateKey(context.Context, uuid.UUID, string) (tenant.CreatedAPIKey, error) {
	return tenant.CreatedAPIKey{}, nil
}
func (f *fakeTenantService) Authenticate(context.Context, string) (tenant.Tenant, error) {
	return f.authenticated, nil
}
func (f *fakeTenantService) ListKeys(_ context.Context, id uuid.UUID) ([]tenant.APIKey, error) {
	f.listTenant = id
	return nil, nil
}
func (f *fakeTenantService) RevokeKey(_ context.Context, tenantID, keyID uuid.UUID) error {
	f.revokeTenant = tenantID
	f.revokeKey = keyID
	return tenant.ErrNotFound
}

func TestProtectedRoutesUseVerifiedTenant(t *testing.T) {
	tenantA := tenant.Tenant{ID: uuid.New(), Name: "A"}
	service := &fakeTenantService{authenticated: tenantA}
	router := Router(nil, NewAPI(service, &fakeEndpointService{}, nil))
	key, _ := apikey.Generate()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/api-keys", nil)
	request.Header.Set("Authorization", "Bearer "+key)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK || service.listTenant != tenantA.ID {
		t.Fatal("list was not scoped to verified tenant")
	}
	otherKey := uuid.New()
	request = httptest.NewRequest(http.MethodDelete, "/api/v1/api-keys/"+otherKey.String(), nil)
	request.Header.Set("Authorization", "Bearer "+key)
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound || service.revokeTenant != tenantA.ID || service.revokeKey != otherKey {
		t.Fatal("revoke was not scoped to verified tenant")
	}
}

type fakeEndpointService struct{}

func (*fakeEndpointService) Create(context.Context, uuid.UUID, string, *string) (endpoint.CreatedEndpoint, error) {
	return endpoint.CreatedEndpoint{}, nil
}
func (*fakeEndpointService) RotateSecret(context.Context, uuid.UUID, uuid.UUID) (string, error) {
	return "", endpoint.ErrNotFound
}
func (*fakeEndpointService) List(context.Context, uuid.UUID) ([]endpoint.Endpoint, error) {
	return nil, nil
}
func (*fakeEndpointService) Get(context.Context, uuid.UUID, uuid.UUID) (endpoint.Endpoint, error) {
	return endpoint.Endpoint{}, endpoint.ErrNotFound
}
func (*fakeEndpointService) Update(context.Context, uuid.UUID, uuid.UUID, endpoint.UpdateInput) (endpoint.Endpoint, error) {
	return endpoint.Endpoint{}, endpoint.ErrNotFound
}
func (*fakeEndpointService) Disable(context.Context, uuid.UUID, uuid.UUID) error {
	return endpoint.ErrNotFound
}
