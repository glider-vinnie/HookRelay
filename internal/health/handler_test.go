package health

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLive(t *testing.T) {
	handler := New(nil)
	recorder := httptest.NewRecorder()

	handler.Live(recorder, httptest.NewRequest(http.MethodGet, "/health", nil))

	assertLivenessResponse(t, recorder, "ok")
}

func TestReadyWhenDependenciesAreAvailable(t *testing.T) {
	handler := New(fakeChecker{dependencies: healthyDependencies()})
	recorder := httptest.NewRecorder()

	handler.Ready(recorder, httptest.NewRequest(http.MethodGet, "/ready", nil))

	assertReadinessResponse(t, recorder, http.StatusOK, "ready", healthyDependencies())
}

func TestReadyWhenPostgresIsUnavailable(t *testing.T) {
	dependencies := healthyDependencies()
	dependencies.Postgres = DependencyUnavailable
	handler := New(fakeChecker{dependencies: dependencies})
	recorder := httptest.NewRecorder()

	handler.Ready(recorder, httptest.NewRequest(http.MethodGet, "/ready", nil))

	assertReadinessResponse(t, recorder, http.StatusServiceUnavailable, "not_ready", dependencies)
}

func TestReadyWhenRedisIsUnavailable(t *testing.T) {
	dependencies := healthyDependencies()
	dependencies.Redis = DependencyUnavailable
	handler := New(fakeChecker{dependencies: dependencies})
	recorder := httptest.NewRecorder()

	handler.Ready(recorder, httptest.NewRequest(http.MethodGet, "/ready", nil))

	assertReadinessResponse(t, recorder, http.StatusServiceUnavailable, "not_ready", dependencies)
}

func TestLiveWhenDependenciesAreUnavailable(t *testing.T) {
	handler := New(fakeChecker{dependencies: Dependencies{Postgres: DependencyUnavailable, Redis: DependencyUnavailable}})
	recorder := httptest.NewRecorder()

	handler.Live(recorder, httptest.NewRequest(http.MethodGet, "/health", nil))

	assertLivenessResponse(t, recorder, "ok")
}

type fakeChecker struct {
	dependencies Dependencies
}

func (f fakeChecker) Check(_ context.Context) Dependencies {
	return f.dependencies
}

func healthyDependencies() Dependencies {
	return Dependencies{Postgres: DependencyAvailable, Redis: DependencyAvailable}
}

func assertLivenessResponse(t *testing.T, recorder *httptest.ResponseRecorder, wantStatus string) {
	t.Helper()

	if recorder.Code != http.StatusOK {
		t.Fatalf("status code = %d, want %d", recorder.Code, http.StatusOK)
	}
	if contentType := recorder.Header().Get("Content-Type"); contentType != "application/json" {
		t.Errorf("Content-Type = %q, want %q", contentType, "application/json")
	}

	var body response
	if err := json.NewDecoder(recorder.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Status != wantStatus {
		t.Errorf("status = %q, want %q", body.Status, wantStatus)
	}
}

func assertReadinessResponse(t *testing.T, recorder *httptest.ResponseRecorder, wantCode int, wantStatus string, wantDependencies Dependencies) {
	t.Helper()

	if recorder.Code != wantCode {
		t.Fatalf("status code = %d, want %d", recorder.Code, wantCode)
	}
	if contentType := recorder.Header().Get("Content-Type"); contentType != "application/json" {
		t.Errorf("Content-Type = %q, want %q", contentType, "application/json")
	}

	var body readinessResponse
	if err := json.NewDecoder(recorder.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Status != wantStatus {
		t.Errorf("status = %q, want %q", body.Status, wantStatus)
	}
	if body.Dependencies != wantDependencies {
		t.Errorf("dependencies = %+v, want %+v", body.Dependencies, wantDependencies)
	}
}
