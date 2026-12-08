# Global Tap War Documentation

This folder is the operating manual for Global Tap War. Read it in this order when onboarding or preparing a release:

1. [Project Guide](PROJECT_GUIDE.md): architecture, services, data flow, and local development.
2. [Business Logic](BUSINESS_LOGIC.md): game rules, scoring, monetization, seasons, groups, and anti-abuse.
3. [API Reference](API_REFERENCE.md): public, authenticated, internal, and admin endpoint contracts.
4. [Admin Guide](ADMIN_GUIDE.md): admin dashboard/API usage, moderation, catalog, seasons, and audits.
5. [Runbook](RUNBOOK.md): migrations, deployment, operations, and recovery tasks.
6. [Redis Keys](REDIS_KEYS.md): runtime cache model and key ownership.

## Production V1 Scope

Global Tap War V1 is a Telegram Mini App game backed by a Go API, Go bot, Next.js web app, PostgreSQL, Redis, Docker Compose, and Nginx.

V1 includes:
- Scheduled global tap wars.
- Server-owned war sessions and tap batch validation.
- Final results derived from server-accumulated taps.
- Telegram Stars products for tickets, 24 hour passes, and cosmetics.
- Idempotent payment grant handling.
- XP, rank tiers, profile stats, and season storage.
- Telegram group overlays on the global leaderboard.
- Protected admin dashboard and APIs for products, payments, users, bans, groups, seasons, metrics, and audit logs.

## Source Of Truth

- Persistent business state is PostgreSQL.
- Fast live-game state is Redis.
- Client tap totals are UI-only and are never trusted for final scoring.
- Telegram Mini App `initData` is the user authentication primitive.
- `INTERNAL_API_SECRET` is the bot/API internal trust boundary.
