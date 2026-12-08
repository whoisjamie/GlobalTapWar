# API Reference

All API routes are rooted at `/api`.

## Response Conventions

Most success responses are JSON objects with route-specific fields and often include `ok: true`.

Error responses use:

```json
{
  "error": "machine_code",
  "message": "Human readable message."
}
```

Some legacy/internal failures may still use `http.Error`; frontend code normalizes non-JSON proxy failures into a user-friendly message.

## Authentication

Protected routes accept Telegram Mini App init data in either:

```text
X-Telegram-Init-Data: <initData>
Authorization: tma <initData>
```

Optional auth routes accept the same headers but do not require them.

Internal routes require:

```text
X-Internal-Secret: <INTERNAL_API_SECRET>
```

Admin routes require valid Telegram auth plus `ADMIN_TELEGRAM_IDS`.

## Health

### `GET /api/health`

Returns API liveness.

### `GET /api/version`

Returns API version.

## War

### `GET /api/war/current`

Auth: public.

Returns server time, current war, and next war:

```json
{
  "server_time": "2026-06-12T00:00:00Z",
  "current_war": {
    "war_id": 123,
    "type": "global",
    "status": "scheduled",
    "starts_at": "2026-06-12T00:10:00Z",
    "ends_at": "2026-06-12T00:10:05Z"
  },
  "next_war": null
}
```

### `POST /api/war/join`

Auth: protected.

Request:

```json
{
  "war_id": 123,
  "group_chat_id": -1001234567890,
  "group_token": "optional_signed_token"
}
```

Response:

```json
{
  "ok": true,
  "war_id": 123,
  "entry_type": "free",
  "session_id": "session_token",
  "server_time": "2026-06-12T00:00:00Z",
  "credits": 0,
  "has_pass": false,
  "group_id": 10,
  "message": "joined"
}
```

Common errors:
- `war_not_joinable`
- `daily_limit_reached`
- `invalid_group_token`
- `banned`
- `rate_limit`

### `POST /api/war/taps/batch`

Auth: protected.

Request:

```json
{
  "war_id": 123,
  "session_id": "session_token",
  "seq": 1,
  "tap_delta": 17,
  "client_elapsed_ms": 900
}
```

Response:

```json
{
  "ok": true,
  "tap_total": 17,
  "seq": 1,
  "suspicious_delta": 0
}
```

### `POST /api/war/submit`

Auth: protected.

Request:

```json
{
  "war_id": 123,
  "session_id": "session_token"
}
```

Response:

```json
{
  "ok": true,
  "war_id": 123,
  "session_id": "session_token",
  "taps": 82,
  "rank": 4,
  "percentile": 96.4,
  "valid": true,
  "message": "submitted"
}
```

### `GET /api/war/{id}/leaderboard`

Auth: optional.

Query:
- `limit`: 1 to 100, default 50.
- `group_id`: optional group overlay leaderboard ID.

Response:

```json
{
  "war_id": 123,
  "total_players": 10,
  "items": [
    { "rank": 1, "user_id": "42", "taps": 99 }
  ],
  "me": null
}
```

## User

### `GET /api/user/me`

Auth: protected.

Returns user identity, real stats, active entitlements, credits, and recent results.

## Shop And Payments

### `GET /api/shop/products`

Auth: public.

Returns active product catalog entries.

### `POST /api/payment/invoice`

Auth: protected.

Request:

```json
{
  "sku": "ticket_1"
}
```

Response:

```json
{
  "url": "https://t.me/$..."
}
```

## Internal Bot/API

### `POST /api/internal/entitlements/add`

Auth: internal secret.

Adds paid attempt credits to a user. Prefer the product/payment flow for real purchases.

### `POST /api/internal/payments/telegram-success`

Auth: internal secret.

Records a successful Telegram Stars payment and grants the product exactly once.

### `POST /api/internal/groups/register`

Auth: internal secret.

Registers or refreshes a Telegram group and returns a signed group launch token.

## Admin

All admin endpoints require protected Telegram auth and allowlist membership.

### `GET /api/admin/overview`

Returns aggregate counts and recent payments.

### `GET /api/admin/products`

Returns all products, active and inactive.

### `POST /api/admin/products`

Upserts a product.

### `GET /api/admin/payments`

Query:
- `limit`: default 50, max 100 in repository layer.

Returns recent payment summaries.

### `GET /api/admin/users`

Query:
- `q`: optional username, Telegram ID, or internal ID.
- `limit`: default 50.

Returns user moderation and activity summaries.

### `POST /api/admin/users/moderation`

Request:

```json
{
  "user_id": 42,
  "is_banned": false,
  "is_shadow_banned": true,
  "reason": "admin_shadow_ban",
  "shadow_ban_hours": 168
}
```

Hard bans block joins/submits. Shadow bans invalidate results without blocking UI flows.

### `GET /api/admin/groups`

Returns registered Telegram groups and overlay member counts.

### `GET /api/admin/seasons`

Returns recent seasons.

### `POST /api/admin/seasons`

Creates or updates a season. Include `id` to update.

```json
{
  "name": "Week of 2026-06-15",
  "starts_at": "2026-06-15T00:00:00Z",
  "ends_at": "2026-06-22T00:00:00Z",
  "status": "scheduled"
}
```

### `GET /api/admin/metrics`

Returns daily, product SKU, and top-war metrics for the admin dashboard.

### `GET /api/admin/audit-logs`

Returns recent admin audit records.
