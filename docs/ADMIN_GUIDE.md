# Admin Guide

## Access

Admin access requires two things:

1. Valid Telegram Mini App authentication.
2. The Telegram user ID listed in `ADMIN_TELEGRAM_IDS`.

For local testing:
1. Set `ADMIN_TELEGRAM_IDS` in `.env`.
2. Open `/debug`.
3. Paste valid Telegram Mini App `initData`.
4. Open `/admin`.

## Dashboard Sections

### Overview

Shows high-level platform health:
- Users.
- Revenue in XTR.
- Paid orders.
- Groups.
- Valid results.
- War counts.
- Shadow bans.

### Analytics

Shows the last 14 days of:
- New users.
- Results.
- Payments.
- Telegram Stars revenue.

Also shows revenue by SKU and top wars by participation.

### Catalog

Admins can enable or disable products from the dashboard.

Products are stored in `product_catalog`. The seeded V1 SKUs are:
- `ticket_1`
- `pass_24h`
- `cosmetic_neon_pack`

Changing price or grant behavior should be done carefully because the bot invoice and payment grant logic both validate against the catalog.

### Users

Admins can search by:
- Username.
- Telegram user ID.
- Internal user ID.

Actions:
- `Shadow 7d`: lets the user continue playing but invalidates leaderboard results.
- `Ban`: blocks joins and submissions.
- `Clear`: removes hard and shadow ban state.

Use hard bans for clear abuse or operational safety. Use shadow bans for suspicious automation where immediate feedback would help attackers tune behavior.

### Seasons

Admins can create the next weekly UTC season from the dashboard. The API also supports explicit season upserts through `POST /api/admin/seasons`.

Season state is currently used for admin configuration and future reward expansion. User XP already exists in `user_reward_state`.

### Groups

Shows groups registered by the bot and distinct users who have played through group overlays.

Group wars are not separate private matches in V1. They are filtered leaderboards over the global war.

### Payments

Shows recent Telegram Stars payments. Payments are idempotent and should never double-grant products when Telegram retries.

### Audit Logs

Admin write operations insert audit records. Use these to answer:
- Who changed a product?
- Who moderated a user?
- Who created or changed a season?

## Incident Playbooks

### Product Price Mistake

1. Disable the product in `/admin`.
2. Confirm no new invoices can be created for the SKU.
3. Review recent payments.
4. Correct the product with admin API if needed.
5. Re-enable when verified.

### Suspected Tap Automation

1. Search the user in `/admin`.
2. Review suspicion score, total wars, and total taps.
3. Apply a 7 day shadow ban.
4. Check related wars in metrics.
5. Hard ban only when abuse is confirmed.

### Payment Grant Complaint

1. Search payments by recent time/order in `/admin`.
2. Confirm SKU and amount.
3. Check the user's credits/entitlements in profile data.
4. If Telegram did not send a successful payment, do not grant manually without external proof.

## Safety Rules

- Never add real secrets to docs, commits, or screenshots.
- Never manually mutate user credits in production without an audit trail.
- Keep `ADMIN_TELEGRAM_IDS` short and reviewed.
- Rotate `INTERNAL_API_SECRET` after suspected leakage.
