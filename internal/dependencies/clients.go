// Package dependencies manages connections to required external infrastructure.
package dependencies

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"hookrelay/internal/config"
	"hookrelay/internal/health"
)

const connectionTimeout = 5 * time.Second

// Clients owns the PostgreSQL and Redis clients used by the application.
type Clients struct {
	postgres *pgxpool.Pool
	redis    *redis.Client
}

// Postgres returns the initialized PostgreSQL connection pool.
func (c *Clients) Postgres() *pgxpool.Pool { return c.postgres }

// New initializes and verifies connections to PostgreSQL and Redis.
func New(ctx context.Context, cfg config.Config) (*Clients, error) {
	connectCtx, cancel := context.WithTimeout(ctx, connectionTimeout)
	defer cancel()

	postgres, err := pgxpool.New(connectCtx, cfg.DatabaseURL)
	if err != nil {
		return nil, errors.New("initialize PostgreSQL pool")
	}
	if err := postgres.Ping(connectCtx); err != nil {
		postgres.Close()
		return nil, errors.New("connect to PostgreSQL")
	}

	redisClient := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})
	if err := redisClient.Ping(connectCtx).Err(); err != nil {
		if closeErr := closeClients(postgres, redisClient); closeErr != nil {
			return nil, fmt.Errorf("connect to Redis and close dependencies: %w", closeErr)
		}
		return nil, errors.New("connect to Redis")
	}

	return &Clients{postgres: postgres, redis: redisClient}, nil
}

// Check returns the current availability of required dependencies.
func (c *Clients) Check(ctx context.Context) health.Dependencies {
	var checks sync.WaitGroup
	checks.Add(2)

	postgresStatus := make(chan health.DependencyStatus, 1)
	go func() {
		defer checks.Done()
		postgresStatus <- c.checkPostgres(ctx)
	}()

	redisStatus := make(chan health.DependencyStatus, 1)
	go func() {
		defer checks.Done()
		redisStatus <- c.checkRedis(ctx)
	}()

	checks.Wait()
	return health.Dependencies{
		Postgres: <-postgresStatus,
		Redis:    <-redisStatus,
	}
}

// Close releases all dependency resources.
func (c *Clients) Close() error {
	if err := closeClients(c.postgres, c.redis); err != nil {
		return fmt.Errorf("close dependencies: %w", err)
	}

	return nil
}

func (c *Clients) checkPostgres(ctx context.Context) health.DependencyStatus {
	if err := c.postgres.Ping(ctx); err != nil {
		return health.DependencyUnavailable
	}

	return health.DependencyAvailable
}

func (c *Clients) checkRedis(ctx context.Context) health.DependencyStatus {
	if err := c.redis.Ping(ctx).Err(); err != nil {
		return health.DependencyUnavailable
	}

	return health.DependencyAvailable
}

func closeClients(postgres *pgxpool.Pool, redisClient *redis.Client) error {
	var closeErrors []error
	if redisClient != nil {
		if err := redisClient.Close(); err != nil {
			closeErrors = append(closeErrors, err)
		}
	}
	if postgres != nil {
		postgres.Close()
	}

	return errors.Join(closeErrors...)
}
