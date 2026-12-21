# HookRelay

HookRelay is a production-oriented, multi-tenant webhook delivery platform. This initial milestone provides a small Go HTTP service foundation with configuration, health checks, structured logging, and graceful shutdown.

## Prerequisites

- Go 1.27 or later
- GNU Make (or a compatible `make` command)

## Installation

```sh
git clone <repository-url>
cd hookrelay
go mod download
```

Copy `.env.example` to `.env` if you use an environment loader. The application itself reads environment variables from the process environment.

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

## Available endpoints

| Method | Path | Description |
| --- | --- | --- |
| `GET` | `/health` | Reports that the application process is alive. |
| `GET` | `/ready` | Reports that the application is ready to receive traffic. Dependency checks will be added later. |

Example:

```sh
curl http://localhost:8080/health
# {"status":"ok"}
```
