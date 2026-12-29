//go:build integration

package event

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// This test creates and drops a uniquely named schema in an explicitly supplied test database.
func TestPostgresIngestion(t *testing.T) {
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
		cleanupCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanupCtx, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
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
	migration, err := os.ReadFile("../../migrations/00001_initial_schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	up := strings.SplitN(string(migration), "-- +goose Down", 2)[0]
	if _, err = pool.Exec(ctx, up); err != nil {
		t.Fatal(err)
	}
	tenantA, tenantB := uuid.New(), uuid.New()
	if _, err = pool.Exec(ctx, `INSERT INTO tenants(id,name) VALUES ($1,'A'),($2,'B')`, tenantA, tenantB); err != nil {
		t.Fatal(err)
	}
	active, active2, inactive, foreign := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	if _, err = pool.Exec(ctx, `INSERT INTO endpoints(id,tenant_id,url,is_active) VALUES ($1,$5,'https://a',true),($2,$5,'https://b',true),($3,$5,'https://c',false),($4,$6,'https://d',true)`, active, active2, inactive, foreign, tenantA, tenantB); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO subscriptions(tenant_id,endpoint_id,event_type) VALUES ($1,$3,'user.created'),($1,$4,'user.created'),($1,$5,'user.created'),($2,$6,'user.created'),($1,$3,'other')`, tenantA, tenantB, active, active2, inactive, foreign); err != nil {
		t.Fatal(err)
	}
	repo := NewPostgresRepository(pool)
	key := "same-key"
	payload := json.RawMessage(`{"x":1}`)
	const n = 8
	results := make([]Result, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = repo.Create(ctx, tenantA, "user.created", payload, &key)
		}(i)
	}
	wg.Wait()
	created := 0
	for i := range results {
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
		if results[i].ID != results[0].ID || results[i].DeliveriesCreated != 2 {
			t.Fatalf("unexpected result: %+v", results[i])
		}
		if !results[i].Replayed {
			created++
		}
	}
	if created != 1 {
		t.Fatalf("created %d events", created)
	}
	if _, err = repo.Create(ctx, tenantA, "other", payload, &key); !errors.Is(err, ErrConflict) {
		t.Fatalf("type conflict: %v", err)
	}
	if _, err = repo.Create(ctx, tenantA, "user.created", json.RawMessage(`{"x":2}`), &key); !errors.Is(err, ErrConflict) {
		t.Fatalf("payload conflict: %v", err)
	}
	other, err := repo.Create(ctx, tenantB, "user.created", payload, &key)
	if err != nil || other.DeliveriesCreated != 1 {
		t.Fatalf("independent tenant: %+v %v", other, err)
	}
	if _, err = repo.Get(ctx, tenantB, results[0].ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign event: %v", err)
	}
	if _, err = repo.Deliveries(ctx, tenantB, results[0].ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign deliveries: %v", err)
	}
	deliveries, err := repo.Deliveries(ctx, tenantA, results[0].ID)
	if err != nil || len(deliveries) != 2 || deliveries[0].Status != "pending" {
		t.Fatalf("deliveries: %+v %v", deliveries, err)
	}
	noMatch, err := repo.Create(ctx, tenantA, "nothing", payload, nil)
	if err != nil || noMatch.DeliveriesCreated != 0 {
		t.Fatalf("no subscriptions: %+v %v", noMatch, err)
	}
	another, err := repo.Create(ctx, tenantA, "nothing", payload, nil)
	if err != nil || another.ID == noMatch.ID {
		t.Fatalf("events without idempotency keys must be distinct: %v", err)
	}
	foreignList, err := repo.List(ctx, tenantB, 100, 0)
	if err != nil || len(foreignList) != 1 || foreignList[0].ID != other.ID {
		t.Fatalf("tenant-scoped list: %+v %v", foreignList, err)
	}
	page, err := repo.List(ctx, tenantA, 1, 1)
	if err != nil || len(page) != 1 {
		t.Fatalf("pagination: %v %v", page, err)
	}
	// Force a delivery insertion failure and verify that the event rolls back.
	if _, err = pool.Exec(ctx, `ALTER TABLE deliveries ADD CONSTRAINT test_reject_delivery CHECK (false) NOT VALID`); err != nil {
		t.Fatal(err)
	}
	failKey := "failure"
	if _, err = repo.Create(ctx, tenantA, "user.created", payload, &failKey); err == nil {
		t.Fatal("expected delivery failure")
	}
	var count int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM events WHERE tenant_id=$1 AND idempotency_key=$2`, tenantA, failKey).Scan(&count); err != nil || count != 0 {
		t.Fatalf("failed event remained: count %d, error %v", count, err)
	}
}
