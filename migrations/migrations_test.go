package migrations

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var migrationFilePattern = regexp.MustCompile(`^\d{5}_[a-z0-9_]+\.sql$`)

func TestMigrationFilesAreDiscoverableAndOrdered(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read migrations directory: %v", err)
	}

	var migrationFiles []string
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".sql" {
			continue
		}
		if !migrationFilePattern.MatchString(entry.Name()) {
			t.Errorf("migration filename %q does not match %s", entry.Name(), migrationFilePattern)
		}
		migrationFiles = append(migrationFiles, entry.Name())
	}

	if len(migrationFiles) == 0 {
		t.Fatal("no migration files found")
	}

	sorted := append([]string(nil), migrationFiles...)
	sort.Strings(sorted)
	for index := range migrationFiles {
		if migrationFiles[index] != sorted[index] {
			t.Fatalf("migration files are not ordered: %v", migrationFiles)
		}
	}
}

func TestInitialSchemaMigrationHasGooseSectionsAndCoreConstraints(t *testing.T) {
	contents, err := os.ReadFile("00001_initial_schema.sql")
	if err != nil {
		t.Fatalf("read initial schema migration: %v", err)
	}

	sql := string(contents)
	upIndex := strings.Index(sql, "-- +goose Up")
	downIndex := strings.Index(sql, "-- +goose Down")
	if upIndex == -1 || downIndex == -1 || downIndex < upIndex {
		t.Fatal("migration must contain ordered Goose Up and Down sections")
	}

	for _, expected := range []string{
		"CREATE TABLE tenants",
		"CREATE TABLE endpoints",
		"CREATE TABLE events",
		"CREATE TABLE subscriptions",
		"CREATE TABLE deliveries",
		"CREATE TABLE delivery_attempts",
		"FOREIGN KEY (tenant_id, endpoint_id)",
		"FOREIGN KEY (tenant_id, event_id)",
		"FOREIGN KEY (tenant_id, delivery_id)",
		"events_tenant_idempotency_key_idx",
		"subscriptions_endpoint_id_event_type_idx",
		"deliveries_status_next_attempt_at_idx",
	} {
		if !strings.Contains(sql, expected) {
			t.Errorf("migration is missing %q", expected)
		}
	}
}

func TestAPIKeyMigrationHasGooseSections(t *testing.T) {
	contents, err := os.ReadFile("00002_api_keys.sql")
	if err != nil {
		t.Fatalf("read API key migration: %v", err)
	}
	sql := string(contents)
	for _, expected := range []string{"-- +goose Up", "-- +goose Down", "CREATE TABLE api_keys", "key_hash TEXT NOT NULL UNIQUE", "api_keys_tenant_id_idx", "REFERENCES tenants(id)"} {
		if !strings.Contains(sql, expected) {
			t.Errorf("migration is missing %q", expected)
		}
	}
}

func TestEndpointSecretMigrationHasGooseSections(t *testing.T) {
	contents, err := os.ReadFile("00003_endpoint_signing_secrets.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(contents)
	up, down := strings.Index(sql, "-- +goose Up"), strings.Index(sql, "-- +goose Down")
	if up < 0 || down <= up || !strings.Contains(sql, "ADD COLUMN signing_secret_encrypted BYTEA") || !strings.Contains(sql, "DROP COLUMN signing_secret_encrypted") {
		t.Fatal("invalid endpoint secret migration")
	}
}
