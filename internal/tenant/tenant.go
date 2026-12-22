// Package tenant provides tenant and API-key business operations.
package tenant

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"hookrelay/internal/apikey"
)

const (
	maxTenantNameLength = 255
	maxKeyNameLength    = 100
	defaultKeyName      = "Default API key"
)

var (
	ErrInvalidName        = errors.New("invalid name")
	ErrNotFound           = errors.New("not found")
	ErrInvalidCredentials = errors.New("invalid credentials")
)

// Tenant is an authenticated HookRelay tenant.
type Tenant struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// APIKey contains safe key metadata. Its hash is never included in API responses.
type APIKey struct {
	ID         uuid.UUID  `json:"id"`
	TenantID   uuid.UUID  `json:"-"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	CreatedAt  time.Time  `json:"created_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

// CreatedAPIKey includes the raw key only for the creation response.
type CreatedAPIKey struct {
	APIKey
	Key string `json:"key"`
}

type storedAPIKey struct {
	APIKey
	Hash string
}

// Repository persists tenant and API-key state.
type Repository interface {
	Register(context.Context, Tenant, storedAPIKey) error
	CreateKey(context.Context, storedAPIKey) error
	Authenticate(context.Context, string) (Tenant, error)
	ListKeys(context.Context, uuid.UUID) ([]APIKey, error)
	RevokeKey(context.Context, uuid.UUID, uuid.UUID) (bool, error)
}

// Service coordinates validation, key generation, and persistence.
type Service struct{ repository Repository }

// NewService constructs a tenant service.
func NewService(repository Repository) *Service { return &Service{repository: repository} }

// Register creates a tenant and its initial API key atomically.
func (s *Service) Register(ctx context.Context, name string) (Tenant, CreatedAPIKey, error) {
	name, err := validateName(name, maxTenantNameLength)
	if err != nil {
		return Tenant{}, CreatedAPIKey{}, err
	}
	tenantID, err := uuid.NewRandom()
	if err != nil {
		return Tenant{}, CreatedAPIKey{}, errors.New("generate tenant ID")
	}
	created, stored, err := newKey(tenantID, defaultKeyName)
	if err != nil {
		return Tenant{}, CreatedAPIKey{}, err
	}
	tenant := Tenant{ID: tenantID, Name: name}
	if err := s.repository.Register(ctx, tenant, stored); err != nil {
		return Tenant{}, CreatedAPIKey{}, err
	}
	return tenant, created, nil
}

// CreateKey creates an additional API key for tenantID.
func (s *Service) CreateKey(ctx context.Context, tenantID uuid.UUID, name string) (CreatedAPIKey, error) {
	created, stored, err := newKey(tenantID, name)
	if err != nil {
		return CreatedAPIKey{}, err
	}
	if err := s.repository.CreateKey(ctx, stored); err != nil {
		return CreatedAPIKey{}, err
	}
	return created, nil
}

// Authenticate resolves an active tenant from a raw API key.
func (s *Service) Authenticate(ctx context.Context, key string) (Tenant, error) {
	if !apikey.Valid(key) {
		return Tenant{}, ErrInvalidCredentials
	}
	tenant, err := s.repository.Authenticate(ctx, apikey.Hash(key))
	if errors.Is(err, ErrNotFound) {
		return Tenant{}, ErrInvalidCredentials
	}
	return tenant, err
}

func (s *Service) ListKeys(ctx context.Context, tenantID uuid.UUID) ([]APIKey, error) {
	return s.repository.ListKeys(ctx, tenantID)
}

func (s *Service) RevokeKey(ctx context.Context, tenantID, keyID uuid.UUID) error {
	revoked, err := s.repository.RevokeKey(ctx, tenantID, keyID)
	if err != nil {
		return err
	}
	if !revoked {
		return ErrNotFound
	}
	return nil
}

func newKey(tenantID uuid.UUID, name string) (CreatedAPIKey, storedAPIKey, error) {
	name, err := validateName(name, maxKeyNameLength)
	if err != nil {
		return CreatedAPIKey{}, storedAPIKey{}, err
	}
	id, err := uuid.NewRandom()
	if err != nil {
		return CreatedAPIKey{}, storedAPIKey{}, errors.New("generate API key ID")
	}
	raw, err := apikey.Generate()
	if err != nil {
		return CreatedAPIKey{}, storedAPIKey{}, err
	}
	metadata := APIKey{ID: id, TenantID: tenantID, Name: name, Prefix: apikey.IdentificationPrefix(raw)}
	return CreatedAPIKey{APIKey: metadata, Key: raw}, storedAPIKey{APIKey: metadata, Hash: apikey.Hash(raw)}, nil
}

func validateName(value string, maximum int) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > maximum {
		return "", ErrInvalidName
	}
	return value, nil
}
