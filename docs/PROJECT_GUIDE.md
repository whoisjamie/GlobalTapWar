# Project Guide

## Product Summary

Global Tap War is a Telegram Mini App arcade game. Players join scheduled global wars, tap during a short active window, and compete for rank on global and group overlay leaderboards. Monetization uses Telegram Stars for extra tickets, time-limited passes, and cosmetic entitlements.

There are no cash prizes or payouts in V1.

## Repository Layout

```text
apps/web            Next.js Telegram Mini App frontend
services/api        Go HTTP API for game, auth, payments, admin
services/bot        Go Telegram bot and payment bridge
db/migrations       PostgreSQL schema migrations
infra               Docker Compose and Nginx config
docs                Product and operations documentation
```

## Runtime Services

### Web

Path: `apps/web`

The web app renders the Telegram Mini App. It:
- Reads Telegram `initData` from `window.Telegram.WebApp`.
- Sends `X-Telegram-Init-Data` and `Authorization: tma ...` to API routes.
- Uses `/api/*` paths, which Next.js rewrites to the Go API.
- Shows lobby, war, results, leaderboard, profile, shop, debug, and admin pages.

Important env:
- `API_PROXY_TARGET`: server-side target for Next rewrites. Local default is `http://localhost:8080`; Docker Compose sets it to `http://api:8080`.

### API

Path: `services/api`

The API owns:
- Telegram Mini App authentication.
- War scheduling reads and joins.
- Server-side tap batch ingestion.
- Result finalization and leaderboard writes.
- Product catalog and payment invoice creation.
- Internal bot callbacks for payments and group registration.
- Admin dashboard APIs.

### Bot

Path: `services/bot`

The bot owns:
- Telegram webhook handling.
- Mini App launch buttons.
- Group registration.
- Telegram invoice link creation.
- Successful-payment forwarding to the API.

### Postgres

Postgres is the durable state store:
- Users, entitlements, wars, entries, results.
- Product catalog and payments.
- Seasons, group registrations, group entries.
- War sessions and admin audit logs.

### Redis

Redis is the fast runtime store:
- Current/next war pointers.
- War metadata.
- Live leaderboards.
- Join and submit idempotency keys.
- War session tap counters.
- Rate-limit counters.

## Local Development

Copy the example environment:

```bash
cp .env.example .env
```

Start the Docker stack:

```bash
make up
```

Run migrations:

```bash
make migrate
```

Run checks:

```bash
cd services/api && go test ./...
cd ../bot && go test ./...
cd ../../apps/web && npm run lint && npm run build
```

## Local Web Without Docker

From `apps/web`:

```bash
npm run dev -- --hostname 127.0.0.1 --port 3000
```

This expects the API at `http://localhost:8080` unless `API_PROXY_TARGET` is set.

## Authentication Model

The web app authenticates users by sending Telegram Mini App init data. The API verifies the signature using `BOT_TOKEN`, upserts the user, and stores internal user information in the request context.

Admin access is separate from ordinary auth:
- The user must have valid Telegram auth.
- Their Telegram user ID must be listed in `ADMIN_TELEGRAM_IDS`.

Internal bot/API endpoints require `X-Internal-Secret` or Telegram webhook secret headers. Production should set `INTERNAL_API_SECRET` explicitly.

## Deployment Model

V1 targets a single hardened VPS with Docker Compose:
- Nginx exposes HTTP routes.
- Web, API, bot, Postgres, Redis, and migration containers run on the same private compose network.
- Postgres and Redis data are persisted in Docker volumes.

See [Runbook](RUNBOOK.md) for deployment and recovery details.
