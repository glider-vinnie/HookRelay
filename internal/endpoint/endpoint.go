// Package endpoint provides tenant-scoped webhook endpoint operations.
package endpoint

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"hookrelay/internal/secretbox"
	"hookrelay/internal/signing"
)

const (
	maxURLLength         = 2048
	maxDescriptionLength = 1000
)

var (
	ErrInvalidInput = errors.New("invalid endpoint input")
	ErrNotFound     = errors.New("endpoint not found")
)

type Endpoint struct {
	ID              uuid.UUID `json:"id"`
	TenantID        uuid.UUID `json:"-"`
	URL             string    `json:"url"`
	Description     *string   `json:"description"`
	IsActive        bool      `json:"is_active"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
	encryptedSecret []byte
}

// CreatedEndpoint exposes the signing secret only in its creation response.
type CreatedEndpoint struct {
	Endpoint
	SigningSecret string `json:"signing_secret"`
}
type UpdateInput struct {
	URL            *string
	Description    *string
	DescriptionSet bool
}
type Repository interface {
	Create(context.Context, Endpoint) (Endpoint, error)
	List(context.Context, uuid.UUID) ([]Endpoint, error)
	Get(context.Context, uuid.UUID, uuid.UUID) (Endpoint, error)
	Update(context.Context, uuid.UUID, uuid.UUID, UpdateInput) (Endpoint, error)
	Disable(context.Context, uuid.UUID, uuid.UUID) (bool, error)
	RotateSecret(context.Context, uuid.UUID, uuid.UUID, []byte) (bool, error)
	GetSecret(context.Context, uuid.UUID, uuid.UUID) ([]byte, error)
}
type Service struct {
	repository Repository
	box        *secretbox.Box
}

func NewService(repository Repository, box *secretbox.Box) *Service {
	return &Service{repository: repository, box: box}
}
func (s *Service) Create(ctx context.Context, tenantID uuid.UUID, rawURL string, description *string) (CreatedEndpoint, error) {
	value, err := validateURL(rawURL)
	if err != nil {
		return CreatedEndpoint{}, err
	}
	desc, err := validateDescription(description)
	if err != nil {
		return CreatedEndpoint{}, err
	}
	id, err := uuid.NewRandom()
	if err != nil {
		return CreatedEndpoint{}, errors.New("generate endpoint ID")
	}
	secret, encrypted, err := s.newSecret(tenantID, id)
	if err != nil {
		return CreatedEndpoint{}, err
	}
	created, err := s.repository.Create(ctx, Endpoint{ID: id, TenantID: tenantID, URL: value, Description: desc, IsActive: true, encryptedSecret: encrypted})
	if err != nil {
		return CreatedEndpoint{}, err
	}
	return CreatedEndpoint{Endpoint: created, SigningSecret: secret}, nil
}

// RotateSecret immediately replaces an endpoint's signing secret.
func (s *Service) RotateSecret(ctx context.Context, tenantID, id uuid.UUID) (string, error) {
	secret, encrypted, err := s.newSecret(tenantID, id)
	if err != nil {
		return "", err
	}
	ok, err := s.repository.RotateSecret(ctx, tenantID, id, encrypted)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", ErrNotFound
	}
	return secret, nil
}

// SigningSecret retrieves a secret for future delivery preparation, scoped to its tenant.
func (s *Service) SigningSecret(ctx context.Context, tenantID, id uuid.UUID) (string, error) {
	encrypted, err := s.repository.GetSecret(ctx, tenantID, id)
	if err != nil {
		return "", err
	}
	plaintext, err := s.box.Decrypt(encrypted, secretAAD(tenantID, id))
	if err != nil {
		return "", errors.New("decrypt endpoint signing secret")
	}
	return string(plaintext), nil
}

func (s *Service) newSecret(tenantID, id uuid.UUID) (string, []byte, error) {
	if s.box == nil {
		return "", nil, errors.New("signing secret encryption unavailable")
	}
	secret, err := signing.GenerateSecret()
	if err != nil {
		return "", nil, err
	}
	encrypted, err := s.box.Encrypt([]byte(secret), secretAAD(tenantID, id))
	if err != nil {
		return "", nil, err
	}
	return secret, encrypted, nil
}
func secretAAD(tenantID, id uuid.UUID) []byte { return []byte(tenantID.String() + ":" + id.String()) }
func (s *Service) List(ctx context.Context, tenantID uuid.UUID) ([]Endpoint, error) {
	return s.repository.List(ctx, tenantID)
}
func (s *Service) Get(ctx context.Context, tenantID, id uuid.UUID) (Endpoint, error) {
	return s.repository.Get(ctx, tenantID, id)
}
func (s *Service) Update(ctx context.Context, tenantID, id uuid.UUID, input UpdateInput) (Endpoint, error) {
	if input.URL == nil && !input.DescriptionSet {
		return Endpoint{}, ErrInvalidInput
	}
	if input.URL != nil {
		value, err := validateURL(*input.URL)
		if err != nil {
			return Endpoint{}, err
		}
		input.URL = &value
	}
	if input.DescriptionSet {
		desc, err := validateDescription(input.Description)
		if err != nil {
			return Endpoint{}, err
		}
		input.Description = desc
	}
	return s.repository.Update(ctx, tenantID, id, input)
}
func (s *Service) Disable(ctx context.Context, tenantID, id uuid.UUID) error {
	ok, err := s.repository.Disable(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}
func validateURL(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > maxURLLength {
		return "", ErrInvalidInput
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme == "" || parsed.Hostname() == "" || parsed.User != nil || parsed.Fragment != "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", ErrInvalidInput
	}
	return parsed.String(), nil
}
func validateDescription(value *string) (*string, error) {
	if value == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*value)
	if len(trimmed) > maxDescriptionLength {
		return nil, ErrInvalidInput
	}
	if trimmed == "" {
		return nil, nil
	}
	return &trimmed, nil
}
