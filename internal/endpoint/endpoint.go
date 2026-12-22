// Package endpoint provides tenant-scoped webhook endpoint operations.
package endpoint

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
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
	ID          uuid.UUID `json:"id"`
	TenantID    uuid.UUID `json:"-"`
	URL         string    `json:"url"`
	Description *string   `json:"description"`
	IsActive    bool      `json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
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
}
type Service struct{ repository Repository }

func NewService(repository Repository) *Service { return &Service{repository} }
func (s *Service) Create(ctx context.Context, tenantID uuid.UUID, rawURL string, description *string) (Endpoint, error) {
	value, err := validateURL(rawURL)
	if err != nil {
		return Endpoint{}, err
	}
	desc, err := validateDescription(description)
	if err != nil {
		return Endpoint{}, err
	}
	id, err := uuid.NewRandom()
	if err != nil {
		return Endpoint{}, errors.New("generate endpoint ID")
	}
	return s.repository.Create(ctx, Endpoint{ID: id, TenantID: tenantID, URL: value, Description: desc, IsActive: true})
}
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
