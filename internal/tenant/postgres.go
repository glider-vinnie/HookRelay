package tenant

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresRepository persists tenant state in PostgreSQL.
type PostgresRepository struct{ pool *pgxpool.Pool }

// NewPostgresRepository constructs a PostgreSQL-backed repository.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) Register(ctx context.Context, tenant Tenant, key storedAPIKey) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return errors.New("begin tenant registration")
	}
	if _, err := tx.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenant.ID, tenant.Name); err != nil {
		return rollback(ctx, tx, errors.New("create tenant"))
	}
	if err := insertKey(ctx, tx, key); err != nil {
		return rollback(ctx, tx, errors.New("create initial API key"))
	}
	if err := tx.Commit(ctx); err != nil {
		return errors.New("commit tenant registration")
	}
	return nil
}

func (r *PostgresRepository) CreateKey(ctx context.Context, key storedAPIKey) error {
	if _, err := r.pool.Exec(ctx, `INSERT INTO api_keys (id, tenant_id, name, key_prefix, key_hash) VALUES ($1, $2, $3, $4, $5)`, key.ID, key.TenantID, key.Name, key.Prefix, key.Hash); err != nil {
		return errors.New("create API key")
	}
	return nil
}

func (r *PostgresRepository) Authenticate(ctx context.Context, hash string) (Tenant, error) {
	var tenant Tenant
	err := r.pool.QueryRow(ctx, `UPDATE api_keys AS k SET last_used_at = now() FROM tenants AS t WHERE k.key_hash = $1 AND k.revoked_at IS NULL AND t.id = k.tenant_id RETURNING t.id, t.name`, hash).Scan(&tenant.ID, &tenant.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return Tenant{}, ErrNotFound
	}
	if err != nil {
		return Tenant{}, errors.New("authenticate API key")
	}
	return tenant, nil
}

func (r *PostgresRepository) ListKeys(ctx context.Context, tenantID uuid.UUID) ([]APIKey, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, tenant_id, name, key_prefix, created_at, revoked_at, last_used_at FROM api_keys WHERE tenant_id = $1 ORDER BY created_at DESC`, tenantID)
	if err != nil {
		return nil, errors.New("list API keys")
	}
	defer rows.Close()
	keys, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (APIKey, error) {
		var key APIKey
		err := row.Scan(&key.ID, &key.TenantID, &key.Name, &key.Prefix, &key.CreatedAt, &key.RevokedAt, &key.LastUsedAt)
		return key, err
	})
	if err != nil {
		return nil, errors.New("collect API keys")
	}
	return keys, nil
}

func (r *PostgresRepository) RevokeKey(ctx context.Context, tenantID, keyID uuid.UUID) (bool, error) {
	command, err := r.pool.Exec(ctx, `UPDATE api_keys SET revoked_at = now() WHERE id = $1 AND tenant_id = $2 AND revoked_at IS NULL`, keyID, tenantID)
	if err != nil {
		return false, errors.New("revoke API key")
	}
	return command.RowsAffected() == 1, nil
}

func insertKey(ctx context.Context, tx pgx.Tx, key storedAPIKey) error {
	_, err := tx.Exec(ctx, `INSERT INTO api_keys (id, tenant_id, name, key_prefix, key_hash) VALUES ($1, $2, $3, $4, $5)`, key.ID, key.TenantID, key.Name, key.Prefix, key.Hash)
	return err
}

func rollback(ctx context.Context, tx pgx.Tx, cause error) error {
	if err := tx.Rollback(ctx); err != nil {
		return errors.Join(cause, fmt.Errorf("rollback tenant registration: %w", err))
	}
	return cause
}
