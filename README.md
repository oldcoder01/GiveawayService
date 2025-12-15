# Giveaway Service (Go + GraphQL + Postgres + Redis)

A small, production-minded backend project modeled after a commerce “tools” roadmap (Give/Notify-style):

- **Go** API server (GraphQL)
- **Postgres** persistence + migrations
- **Redis** rate limiting + stats caching
- **Redis-backed notification queue** + Go worker

---

## Architecture

```
Client ──HTTP──> API (Go / GraphQL)
                  │
                  ├─ Postgres: stores, giveaways, entries, winners, notifications
                  │
                  ├─ Redis: rate limit + stats cache
                  │
                  └─ Redis List (notify_jobs) ──> Worker (Go) ──> Postgres notifications
```

---

## Quickstart

### Requirements
- Docker Desktop (with Docker Compose)

### Start everything (Windows / macOS / Linux)
From the repo root:

```bash
docker compose up --build
```

This starts:
- `postgres` (port **5432**)
- `redis` (port **6379**)
- `migrate` (runs migrations once, then exits)
- `api` (port **8080**)
- `worker`

### Open GraphiQL + GraphQL endpoint
- GraphiQL UI + GraphQL endpoint: http://localhost:8080/graphql  
  - **GET** shows GraphiQL
  - **POST** executes GraphQL requests

### Health
- http://localhost:8080/healthz

### Stop everything + wipe volumes
```bash
docker compose down -v
```

### View logs
```bash
docker compose logs -f --tail=200
```

---

## Migrations

Migrations are run automatically by the `migrate` service during `docker compose up`.

To run them manually (re-run after deleting volumes, or after adding a new migration):

```bash
docker compose run --rm migrate
```

---

## Environment variables

### API
- `DATABASE_URL` **(required)**
- `REDIS_URL` **(required)**
- `HTTP_ADDR` (default `:8080`)
- `ADMIN_TOKEN` (default `dev-admin-token`)
- `RATE_LIMIT_PER_MIN` (default `10`)
- `STATS_CACHE_TTL_SECONDS` (default `15`)

### Worker
- `DATABASE_URL` **(required)**
- `REDIS_URL` **(required)**

> In docker-compose, these are already wired up for local dev.

---

## Example GraphQL operations

### Create a store
```graphql
mutation {
  createStore(name: "My Store") {
    id
    name
    createdAt
  }
}
```

### Create a giveaway
Timestamps are RFC3339.

```graphql
mutation {
  createGiveaway(
    storeId: "STORE_UUID"
    title: "Winter Promo"
    startsAt: "2025-12-15T00:00:00Z"
    endsAt: "2025-12-31T00:00:00Z"
  ) {
    id
    title
    startsAt
    endsAt
  }
}
```

### Enter a giveaway
`ip` is optional. If omitted, the API will attempt to infer it from:
1) `X-Forwarded-For` (first IP)
2) `RemoteAddr`
3) fallback to `0.0.0.0`

```graphql
mutation {
  enterGiveaway(
    giveawayId: "GIVEAWAY_UUID"
    email: "test@example.com"
    ip: "203.0.113.10"
  ) {
    id
    email
    ip
    createdAt
  }
}
```

Expected behaviors:
- If you enter twice with the same email for the same giveaway, the API returns a deterministic response (same entry).
- If you exceed the per-minute IP limit, you’ll get a “rate limited” GraphQL error.

### Stats (cached in Redis)
```graphql
query {
  giveawayStats(giveawayId: "GIVEAWAY_UUID") {
    entriesCount
    hasWinner
    winnerEmail
  }
}
```

### Draw winner (admin)
Send header:
- `X-Admin-Token: dev-admin-token`

```graphql
mutation {
  drawWinner(giveawayId: "GIVEAWAY_UUID") {
    giveawayId
    entryId
    email
    pickedAt
  }
}
```

When a winner is drawn, the API enqueues a job in Redis (`notify_jobs`).
The worker consumes the queue and logs a fake “send” plus inserts a `notifications` row.

---

## Tests

### Integration tests (recommended)
1) Start the stack:
```bash
docker compose up --build
```

2) Run tests:
```bash
go test -tags=integration ./... -count=1
```

Environment overrides (optional):
- `API_BASE_URL` (default `http://localhost:8080`)
- `ADMIN_TOKEN` (default `dev-admin-token`)

> If you use VS Code and see build-tag warnings, set `go.toolsEnvVars` with `GOFLAGS=-tags=integration`.

---

## Design notes (what this is demonstrating)

- **Correctness:** Postgres unique constraints enforce one entry per giveaway per email, and winner selection is idempotent per giveaway.
- **Operational safety:** Rate limiting and caching are explicit and easy to tune via env vars.
- **Simple reliability:** Blocking queue with `BRPOP`, durable DB record of notifications.
- **Interview-friendly:** Clear schema, migrations, Docker compose, readable code paths, integration tests verifying uniqueness, auth, idempotency, and throttling.

![GraphiQL demo](docs/graphiql.png)
![Integration tests](docs/tests.png)
