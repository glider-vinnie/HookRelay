package event

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

// Create uses the unique idempotency index to coordinate concurrent requests.
func (r *PostgresRepository) Create(ctx context.Context, tenantID uuid.UUID, eventType string, payload json.RawMessage, key *string) (result Result, err error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("begin event transaction: %w", err)
	}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if rollbackErr := tx.Rollback(cleanupCtx); rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
			err = errors.Join(err, fmt.Errorf("rollback event transaction: %w", rollbackErr))
		}
	}()
	err = tx.QueryRow(ctx, `INSERT INTO events (tenant_id, event_type, payload, idempotency_key)
		VALUES ($1,$2,$3::jsonb,$4)
		ON CONFLICT (tenant_id, idempotency_key) WHERE idempotency_key IS NOT NULL DO NOTHING
		RETURNING id,event_type,payload,created_at`, tenantID, eventType, []byte(payload), key).Scan(&result.ID, &result.EventType, &result.Payload, &result.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		var matches bool
		err = tx.QueryRow(ctx, `SELECT id,event_type,payload,created_at,(event_type=$3 AND payload=$4::jsonb)
			FROM events WHERE tenant_id=$1 AND idempotency_key=$2`, tenantID, key, eventType, []byte(payload)).Scan(&result.ID, &result.EventType, &result.Payload, &result.CreatedAt, &matches)
		if err != nil {
			return Result{}, fmt.Errorf("read existing event: %w", err)
		}
		if !matches {
			return Result{}, ErrConflict
		}
		result.Replayed = true
		if err = tx.QueryRow(ctx, `SELECT count(*) FROM deliveries WHERE tenant_id=$1 AND event_id=$2`, tenantID, result.ID).Scan(&result.DeliveriesCreated); err != nil {
			return Result{}, fmt.Errorf("count event deliveries: %w", err)
		}
	} else if err != nil {
		return Result{}, fmt.Errorf("insert event: %w", err)
	}
	if !result.Replayed {
		tag, insertErr := tx.Exec(ctx, `INSERT INTO deliveries (tenant_id,event_id,endpoint_id,status)
			SELECT $1,$2,s.endpoint_id,'pending' FROM subscriptions s
			JOIN endpoints e ON e.tenant_id=s.tenant_id AND e.id=s.endpoint_id
			WHERE s.tenant_id=$1 AND s.event_type=$3 AND e.is_active=TRUE`, tenantID, result.ID, eventType)
		if insertErr != nil {
			return Result{}, fmt.Errorf("insert event deliveries: %w", insertErr)
		}
		result.DeliveriesCreated = int(tag.RowsAffected())
	}
	if err = tx.Commit(ctx); err != nil {
		return Result{}, fmt.Errorf("commit event transaction: %w", err)
	}
	return result, nil
}

func (r *PostgresRepository) List(ctx context.Context, tenantID uuid.UUID, limit, offset int) ([]Event, error) {
	rows, err := r.pool.Query(ctx, `SELECT id,event_type,payload,created_at FROM events WHERE tenant_id=$1 ORDER BY created_at DESC,id DESC LIMIT $2 OFFSET $3`, tenantID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list events: %w", err)
	}
	defer rows.Close()
	items := make([]Event, 0)
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID, &e.EventType, &e.Payload, &e.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan event: %w", err)
		}
		items = append(items, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate events: %w", err)
	}
	return items, nil
}
func (r *PostgresRepository) Get(ctx context.Context, tenantID, id uuid.UUID) (Event, error) {
	var e Event
	err := r.pool.QueryRow(ctx, `SELECT id,event_type,payload,created_at FROM events WHERE tenant_id=$1 AND id=$2`, tenantID, id).Scan(&e.ID, &e.EventType, &e.Payload, &e.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Event{}, ErrNotFound
	}
	if err != nil {
		return Event{}, fmt.Errorf("get event: %w", err)
	}
	return e, nil
}
func (r *PostgresRepository) Deliveries(ctx context.Context, tenantID, id uuid.UUID) ([]Delivery, error) {
	if _, err := r.Get(ctx, tenantID, id); err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `SELECT id,event_id,endpoint_id,status,attempt_count,next_attempt_at,created_at,updated_at FROM deliveries WHERE tenant_id=$1 AND event_id=$2 ORDER BY created_at,id`, tenantID, id)
	if err != nil {
		return nil, fmt.Errorf("list deliveries: %w", err)
	}
	defer rows.Close()
	items := make([]Delivery, 0)
	for rows.Next() {
		var d Delivery
		if err := rows.Scan(&d.ID, &d.EventID, &d.EndpointID, &d.Status, &d.AttemptCount, &d.NextAttemptAt, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan delivery: %w", err)
		}
		items = append(items, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate deliveries: %w", err)
	}
	return items, nil
}
