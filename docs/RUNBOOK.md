# Runbook

## Database Migrations

We use [tern](https://github.com/jackc/tern) for PostgreSQL migrations, wrapped in a custom shell script to handle versioning.

### Configuration
Migrations are located in `db/migrations`.
Config is in `db/tern.conf`.

### Running Migrations (Local)

**Apply all migrations:**
```bash
make migrate
```

**Check status:**
```bash
make migrate-status
```

**Rollback One Version:**
```bash
make migrate-down
```
*Note: This rolls back exactly one migration version (e.g., 2 -> 1, or 1 -> 0).*

### Accessing Database

To open a `psql` shell in the database container:
```bash
make dbshell
```

### Running on VPS

1. SSH into the server.
2. Navigate to the project directory/run git pull.
3. Run `make migrate`.

## Environment Variables

Ensure `.env` contains valid `DATABASE_URL` and `POSTGRES_*` vars matching the URL.

Required production secrets:
- `BOT_TOKEN`: Telegram bot token.
- `TELEGRAM_SECRET_TOKEN`: Telegram webhook secret, also accepted as internal fallback.
- `INTERNAL_API_SECRET`: preferred API/bot internal service secret.
- `ADMIN_TELEGRAM_IDS`: comma-separated Telegram user IDs allowed into `/admin`.
- `WEBAPP_URL`: public HTTPS URL used by Telegram WebApp buttons.

## Production Deploy Checklist

1. Generate long random values for `TELEGRAM_SECRET_TOKEN` and `INTERNAL_API_SECRET`.
2. Set `ADMIN_TELEGRAM_IDS` to only trusted Telegram user IDs.
3. Run `make migrate` before starting new app containers.
4. Run `go test ./...` in `services/api` and `services/bot`.
5. Run `npm audit --omit=dev` and `npm run build` in `apps/web`.
6. Validate compose config with `docker compose --env-file .env -f infra/docker-compose.yml config`.
7. Register the Telegram webhook with `scripts/setup_bot.sh`.
8. Confirm `/api/health`, `/bot/health`, lobby load, join, tap, submit, leaderboard, shop invoice creation, and admin overview.
9. Confirm `/admin` can load products, payments, users, groups, seasons, metrics, and audit logs.
10. Configure VPS backups for Postgres volume and Redis persistence volume.

## Operational Notes

- Scores are server-owned. Clients send bounded tap batches to `/api/war/taps/batch`; `/api/war/submit` finalizes the stored session score.
- Telegram payments are idempotent by `telegram_payment_charge_id`; repeated webhooks should not double-grant products.
- Product prices live in `product_catalog` and can be managed through admin APIs.
- Group wars are overlays on global wars. The bot registers groups and appends signed group launch params to the WebApp URL.
- The web container must use `API_PROXY_TARGET=http://api:8080`; local dev may use `http://localhost:8080`.

## Admin Verification

Use a real admin Telegram account:

1. Open the Mini App.
2. Confirm `/admin` loads overview metrics.
3. Toggle a non-critical product off and back on.
4. Create the next weekly UTC season.
5. Search for your own user ID.
6. Check that audit logs contain the product and season actions.

Do not test hard bans on a production admin account unless you have another admin available to clear the state.

## Backup And Restore

Minimum production backup policy:

- Nightly Postgres dump.
- Retain at least 7 daily backups and 4 weekly backups.
- Store a copy outside the VPS.
- Test restore before launch and after migration changes.

Example backup command inside a trusted maintenance shell:

```bash
docker compose -f infra/docker-compose.yml exec postgres \
  pg_dump -U "$POSTGRES_USER" "$POSTGRES_DB" > "backup-$(date -u +%Y%m%dT%H%M%SZ).sql"
```

Redis contains live war state and can be rebuilt for future wars, but losing it during an active war can affect live scoring. Avoid Redis restarts during active windows.

## Rollback Notes

- Stop traffic at Nginx or maintenance page first.
- Keep Postgres backup before any migration rollback.
- `make migrate-down` rolls back one migration version.
- Application rollback should use a matching schema version.
- Payment and entitlement rows should not be deleted manually; correct them with explicit audited operations.
