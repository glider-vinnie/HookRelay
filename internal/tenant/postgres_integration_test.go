//go:build integration

package tenant

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"hookrelay/internal/config"
)

func TestPostgresRegistrationRollsBackWhenKeyInsertFails(t *testing.T) {
	ctx := context.Background()
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	repository := NewPostgresRepository(pool)
	existingID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, existingID, "integration-existing"); err != nil {
		t.Fatal(err)
	}
	collision := "integration-collision"
	existingKeyID := uuid.New()
	t.Cleanup(func() {
		if _, err := pool.Exec(ctx, `DELETE FROM api_keys WHERE id = $1`, existingKeyID); err != nil {
			t.Error(err)
		}
		if _, err := pool.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, existingID); err != nil {
			t.Error(err)
		}
	})
	if err := repository.CreateKey(ctx, storedAPIKey{APIKey: APIKey{ID: existingKeyID, TenantID: existingID, Name: "existing", Prefix: "hr_live_test"}, Hash: collision}); err != nil {
		t.Fatal(err)
	}
	candidateID := uuid.New()
	err = repository.Register(ctx, Tenant{ID: candidateID, Name: "integration-candidate"}, storedAPIKey{APIKey: APIKey{ID: uuid.New(), TenantID: candidateID, Name: "candidate", Prefix: "hr_live_test"}, Hash: collision})
	if err == nil {
		t.Fatal("expected key collision")
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM tenants WHERE id = $1`, candidateID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("tenant insert was not rolled back")
	}
}
