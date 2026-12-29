// Package event implements tenant-scoped event ingestion and retrieval.
package event

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrInvalidInput = errors.New("invalid event input")
	ErrNotFound     = errors.New("event not found")
	ErrConflict     = errors.New("idempotency key already used for another event")
)

type Event struct {
	ID        uuid.UUID       `json:"id"`
	EventType string          `json:"event_type"`
	Payload   json.RawMessage `json:"payload"`
	CreatedAt time.Time       `json:"created_at"`
}

type Delivery struct {
	ID            uuid.UUID  `json:"id"`
	EventID       uuid.UUID  `json:"event_id"`
	EndpointID    uuid.UUID  `json:"endpoint_id"`
	Status        string     `json:"status"`
	AttemptCount  int        `json:"attempt_count"`
	NextAttemptAt *time.Time `json:"next_attempt_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type Result struct {
	Event
	DeliveriesCreated int  `json:"deliveries_created"`
	Replayed          bool `json:"-"`
}

type Repository interface {
	Create(context.Context, uuid.UUID, string, json.RawMessage, *string) (Result, error)
	List(context.Context, uuid.UUID, int, int) ([]Event, error)
	Get(context.Context, uuid.UUID, uuid.UUID) (Event, error)
	Deliveries(context.Context, uuid.UUID, uuid.UUID) ([]Delivery, error)
}

type Service struct{ repository Repository }

func NewService(repository Repository) *Service { return &Service{repository: repository} }

func (s *Service) Create(ctx context.Context, tenantID uuid.UUID, eventType string, payload json.RawMessage, key *string) (Result, error) {
	eventType = strings.TrimSpace(eventType)
	if eventType == "" || len(eventType) > 255 || !json.Valid(payload) {
		return Result{}, ErrInvalidInput
	}
	if key != nil && (strings.TrimSpace(*key) == "" || len(*key) > 255) {
		return Result{}, ErrInvalidInput
	}
	return s.repository.Create(ctx, tenantID, eventType, payload, key)
}
func (s *Service) List(ctx context.Context, tenantID uuid.UUID, limit, offset int) ([]Event, error) {
	return s.repository.List(ctx, tenantID, limit, offset)
}
func (s *Service) Get(ctx context.Context, tenantID, id uuid.UUID) (Event, error) {
	return s.repository.Get(ctx, tenantID, id)
}
func (s *Service) Deliveries(ctx context.Context, tenantID, id uuid.UUID) ([]Delivery, error) {
	return s.repository.Deliveries(ctx, tenantID, id)
}
