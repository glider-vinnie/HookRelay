package endpoint

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository { return &PostgresRepository{pool} }
func (r *PostgresRepository) Create(ctx context.Context, e Endpoint) (Endpoint, error) {
	return scanEndpoint(r.pool.QueryRow(ctx, `INSERT INTO endpoints (id,tenant_id,url,description,is_active,signing_secret_encrypted) VALUES ($1,$2,$3,$4,TRUE,$5) RETURNING id,tenant_id,url,description,is_active,created_at,updated_at`, e.ID, e.TenantID, e.URL, e.Description, e.encryptedSecret))
}
func (r *PostgresRepository) RotateSecret(ctx context.Context, tenantID, id uuid.UUID, ciphertext []byte) (bool, error) {
	result, err := r.pool.Exec(ctx, `UPDATE endpoints SET signing_secret_encrypted=$3,updated_at=now() WHERE tenant_id=$1 AND id=$2`, tenantID, id, ciphertext)
	if err != nil {
		return false, errors.New("rotate endpoint signing secret")
	}
	return result.RowsAffected() == 1, nil
}
func (r *PostgresRepository) GetSecret(ctx context.Context, tenantID, id uuid.UUID) ([]byte, error) {
	var encrypted []byte
	err := r.pool.QueryRow(ctx, `SELECT signing_secret_encrypted FROM endpoints WHERE tenant_id=$1 AND id=$2`, tenantID, id).Scan(&encrypted)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, errors.New("read endpoint signing secret")
	}
	if len(encrypted) == 0 {
		return nil, errors.New("endpoint signing secret is not configured")
	}
	return encrypted, nil
}
func (r *PostgresRepository) List(ctx context.Context, tenantID uuid.UUID) ([]Endpoint, error) {
	rows, err := r.pool.Query(ctx, `SELECT id,tenant_id,url,description,is_active,created_at,updated_at FROM endpoints WHERE tenant_id=$1 ORDER BY created_at ASC,id ASC`, tenantID)
	if err != nil {
		return nil, errors.New("list endpoints")
	}
	defer rows.Close()
	values, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Endpoint, error) { return scanEndpoint(row) })
	if err != nil {
		return nil, errors.New("collect endpoints")
	}
	return values, nil
}
func (r *PostgresRepository) Get(ctx context.Context, tenantID, id uuid.UUID) (Endpoint, error) {
	return scanEndpoint(r.pool.QueryRow(ctx, `SELECT id,tenant_id,url,description,is_active,created_at,updated_at FROM endpoints WHERE id=$1 AND tenant_id=$2`, id, tenantID))
}
func (r *PostgresRepository) Update(ctx context.Context, tenantID, id uuid.UUID, input UpdateInput) (Endpoint, error) {
	return scanEndpoint(r.pool.QueryRow(ctx, `UPDATE endpoints SET url=COALESCE($3,url),description=CASE WHEN $4 THEN $5 ELSE description END,updated_at=now() WHERE id=$1 AND tenant_id=$2 RETURNING id,tenant_id,url,description,is_active,created_at,updated_at`, id, tenantID, input.URL, input.DescriptionSet, input.Description))
}
func (r *PostgresRepository) Disable(ctx context.Context, tenantID, id uuid.UUID) (bool, error) {
	cmd, err := r.pool.Exec(ctx, `UPDATE endpoints SET is_active=FALSE,updated_at=now() WHERE id=$1 AND tenant_id=$2 AND is_active=TRUE`, id, tenantID)
	if err != nil {
		return false, errors.New("disable endpoint")
	}
	return cmd.RowsAffected() == 1, nil
}
func scanEndpoint(row pgx.Row) (Endpoint, error) {
	var value Endpoint
	err := row.Scan(&value.ID, &value.TenantID, &value.URL, &value.Description, &value.IsActive, &value.CreatedAt, &value.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Endpoint{}, ErrNotFound
	}
	if err != nil {
		return Endpoint{}, errors.New("read endpoint")
	}
	return value, nil
}
