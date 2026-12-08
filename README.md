# Global Tap War

Global Tap War is a Telegram Mini App and bot for timed tapping competitions. Players compete for leaderboard positions and titles, with optional purchases through Telegram Stars.

The application includes:
- Server-verified tap sessions and batch scoring.
- Telegram Stars product catalog for tickets, 24h passes, and cosmetics.
- Idempotent payment processing through the bot/API internal channel.
- Weekly-season-ready rewards, XP, profile stats, and rank tiers.
- Telegram group leaderboard overlays on global wars.
- Built-in admin dashboard and APIs for products, payments, users, bans, groups, seasons, metrics, and audit logs.

## Documentation

Start here:

- [Project Guide](docs/PROJECT_GUIDE.md): architecture, services, data flow, and local development.
- [Business Logic](docs/BUSINESS_LOGIC.md): gameplay, scoring, payments, seasons, groups, and anti-abuse.
- [API Reference](docs/API_REFERENCE.md): endpoint contracts and auth requirements.
- [Admin Guide](docs/ADMIN_GUIDE.md): moderation, catalog, seasons, metrics, and audit logs.
- [Runbook](docs/RUNBOOK.md): migrations, deployment, backups, and operational checks.
- [Redis Keys](docs/REDIS_KEYS.md): cache/runtime key ownership.

## Architecture
- **Web App**: Next.js (Server Side Rendering / Static Generation) running as a Telegram Mini App.
- **Bot**: Go service handling Telegram Updates via Webhook.
- **API**: Go service for handling game logic, user authentication, and payments.
- **Database**: PostgreSQL for persistent data.
- **Cache**: Redis for high-speed state management (game windows, tapping).
- **Reverse Proxy**: Nginx routing requests to appropriate services.

## Directory Structure
```
/apps
  /web          # Next.js frontend
/services
  /api          # Go API service
  /bot          # Go Telegram Bot service
/infra          # Infrastructure config (Docker, Nginx)
/db
  /migrations   # SQL migrations
/docs           # Documentation
```

## Running Locally

### Prerequisites
- Docker & Docker Compose
- Make

### Quick Start
1. Copy `.env.example` to `.env`:
   ```bash
   cp .env.example .env
   ```
   Fill in the required values (BOT_TOKEN, etc.).

   For local admin access, set `ADMIN_TELEGRAM_IDS` to your Telegram user ID and paste valid Mini App `initData` into `/debug`.

2. Start the environment:
   ```bash
   make up
   ```
   This starts all services in the background.

3. Logs:
   ```bash
   make logs
   ```

4. Stop:
   ```bash
   make down
   ```

### Ports
- **Web**: http://localhost:3000 (Mapped via Nginx at http://localhost/)
- **API**: http://localhost:8080 (Mapped via Nginx at http://localhost/api)
- **Bot**: http://localhost:8081 (Mapped via Nginx at http://localhost/bot)

## Development
- **Web**: Edit `apps/web`.
- **API**: Edit `services/api`.
- **Bot**: Edit `services/bot`.

Restart specific services after changes (if not using watch mode):
```bash
make api
make bot
make web
```
