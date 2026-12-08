#!/bin/bash
# scripts/setup_bot.sh
# Helper script to set up Telegram Webhook

# Load from .env if present
if [ -f .env ]; then
  export $(cat .env | xargs)
fi

echo "--- Global Tap War Bot Setup ---"

# Prompt for values if not set
if [ -z "$BOT_TOKEN" ]; then
    read -p "Enter BOT_TOKEN: " BOT_TOKEN
fi

if [ -z "$WEBAPP_URL" ]; then
    read -p "Enter WEBAPP_URL (e.g. https://your-domain.com): " WEBAPP_URL
fi

# Default secret if not set
if [ -z "$TELEGRAM_SECRET_TOKEN" ]; then
    echo "Generating random secret token..."
    TELEGRAM_SECRET_TOKEN=$(openssl rand -hex 32)
    echo "Generated SECRET: $TELEGRAM_SECRET_TOKEN"
    echo "IMPORTANT: Add TELEGRAM_SECRET_TOKEN=$TELEGRAM_SECRET_TOKEN to your .env file!"
fi

WEBHOOK_URL="${WEBAPP_URL}/bot/webhook"

echo ""
echo "Setting webhook to: $WEBHOOK_URL"
echo "Using Secret Token: [HIDDEN]"

curl -sS -X POST "https://api.telegram.org/bot${BOT_TOKEN}/setWebhook" \
  -d "url=${WEBHOOK_URL}" \
  -d "secret_token=${TELEGRAM_SECRET_TOKEN}" \
  -d "drop_pending_updates=true"

echo ""
echo ""
echo "--- Verifying Webhook Info ---"
curl -sS "https://api.telegram.org/bot${BOT_TOKEN}/getWebhookInfo"

echo ""
echo "Done."
