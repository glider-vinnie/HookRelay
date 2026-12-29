package handlers

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"hookrelay/internal/apikey"
	"hookrelay/internal/event"
	"hookrelay/internal/tenant"
)

type eventFake struct {
	tenant        uuid.UUID
	limit, offset int
	result        event.Result
	err           error
}

func (f *eventFake) Create(_ context.Context, id uuid.UUID, _ string, _ json.RawMessage, _ *string) (event.Result, error) {
	f.tenant = id
	return f.result, f.err
}
func (f *eventFake) List(_ context.Context, id uuid.UUID, limit, offset int) ([]event.Event, error) {
	f.tenant = id
	f.limit = limit
	f.offset = offset
	return []event.Event{}, f.err
}
func (f *eventFake) Get(_ context.Context, id, _ uuid.UUID) (event.Event, error) {
	f.tenant = id
	return event.Event{}, f.err
}
func (f *eventFake) Deliveries(_ context.Context, id, _ uuid.UUID) ([]event.Delivery, error) {
	f.tenant = id
	return []event.Delivery{}, f.err
}

func TestEventRoutes(t *testing.T) {
	tenantID := uuid.New()
	fake := &eventFake{}
	router := Router(nil, NewAPI(&fakeTenantService{authenticated: tenant.Tenant{ID: tenantID}}, &fakeEndpointService{}, fake))
	key, err := apikey.Generate()
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body string, authenticated bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if authenticated {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	if got := call("POST", "/api/v1/events", `{"event_type":"user.created","payload":{}}`, false).Code; got != 401 {
		t.Fatalf("unauthenticated: %d", got)
	}
	if got := call("POST", "/api/v1/events", `{"event_type":"user.created","payload":{}}`, true).Code; got != 201 || fake.tenant != tenantID {
		t.Fatalf("create: %d tenant %v", got, fake.tenant)
	}
	if got := call("POST", "/api/v1/events", `{"event_type":"x","payload":{},"tenant_id":"spoof"}`, true).Code; got != 400 {
		t.Fatalf("unknown field: %d", got)
	}
	if got := call("POST", "/api/v1/events", `{"payload":`, true).Code; got != 400 {
		t.Fatalf("invalid JSON: %d", got)
	}
	if got := call("POST", "/api/v1/events", `{"event_type":"x","payload":"`+strings.Repeat("a", maxEventBody)+`"}`, true).Code; got != 413 {
		t.Fatalf("oversize: %d", got)
	}
	fake.result.Replayed = true
	if got := call("POST", "/api/v1/events", `{"event_type":"x","payload":{}}`, true).Code; got != 200 {
		t.Fatalf("replay: %d", got)
	}
	fake.err = event.ErrConflict
	if got := call("POST", "/api/v1/events", `{"event_type":"x","payload":{}}`, true).Code; got != 409 {
		t.Fatalf("conflict: %d", got)
	}
	fake.err = nil
	if got := call("GET", "/api/v1/events?limit=2&offset=3", "", true).Code; got != 200 || fake.limit != 2 || fake.offset != 3 || fake.tenant != tenantID {
		t.Fatalf("pagination: %d", got)
	}
	if got := call("GET", "/api/v1/events?limit=101", "", true).Code; got != 400 {
		t.Fatalf("invalid pagination: %d", got)
	}
	fake.err = event.ErrNotFound
	for _, suffix := range []string{"", "/deliveries"} {
		if got := call("GET", "/api/v1/events/"+uuid.NewString()+suffix, "", true).Code; got != 404 || fake.tenant != tenantID {
			t.Fatalf("not found %s: %d", suffix, got)
		}
	}
}
