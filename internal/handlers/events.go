package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"hookrelay/internal/auth"
	"hookrelay/internal/event"
)

const maxEventBody = 1 << 20

type EventService interface {
	Create(context.Context, uuid.UUID, string, json.RawMessage, *string) (event.Result, error)
	List(context.Context, uuid.UUID, int, int) ([]event.Event, error)
	Get(context.Context, uuid.UUID, uuid.UUID) (event.Event, error)
	Deliveries(context.Context, uuid.UUID, uuid.UUID) ([]event.Delivery, error)
}

func (a *API) createEvent(w http.ResponseWriter, r *http.Request) {
	verified, ok := auth.TenantFromContext(r.Context())
	if !ok {
		internalError(w)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxEventBody)
	var input struct {
		EventType      string          `json:"event_type"`
		Payload        json.RawMessage `json:"payload"`
		IdempotencyKey *string         `json:"idempotency_key"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		eventBodyError(w, err)
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		eventBodyError(w, err)
		return
	}
	result, err := a.events.Create(r.Context(), verified.ID, input.EventType, input.Payload, input.IdempotencyKey)
	if errors.Is(err, event.ErrInvalidInput) {
		badRequest(w)
		return
	}
	if errors.Is(err, event.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "idempotency key conflict"})
		return
	}
	if err != nil {
		internalError(w)
		return
	}
	status := http.StatusCreated
	if result.Replayed {
		status = http.StatusOK
	}
	writeJSON(w, status, result)
}

func eventBodyError(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "request body too large"})
		return
	}
	badRequest(w)
}

func (a *API) listEvents(w http.ResponseWriter, r *http.Request) {
	verified, ok := auth.TenantFromContext(r.Context())
	if !ok {
		internalError(w)
		return
	}
	limit, offset := 50, 0
	var err error
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 100 {
			badRequest(w)
			return
		}
	}
	if raw := r.URL.Query().Get("offset"); raw != "" {
		offset, err = strconv.Atoi(raw)
		if err != nil || offset < 0 || offset > 1000000 {
			badRequest(w)
			return
		}
	}
	items, err := a.events.List(r.Context(), verified.ID, limit, offset)
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Events []event.Event `json:"events"`
		Limit  int           `json:"limit"`
		Offset int           `json:"offset"`
	}{items, limit, offset})
}
func (a *API) getEvent(w http.ResponseWriter, r *http.Request) {
	verified, ok := auth.TenantFromContext(r.Context())
	if !ok {
		internalError(w)
		return
	}
	id, ok := endpointID(w, r)
	if !ok {
		return
	}
	item, err := a.events.Get(r.Context(), verified.ID, id)
	if errors.Is(err, event.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, item)
}
func (a *API) listEventDeliveries(w http.ResponseWriter, r *http.Request) {
	verified, ok := auth.TenantFromContext(r.Context())
	if !ok {
		internalError(w)
		return
	}
	id, ok := endpointID(w, r)
	if !ok {
		return
	}
	items, err := a.events.Deliveries(r.Context(), verified.ID, id)
	if errors.Is(err, event.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Deliveries []event.Delivery `json:"deliveries"`
	}{items})
}
