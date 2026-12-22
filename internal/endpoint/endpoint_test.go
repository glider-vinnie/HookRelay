package endpoint

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"testing"
)

type fakeRepo struct {
	created Endpoint
	updated UpdateInput
	tenant  uuid.UUID
	disable bool
}

func (f *fakeRepo) Create(_ context.Context, e Endpoint) (Endpoint, error) {
	f.created = e
	return e, nil
}
func (f *fakeRepo) List(_ context.Context, id uuid.UUID) ([]Endpoint, error) {
	f.tenant = id
	return nil, nil
}
func (f *fakeRepo) Get(_ context.Context, _, _ uuid.UUID) (Endpoint, error) {
	return Endpoint{}, ErrNotFound
}
func (f *fakeRepo) Update(_ context.Context, tenantID, _ uuid.UUID, input UpdateInput) (Endpoint, error) {
	f.tenant = tenantID
	f.updated = input
	return Endpoint{}, nil
}
func (f *fakeRepo) Disable(_ context.Context, tenantID, _ uuid.UUID) (bool, error) {
	f.tenant = tenantID
	return f.disable, nil
}
func TestCreateValidatesURL(t *testing.T) {
	repo := &fakeRepo{}
	service := NewService(repo)
	tenantID := uuid.New()
	value, err := service.Create(context.Background(), tenantID, "https://example.com/hooks", nil)
	if err != nil || !value.IsActive || repo.created.TenantID != tenantID {
		t.Fatal("valid endpoint was not created")
	}
	for _, raw := range []string{"", "ftp://example.com", "https://user:pass@example.com", "https://example.com/#fragment"} {
		if _, err := service.Create(context.Background(), tenantID, raw, nil); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("accepted %q", raw)
		}
	}
}
func TestUpdateRequiresFieldsAndScopesTenant(t *testing.T) {
	repo := &fakeRepo{}
	service := NewService(repo)
	tenantID := uuid.New()
	id := uuid.New()
	if _, err := service.Update(context.Background(), tenantID, id, UpdateInput{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatal("empty update accepted")
	}
	value := "https://example.com/new"
	if _, err := service.Update(context.Background(), tenantID, id, UpdateInput{URL: &value}); err != nil || repo.tenant != tenantID {
		t.Fatal("update was not tenant scoped")
	}
}
func TestDisableRepeatedIsNotFound(t *testing.T) {
	repo := &fakeRepo{}
	err := NewService(repo).Disable(context.Background(), uuid.New(), uuid.New())
	if !errors.Is(err, ErrNotFound) {
		t.Fatal("repeat disable must be not found")
	}
}
