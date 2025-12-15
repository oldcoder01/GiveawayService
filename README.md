# Giveaway Service (Go + GraphQL + Postgres + Redis)

A small, production-minded backend project that matches a commerce/tools roadmap (Give/Notify-style):
- Go API server (GraphQL)
- Postgres persistence + migrations
- Redis rate limiting + stats caching
- Redis-backed notification queue + worker

## Quickstart

Requirements:
- Docker + Docker Compose

Start everything:
```bash
make up
```

Then open GraphiQL:
- http://localhost:8080/graphql

Health:
- http://localhost:8080/healthz

Stop + wipe volumes:
```bash
make down
```

## Environment variables

API:
- `DATABASE_URL` (required)
- `REDIS_URL` (required)
- `HTTP_ADDR` (default `:8080`)
- `ADMIN_TOKEN` (default `dev-admin-token`)
- `RATE_LIMIT_PER_MIN` (default `10`)
- `STATS_CACHE_TTL_SECONDS` (default `15`)

Worker:
- `DATABASE_URL` (required)
- `REDIS_URL` (required)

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
Use RFC3339 timestamps.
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
`ip` is optional (if omitted, server uses remote IP / X-Forwarded-For).
```graphql
mutation {
  enterGiveaway(giveawayId: "GIVEAWAY_UUID", email: "test@example.com", ip: "203.0.113.10") {
    id
    email
    createdAt
  }
}
```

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
    email
    pickedAt
  }
}
```

When a winner is drawn, the API enqueues a job in Redis (`notify_jobs`).
The worker consumes the queue and logs a fake “send” plus inserts a `notifications` row.

## Design notes (what this is demonstrating)

- **Correctness:** unique constraints enforce one entry per giveaway per email, and winner selection is idempotent per giveaway.
- **Operational safety:** rate limiting and caching are explicit and easy to tune via env vars.
- **Simple reliability:** blocking queue with BRPOP, durable DB record of notifications.
- **Interview-friendly:** clear schema, migrations, Docker compose, readable code paths.
