package event

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type fakeRepository struct {
	calls   int
	tenant  uuid.UUID
	payload json.RawMessage
}

func (f *fakeRepository) Create(_ context.Context, id uuid.UUID, _ string, p json.RawMessage, _ *string) (Result, error) {
	f.calls++
	f.tenant = id
	f.payload = p
	return Result{}, nil
}
func (f *fakeRepository) List(context.Context, uuid.UUID, int, int) ([]Event, error) { return nil, nil }
func (f *fakeRepository) Get(context.Context, uuid.UUID, uuid.UUID) (Event, error) {
	return Event{}, nil
}
func (f *fakeRepository) Deliveries(context.Context, uuid.UUID, uuid.UUID) ([]Delivery, error) {
	return nil, nil
}
func TestCreateValidation(t *testing.T) {
	repo := &fakeRepository{}
	service := NewService(repo)
	id := uuid.New()
	for _, tc := range []struct {
		typ, payload string
		key          *string
	}{{"", "{}", nil}, {" ", "{}", nil}, {strings.Repeat("a", 256), "{}", nil}, {"x", "{", nil}, {"x", "", nil}} {
		if _, err := service.Create(context.Background(), id, tc.typ, json.RawMessage(tc.payload), tc.key); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("accepted %q %q", tc.typ, tc.payload)
		}
	}
	blank := " "
	if _, err := service.Create(context.Background(), id, "x", json.RawMessage(`{}`), &blank); !errors.Is(err, ErrInvalidInput) {
		t.Error("accepted blank idempotency key")
	}
	if _, err := service.Create(context.Background(), id, " x ", json.RawMessage(`{"a":1}`), nil); err != nil || repo.calls != 1 || repo.tenant != id {
		t.Fatalf("valid create: %v", err)
	}
}
