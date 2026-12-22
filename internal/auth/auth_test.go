package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"hookrelay/internal/apikey"
	"hookrelay/internal/tenant"
)

type fakeAuthenticator struct {
	tenant tenant.Tenant
	err    error
}

func (f fakeAuthenticator) Authenticate(_ context.Context, _ string) (tenant.Tenant, error) {
	return f.tenant, f.err
}
func TestRequire(t *testing.T) {
	verified := tenant.Tenant{ID: uuid.New(), Name: "A"}
	key, _ := apikey.Generate()
	for _, test := range []struct {
		name, header string
		auth         fakeAuthenticator
		want         int
	}{{"missing", "", fakeAuthenticator{}, 401}, {"malformed", "Bearer nope", fakeAuthenticator{}, 401}, {"invalid", "Bearer " + key, fakeAuthenticator{err: tenant.ErrInvalidCredentials}, 401}, {"database", "Bearer " + key, fakeAuthenticator{err: errors.New("db")}, 500}, {"valid", "Bearer " + key, fakeAuthenticator{tenant: verified}, 200}} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			request.Header.Set("Authorization", test.header)
			recorder := httptest.NewRecorder()
			New(test.auth).Require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got, ok := TenantFromContext(r.Context())
				if !ok || got != verified {
					t.Error("missing verified tenant")
				}
				w.WriteHeader(200)
			})).ServeHTTP(recorder, request)
			if recorder.Code != test.want {
				t.Fatalf("status=%d", recorder.Code)
			}
		})
	}
}
