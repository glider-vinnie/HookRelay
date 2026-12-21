package health

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLive(t *testing.T) {
	recorder := httptest.NewRecorder()

	Live(recorder, httptest.NewRequest(http.MethodGet, "/health", nil))

	assertResponse(t, recorder, "ok")
}

func TestReady(t *testing.T) {
	recorder := httptest.NewRecorder()

	Ready(recorder, httptest.NewRequest(http.MethodGet, "/ready", nil))

	assertResponse(t, recorder, "ready")
}

func assertResponse(t *testing.T, recorder *httptest.ResponseRecorder, wantStatus string) {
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
