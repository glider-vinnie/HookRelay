# HookRelay

HookRelay is a production-oriented, multi-tenant webhook delivery platform. The current foundation includes a Go HTTP service, PostgreSQL and Redis local infrastructure, health checks, structured logging, and graceful shutdown.

## Architecture

PostgreSQL is HookRelay's persistent datastore and Redis is reserved for future background-job infrastructure. The application creates a PostgreSQL connection pool and a Redis client at startup, verifies both with a bounded ping, and closes both during shutdown. Database schema changes are managed manually with [Goose](https://github.com/pressly/goose) SQL migrations; the API never runs migrations automatically.

## Database schema

The initial schema is maintained in [`migrations/00001_initial_schema.sql`](migrations/00001_initial_schema.sql).

- `tenants` represents an isolated HookRelay customer account.
- `endpoints` contains webhook destinations owned by a tenant.
- `events` records published tenant events and their JSON payloads.
- `subscriptions` connects a tenant endpoint to an event type.
- `deliveries` represents the planned delivery of one event to one endpoint.
- `delivery_attempts` records individual attempts for a delivery.

Foreign keys combine `tenant_id` with the referenced resource where a relationship could otherwise cross tenant boundaries. For example, a subscription can only reference an endpoint belonging to the same tenant, and deliveries and attempts have the same protection. The database also prevents duplicate subscriptions, deliveries, attempts, and non-null event idempotency keys for a tenant.

## Prerequisites

- Go 1.27 or later
- GNU Make (or a compatible `make` command)
- Docker Desktop or Docker Engine with Docker Compose v2

## Installation

```sh
git clone <repository-url>
cd hookrelay
go mod download
```

Copy `.env.example` to `.env` for local Docker Compose configuration. The example contains development-only values; never commit a real `.env` file. Docker Compose reads `.env` automatically. The Go application reads values from its process environment and also has the documented local defaults.

```sh
cp .env.example .env
```

Keep `DATABASE_URL` synchronized with the `POSTGRES_*` settings when customizing local credentials or ports. Leave `REDIS_PASSWORD` empty when using the supplied Compose setup.

## Local infrastructure

Start PostgreSQL and Redis:

```sh
docker compose up -d
# or: make infra-up
```

Check service health with `docker compose ps`; both services should report `healthy`. Stop the services without deleting data:

```sh
docker compose down
# or: make infra-down
```

The `postgres_data` and `redis_data` named volumes persist across normal shutdowns. To intentionally delete all local development data, run:

```sh
docker compose down -v
```

## Database migrations

Migrations use the existing `DATABASE_URL` configuration. Start PostgreSQL before running them:

```sh
make migrate-up
make migrate-status
```

To reverse the most recently applied migration:

```sh
make migrate-down
```

`migrate-down` removes schema objects created by the latest migration, so use it only for local development or a deliberate rollback. To inspect the resulting schema locally, connect with `psql` and run `\dt`, `\d+ deliveries`, or `\d+ delivery_attempts`.

## Run locally

```sh
make run
```

The server listens on `:8080` by default. Configuration can be changed with these environment variables:

- `APP_ENV` (default: `development`)
- `HTTP_ADDR` (default: `:8080`)
- `READ_TIMEOUT` (default: `5s`)
- `WRITE_TIMEOUT` (default: `10s`)
- `IDLE_TIMEOUT` (default: `60s`)
- `DATABASE_URL` (default: local `hookrelay` PostgreSQL URL)
- `REDIS_ADDR` (default: `localhost:6379`)
- `REDIS_PASSWORD` (default: empty)
- `REDIS_DB` (default: `0`)

## Available endpoints

| Method | Path | Description |
| --- | --- | --- |
| `GET` | `/health` | Returns HTTP 200 when the application process is alive, independent of dependency state. |
| `GET` | `/ready` | Returns HTTP 200 only when PostgreSQL and Redis are reachable; otherwise returns HTTP 503 with dependency statuses. |
| `POST` | `/api/v1/tenants` | Registers a tenant and returns its initial API key once. |
| `GET` | `/api/v1/me` | Returns the authenticated tenant. |
| `POST` / `GET` | `/api/v1/api-keys` | Creates or lists the authenticated tenant's API keys. |
| `DELETE` | `/api/v1/api-keys/{id}` | Revokes one of the authenticated tenant's API keys. |
| `POST` / `GET` | `/api/v1/endpoints` | Creates or lists the authenticated tenant's webhook endpoints. |
| `GET` / `PATCH` / `DELETE` | `/api/v1/endpoints/{id}` | Reads, updates, or disables an authenticated tenant's endpoint. |

Example:

```sh
curl http://localhost:8080/health
# {"status":"ok"}

curl http://localhost:8080/ready
# {"status":"ready","dependencies":{"postgres":"ok","redis":"ok"}}
```

## Tenant authentication

Register a tenant to receive an initial API key:

```sh
curl -X POST http://localhost:8080/api/v1/tenants \
  -H 'Content-Type: application/json' \
  -d '{"name":"Example Company"}'
```

Protected endpoints require `Authorization: Bearer hr_live_…`. Keys use 32 bytes of `crypto/rand` entropy and are SHA-256 hashed before storage. The raw key is shown only in its creation response; list responses contain only safe metadata. All key list and revoke operations are scoped to the verified tenant, and revoked keys stop authenticating immediately.

## Webhook endpoints

Endpoint routes require the same Bearer authentication and are always scoped to the authenticated tenant. Create an endpoint with:

```sh
curl -X POST http://localhost:8080/api/v1/endpoints \
  -H 'Authorization: Bearer hr_live_…' \
  -H 'Content-Type: application/json' \
  -d '{"url":"https://example.com/webhooks","description":"Production webhook"}'
```

Endpoints accept absolute `http` or `https` URLs only. URLs with credentials, fragments, unsupported schemes, malformed hosts, or excessive lengths are rejected. This validation does not perform DNS resolution or provide complete SSRF protection; private-network and redirect defenses are intentionally deferred to a later security milestone. Deleting an endpoint soft-disables it and returns 404 when it is already disabled or belongs to another tenant.

## Troubleshooting

- If startup reports that PostgreSQL is unavailable, run `docker compose ps`, then inspect `docker compose logs postgres`. Confirm that `DATABASE_URL` matches `POSTGRES_DB`, `POSTGRES_USER`, `POSTGRES_PASSWORD`, and `POSTGRES_PORT`.
- If startup reports that Redis is unavailable, inspect `docker compose logs redis` and confirm that `REDIS_ADDR` matches `REDIS_PORT`. The supplied Redis container does not require a password.
- If host ports are already occupied, change `POSTGRES_PORT` or `REDIS_PORT` in `.env`, update `DATABASE_URL` or `REDIS_ADDR` to match, and restart the infrastructure.
