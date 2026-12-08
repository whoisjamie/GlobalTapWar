# Business Logic

## Core Loop

1. The scheduler creates global wars.
2. A player opens the Mini App lobby.
3. The player joins a scheduled war before its start time.
4. The API creates or reuses a per-user war session.
5. During the active tap window, the web app sends tap batches.
6. The API validates each batch and accumulates server-side taps.
7. The client submits once after the war window.
8. The API finalizes the server-owned tap total, writes the result, updates leaderboards, and grants XP.

The client tap count is only visual feedback. Final score always comes from server-side session state.

## War Timing

Global wars are scheduled by the API scheduler and cached in Redis.

Important rules:
- A user may join only before `starts_at`.
- A user may tap only inside the active window.
- A user may submit during the active window or submit grace period.
- Duplicate submissions are rejected.

V1 tap window length and anti-cheat thresholds live in `services/api/internal/domain`.

## Entry Types

Each user can enter a war using one of three entry types:

| Type | Meaning |
| --- | --- |
| `free` | Daily free entry, controlled by Redis daily key. |
| `paid` | One purchased ticket credit is consumed. |
| `pass` | Active 24 hour pass allows joining without consuming credit. |

Daily free entry keys are UTC date based. Product grants and pass expiry are stored in Postgres.

## Server-Verified Scoring

`POST /api/war/join` returns a `session_id`.

The frontend sends batches to:

```text
POST /api/war/taps/batch
```

Each batch includes:
- `war_id`
- `session_id`
- `seq`
- `tap_delta`
- `client_elapsed_ms`

The Redis Lua validator checks:
- Session exists.
- Session belongs to the authenticated user and war.
- Session is not finalized.
- Sequence increases by exactly one.
- Client elapsed time is monotonic.
- Tap deltas are positive and within threshold.

The API stores:
- `tap_total`
- `last_seq`
- `last_client_elapsed_ms`
- `suspicious_score`

`POST /api/war/submit` ignores client `taps` and finalizes the server session total.

## Anti-Abuse

Hard-banned users cannot join or submit.

Shadow-banned users can still interact, but their results are not valid for leaderboards. This avoids giving immediate feedback to suspicious clients.

Suspicion comes from:
- Excessive tap batch deltas.
- Final score above maximum possible taps.
- Other future anomaly signals.

High suspicion can trigger a time-limited shadow ban.

## Payments And Monetization

Product catalog is stored in `product_catalog`.

Seeded V1 products:

| SKU | Price | Grant |
| --- | ---: | --- |
| `ticket_1` | 5 XTR | 1 paid entry credit |
| `pass_24h` | 25 XTR | `pass_24h` entitlement for 24 hours |
| `cosmetic_neon_pack` | 50 XTR | permanent cosmetic entitlement |

Payment flow:
1. Web calls `POST /api/payment/invoice` with `sku`.
2. API validates the SKU and asks the bot service to create a Telegram invoice URL.
3. Telegram sends `successful_payment` to the bot.
4. Bot forwards the payment to `POST /api/internal/payments/telegram-success`.
5. API records the payment idempotently.
6. API grants credits, passes, or cosmetics exactly once.

Idempotency key:
- `provider = telegram_stars`
- `provider_charge_id = telegram_payment_charge_id` when available, otherwise provider charge ID.

## Seasons And Rewards

V1 stores seasons in `seasons` and user progression in `user_reward_state`.

Current progression:
- Valid result grants XP equal to taps, minimum 1 XP.
- Rank tier is derived from XP.
- Streak fields are present for daily reward expansion.

Tier thresholds:

| Tier | XP |
| --- | ---: |
| Bronze | 0 |
| Silver | 250 |
| Gold | 800 |
| Platinum | 2,000 |
| Diamond | 5,000 |
| Mythic | 10,000 |

Season cadence is weekly UTC.

## Group War Overlays

Groups do not create separate war lifecycles in V1.

Instead:
1. Bot registers a Telegram group with the API.
2. Bot creates a Mini App button with `group_chat_id` and signed `group_token`.
3. Player joins the same global war.
4. Session is attached to the group.
5. Final valid score writes to both global and group leaderboards.

Group tokens are HMACs over Telegram chat ID using the internal secret.

## Admin Business Rules

Admin actions require both:
- Valid Telegram Mini App auth.
- Telegram ID in `ADMIN_TELEGRAM_IDS`.

Admin can:
- View overview and analytics.
- Enable/disable products.
- View payments.
- Search users.
- Hard ban, shadow ban, or clear moderation state.
- Create/update seasons.
- View group registrations.
- View audit logs.

All write actions should create audit log records.
