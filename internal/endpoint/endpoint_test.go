package endpoint

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"hookrelay/internal/secretbox"
	"strings"
	"testing"
)

type fakeRepo struct {
	created Endpoint
	updated UpdateInput
	tenant  uuid.UUID
	disable bool
	secrets map[uuid.UUID][]byte
	owner   uuid.UUID
}

func (f *fakeRepo) Create(_ context.Context, e Endpoint) (Endpoint, error) {
	f.created = e
	return e, nil
}
func (f *fakeRepo) List(_ context.Context, id uuid.UUID) ([]Endpoint, error) {
	f.tenant = id
	return nil, nil
}
func (f *fakeRepo) Get(_ context.Context, _, _ uuid.UUID) (Endpoint, error) {
	return Endpoint{}, ErrNotFound
}
func (f *fakeRepo) Update(_ context.Context, tenantID, _ uuid.UUID, input UpdateInput) (Endpoint, error) {
	f.tenant = tenantID
	f.updated = input
	return Endpoint{}, nil
}
func (f *fakeRepo) Disable(_ context.Context, tenantID, _ uuid.UUID) (bool, error) {
	f.tenant = tenantID
	return f.disable, nil
}
func (f *fakeRepo) RotateSecret(_ context.Context, tenantID, id uuid.UUID, value []byte) (bool, error) {
	if tenantID != f.owner {
		return false, nil
	}
	if f.secrets == nil {
		f.secrets = make(map[uuid.UUID][]byte)
	}
	f.secrets[id] = value
	return true, nil
}
func (f *fakeRepo) GetSecret(_ context.Context, tenantID, id uuid.UUID) ([]byte, error) {
	if tenantID != f.owner {
		return nil, ErrNotFound
	}
	return f.secrets[id], nil
}
func testBox(t *testing.T) *secretbox.Box {
	t.Helper()
	box, err := secretbox.New(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	return box
}
func TestCreateValidatesURL(t *testing.T) {
	repo := &fakeRepo{}
	service := NewService(repo, testBox(t))
	tenantID := uuid.New()
	value, err := service.Create(context.Background(), tenantID, "https://example.com/hooks", nil)
	if err != nil || !value.IsActive || repo.created.TenantID != tenantID {
		t.Fatal("valid endpoint was not created")
	}
	if value.SigningSecret == "" || string(repo.created.encryptedSecret) == value.SigningSecret {
		t.Fatal("creation did not encrypt the signing secret")
	}
	metadata, err := json.Marshal(repo.created)
	if err != nil || strings.Contains(string(metadata), value.SigningSecret) || strings.Contains(string(metadata), "signing_secret") {
		t.Fatal("ordinary endpoint metadata exposes signing material")
	}
	for _, raw := range []string{"", "ftp://example.com", "https://user:pass@example.com", "https://example.com/#fragment"} {
		if _, err := service.Create(context.Background(), tenantID, raw, nil); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("accepted %q", raw)
		}
	}
}
func TestUpdateRequiresFieldsAndScopesTenant(t *testing.T) {
	repo := &fakeRepo{}
	service := NewService(repo, testBox(t))
	tenantID := uuid.New()
	id := uuid.New()
	if _, err := service.Update(context.Background(), tenantID, id, UpdateInput{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatal("empty update accepted")
	}
	value := "https://example.com/new"
	if _, err := service.Update(context.Background(), tenantID, id, UpdateInput{URL: &value}); err != nil || repo.tenant != tenantID {
		t.Fatal("update was not tenant scoped")
	}
}
func TestDisableRepeatedIsNotFound(t *testing.T) {
	repo := &fakeRepo{}
	err := NewService(repo, testBox(t)).Disable(context.Background(), uuid.New(), uuid.New())
	if !errors.Is(err, ErrNotFound) {
		t.Fatal("repeat disable must be not found")
	}
}

func TestRotateSecretIsTenantScopedAndReplacesOldSecret(t *testing.T) {
	owner, id := uuid.New(), uuid.New()
	repo := &fakeRepo{owner: owner}
	service := NewService(repo, testBox(t))
	ctx := context.Background()
	first, err := service.RotateSecret(ctx, owner, id)
	if err != nil {
		t.Fatal(err)
	}
	if string(repo.secrets[id]) == first {
		t.Fatal("stored plaintext")
	}
	second, err := service.RotateSecret(ctx, owner, id)
	if err != nil || first == second {
		t.Fatal("secret not rotated")
	}
	stored, err := service.SigningSecret(ctx, owner, id)
	if err != nil || stored != second {
		t.Fatal("new secret not used")
	}
	if _, err := service.RotateSecret(ctx, uuid.New(), id); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign tenant was allowed")
	}
}
