//go:build integration

package endpoint

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"hookrelay/internal/secretbox"
)

func TestPostgresSecretRotation(t *testing.T) {
	dsn := os.Getenv("HOOKRELAY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set HOOKRELAY_TEST_DATABASE_URL to an isolated test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := "hookrelay_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
	}()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	for _, name := range []string{"00001_initial_schema.sql", "00003_endpoint_signing_secrets.sql"} {
		data, err := os.ReadFile("../../migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, strings.SplitN(string(data), "-- +goose Down", 2)[0]); err != nil {
			t.Fatal(err)
		}
	}
	owner, foreign := uuid.New(), uuid.New()
	if _, err = pool.Exec(ctx, `INSERT INTO tenants(id,name) VALUES ($1,'owner'),($2,'foreign')`, owner, foreign); err != nil {
		t.Fatal(err)
	}
	box, err := secretbox.New(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(NewPostgresRepository(pool), box)
	created, err := service.Create(ctx, owner, "https://example.com/webhook", nil)
	if err != nil {
		t.Fatal(err)
	}
	var ciphertext []byte
	if err = pool.QueryRow(ctx, `SELECT signing_secret_encrypted FROM endpoints WHERE id=$1`, created.ID).Scan(&ciphertext); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(ciphertext), created.SigningSecret) {
		t.Fatal("stored plaintext secret")
	}
	if _, err = service.RotateSecret(ctx, foreign, created.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign rotation: %v", err)
	}
	newSecret, err := service.RotateSecret(ctx, owner, created.ID)
	if err != nil || newSecret == created.SigningSecret {
		t.Fatal("rotation failed")
	}
	current, err := service.SigningSecret(ctx, owner, created.ID)
	if err != nil || current != newSecret {
		t.Fatal("new secret not active")
	}
	item, err := service.Get(ctx, owner, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(item)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), newSecret) || strings.Contains(string(encoded), created.SigningSecret) {
		t.Fatal("GET exposes secret")
	}
}
