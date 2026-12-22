package tenant

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

type fakeRepository struct {
	registerErr      error
	registered       storedAPIKey
	registeredTenant Tenant
}

func (f *fakeRepository) Register(_ context.Context, t Tenant, k storedAPIKey) error {
	f.registeredTenant = t
	f.registered = k
	return f.registerErr
}
func (f *fakeRepository) CreateKey(_ context.Context, _ storedAPIKey) error { return nil }
func (f *fakeRepository) Authenticate(_ context.Context, _ string) (Tenant, error) {
	return Tenant{}, ErrNotFound
}
func (f *fakeRepository) ListKeys(_ context.Context, _ uuid.UUID) ([]APIKey, error) { return nil, nil }
func (f *fakeRepository) RevokeKey(_ context.Context, _, _ uuid.UUID) (bool, error) {
	return false, nil
}

func TestRegisterCreatesHashedInitialKey(t *testing.T) {
	repository := &fakeRepository{}
	service := NewService(repository)
	tenant, key, err := service.Register(context.Background(), " Example Company ")
	if err != nil || tenant.Name != "Example Company" || key.Key == "" {
		t.Fatalf("Register() = %v, %v, %v", tenant, key, err)
	}
	if repository.registered.Hash == key.Key || repository.registered.Hash == "" {
		t.Fatal("repository must receive only key hash")
	}
}
func TestRegisterRejectsInvalidNameAndPersistsNothing(t *testing.T) {
	repository := &fakeRepository{}
	_, _, err := NewService(repository).Register(context.Background(), " ")
	if !errors.Is(err, ErrInvalidName) || repository.registered.Hash != "" {
		t.Fatal("invalid registration must not persist")
	}
}
func TestRegisterReturnsNoResultWhenRepositoryFails(t *testing.T) {
	repository := &fakeRepository{registerErr: errors.New("failure")}
	got, key, err := NewService(repository).Register(context.Background(), "Example")
	if err == nil || got.ID != uuid.Nil || key.Key != "" {
		t.Fatal("failed atomic registration must not return created resources")
	}
}
