package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// Config holds the configuration for the bot
type Config struct {
	BotToken    string
	Port        string
	WebAppURL   string
	APIBaseURL  string
	Environment string
	SecretToken string
}

// Global cache for current war ID
var (
	currentWarID      int64
	currentWarIDMutex sync.RWMutex
	lastWarUpdate     time.Time
	// Shared client with strict timeout
	httpClient = &http.Client{Timeout: 2 * time.Second}
)

func main() {
	// Load Configuration
	cfg := loadConfig()

	// Production Safety Check
	if cfg.Environment == "production" && !strings.HasPrefix(cfg.WebAppURL, "https://") {
		log.Printf("WARNING: WEBAPP_URL is not HTTPS in production: %q", cfg.WebAppURL)
	}

	// Initialize Bot
	bot, err := tgbotapi.NewBotAPI(cfg.BotToken)
	if err != nil {
		log.Fatalf("Failed to create bot: %v", err)
	}

	bot.Debug = cfg.Environment == "development"
	log.Printf("Authorized on account %s", bot.Self.UserName)

	// HTTP Server for Webhooks and Health
	http.HandleFunc("/bot/health", handleHealth)
	http.HandleFunc("/bot/webhook", func(w http.ResponseWriter, r *http.Request) {
		handleWebhook(w, r, bot, cfg)
	})

	// Invoice Generation Endpoint (Internal)
	http.HandleFunc("/bot/invoice", func(w http.ResponseWriter, r *http.Request) {
		handleGenerateInvoice(w, r, bot, cfg)
	})

	log.Printf("Starting server on port %s", cfg.Port)
	if err := http.ListenAndServe(":"+cfg.Port, nil); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

func handleGenerateInvoice(w http.ResponseWriter, r *http.Request, bot *tgbotapi.BotAPI, cfg Config) {
	// Security: Verify Secret Token (Internal Auth)
	// We reuse SecretToken or a new Internal one. Let's use SecretToken for simplicity as established.
	if cfg.SecretToken != "" {
		token := r.Header.Get("X-Telegram-Bot-Api-Secret-Token") // Or X-Internal-Secret?
		// Let's accept either for flexibility if wired differently.
		if token != cfg.SecretToken && r.Header.Get("X-Internal-Secret") != cfg.SecretToken {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
	}

	q := r.URL.Query()
	userID := q.Get("user_id")
	if userID == "" {
		http.Error(w, "Missing user_id", http.StatusBadRequest)
		return
	}
	sku := q.Get("sku")
	if sku == "" {
		sku = "ticket_1"
	}
	title := q.Get("title")
	if title == "" {
		title = "Extra War Ticket"
	}
	description := q.Get("description")
	if description == "" {
		description = "Get one additional Global Tap War entry."
	}
	amount, err := strconv.Atoi(q.Get("amount"))
	if err != nil || amount <= 0 {
		amount = 5
	}

	// Create Invoice Link
	// 1 XTR = 1 Star.
	// Prices are in "amount" of smallest units? For Stars:
	// "price" is amount of stars?
	// Telegram Stars currency is "XTR".
	// Amount: 1 = 1 Star?
	// Let's assume 1 Star for 1 Attempt.

	payload := fmt.Sprintf("user_id:%s:sku:%s", userID, sku)
	providerToken := "" // Empty for Stars!
	currency := "XTR"
	prices := []tgbotapi.LabeledPrice{
		{Label: title, Amount: amount},
	}

	// NewInvoice is for sending a message. We want CreateInvoiceLink.
	// tgbotapi might not have CreateInvoiceLink helper?
	// It does has `CreateInvoiceLinkConfig`.

	// Issue: tgbotapi v5 might not support CreateInvoiceLink directly if it's older?
	// If not, we use `bot.Request`.
	// Let's try `bot.Request` with "createInvoiceLink".

	params := make(tgbotapi.Params)
	params.AddNonEmpty("title", title)
	params.AddNonEmpty("description", description)
	params.AddNonEmpty("payload", payload)
	params.AddNonEmpty("provider_token", providerToken)
	params.AddNonEmpty("currency", currency)
	// Prices need JSON serialization
	pricesBytes, _ := json.Marshal(prices)
	params.AddNonEmpty("prices", string(pricesBytes))

	resp, err := bot.MakeRequest("createInvoiceLink", params)
	if err != nil {
		log.Printf("Failed to create invoice link: %v", err)
		http.Error(w, "Telegram Error", http.StatusInternalServerError)
		return
	}

	// Result is the URL string
	var result string
	json.Unmarshal(resp.Result, &result)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"url": result,
	})
}

func loadConfig() Config {
	return Config{
		BotToken:    os.Getenv("BOT_TOKEN"),
		Port:        getEnv("PORT", "8081"),
		WebAppURL:   strings.TrimSpace(getEnv("WEBAPP_URL", "https://gtw.example.com")),
		APIBaseURL:  strings.TrimSpace(getEnv("API_BASE_URL", "http://api:8080")),
		Environment: getEnv("ENV", "production"),
		SecretToken: os.Getenv("TELEGRAM_SECRET_TOKEN"),
	}
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{"ok": true})
}

func handleWebhook(w http.ResponseWriter, r *http.Request, bot *tgbotapi.BotAPI, cfg Config) {
	// Security: Verify Secret Token
	if cfg.SecretToken != "" {
		token := r.Header.Get("X-Telegram-Bot-Api-Secret-Token")
		if token != cfg.SecretToken {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
	}

	bytes, _ := io.ReadAll(r.Body)
	r.Body.Close()

	var update tgbotapi.Update
	if err := json.Unmarshal(bytes, &update); err != nil {
		log.Printf("Could not decode update: %v", err)
		w.WriteHeader(http.StatusOK)
		return
	}

	// Process update in goroutine to respond quickly
	go processUpdate(update, bot, cfg)

	// Always acknowledge
	w.WriteHeader(http.StatusOK)
}

func processUpdate(update tgbotapi.Update, bot *tgbotapi.BotAPI, cfg Config) {
	// Handle PreCheckoutQuery (Auto-Answer OK)
	if update.PreCheckoutQuery != nil {
		pca := tgbotapi.PreCheckoutConfig{
			PreCheckoutQueryID: update.PreCheckoutQuery.ID,
			OK:                 true, // Always accept for now
		}
		if _, err := bot.Request(pca); err != nil {
			log.Printf("Failed to answer pre_checkout_query: %v", err)
		}
		return
	}

	if update.Message != nil {
		// Handle Successful Payment
		if update.Message.SuccessfulPayment != nil {
			handleSuccessfulPayment(update, bot, cfg)
			return
		}

		if update.Message.IsCommand() {
			switch update.Message.Command() {
			case "start":
				handleStart(update, bot, cfg)
			}
		}
	}
}

func handleSuccessfulPayment(update tgbotapi.Update, bot *tgbotapi.BotAPI, cfg Config) {
	payment := update.Message.SuccessfulPayment
	uid, sku := parseInvoicePayload(payment.InvoicePayload)
	if uid == "" || sku == "" {
		log.Printf("Invalid invoice payload: %q", payment.InvoicePayload)
		return
	}

	raw, _ := json.Marshal(payment)
	bodyBytes, _ := json.Marshal(map[string]interface{}{
		"user_id":                    uid,
		"sku":                        sku,
		"telegram_payment_charge_id": payment.TelegramPaymentChargeID,
		"provider_payment_charge_id": payment.ProviderPaymentChargeID,
		"amount":                     payment.TotalAmount,
		"currency":                   payment.Currency,
		"invoice_payload":            payment.InvoicePayload,
		"raw_payload":                json.RawMessage(raw),
	})

	url := fmt.Sprintf("%s/api/internal/payments/telegram-success", cfg.APIBaseURL)
	req, _ := http.NewRequest("POST", url, bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	if cfg.SecretToken != "" {
		req.Header.Set("X-Internal-Secret", cfg.SecretToken)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		log.Printf("Failed to credit user via API: %v", err)
		// Retry? logic needed.
	} else {
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			log.Printf("API returned error crediting user: %d", resp.StatusCode)
		} else {
			log.Printf("Payment %s for user %s sku %s recorded via API.", payment.TelegramPaymentChargeID, uid, sku)
		}
	}

	// Confirm to user
	msg := tgbotapi.NewMessage(update.Message.Chat.ID, "Payment successful. Your Global Tap War purchase is active.")
	bot.Send(msg)
}

func handleStart(update tgbotapi.Update, bot *tgbotapi.BotAPI, cfg Config) {
	// Clean business tone, no parse mode (plain text) for safety
	text := "Global Tap War is live.\n\nTap for 5 seconds and compete globally for dominance."
	msg := tgbotapi.NewMessage(update.Message.Chat.ID, text)

	// Fetch current war ID for leaderboard link
	warID := getCurrentWarID(cfg.APIBaseURL)
	leaderboardURL := fmt.Sprintf("%s/leaderboard?war_id=%d", cfg.WebAppURL, warID)
	if warID == 0 {
		leaderboardURL = cfg.WebAppURL // Fallback to lobby
	}
	playURL := cfg.WebAppURL
	playLabel := "Play Now"
	if update.Message.Chat != nil && (update.Message.Chat.IsGroup() || update.Message.Chat.IsSuperGroup()) {
		groupToken := registerGroup(cfg, update.Message.Chat.ID, update.Message.Chat.Title)
		if groupToken != "" {
			sep := "?"
			if strings.Contains(playURL, "?") {
				sep = "&"
			}
			playURL = fmt.Sprintf("%s%sgroup_chat_id=%d&group_token=%s", playURL, sep, update.Message.Chat.ID, groupToken)
			playLabel = "Play Group War"
		}
	}

	keyboard := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonWebApp(playLabel, tgbotapi.WebAppInfo{URL: playURL}),
			tgbotapi.NewInlineKeyboardButtonURL("Leaderboard", leaderboardURL),
		),
	)
	msg.ReplyMarkup = keyboard

	if _, err := bot.Send(msg); err != nil {
		log.Printf("Failed to send start message: %v", err)
	}
}

func parseInvoicePayload(payload string) (string, string) {
	parts := strings.Split(payload, ":")
	if len(parts) != 4 || parts[0] != "user_id" || parts[2] != "sku" {
		return "", ""
	}
	return parts[1], parts[3]
}

func registerGroup(cfg Config, chatID int64, title string) string {
	body, _ := json.Marshal(map[string]interface{}{
		"telegram_chat_id": chatID,
		"title":            title,
	})
	req, _ := http.NewRequest("POST", fmt.Sprintf("%s/api/internal/groups/register", cfg.APIBaseURL), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if cfg.SecretToken != "" {
		req.Header.Set("X-Internal-Secret", cfg.SecretToken)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		log.Printf("Failed to register group: %v", err)
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		log.Printf("Group registration returned %d", resp.StatusCode)
		return ""
	}
	var payload struct {
		GroupToken string `json:"group_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return ""
	}
	return payload.GroupToken
}

// getCurrentWarID caches the war ID for 5 seconds
func getCurrentWarID(apiBase string) int64 {
	currentWarIDMutex.RLock()
	if time.Since(lastWarUpdate) < 5*time.Second && currentWarID != 0 {
		defer currentWarIDMutex.RUnlock()
		return currentWarID
	}
	currentWarIDMutex.RUnlock()

	// Fetch
	currentWarIDMutex.Lock()
	defer currentWarIDMutex.Unlock()

	// Double check
	if time.Since(lastWarUpdate) < 5*time.Second && currentWarID != 0 {
		return currentWarID
	}

	// Call API using shared client with timeout
	url := fmt.Sprintf("%s/api/war/current", apiBase)
	resp, err := httpClient.Get(url)
	if err != nil {
		log.Printf("Failed to fetch current war: %v", err)
		return 0
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0
	}

	var payload struct {
		CurrentWar *struct {
			WarID int64 `json:"war_id"`
		} `json:"current_war"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return 0
	}

	if payload.CurrentWar != nil {
		currentWarID = payload.CurrentWar.WarID
		lastWarUpdate = time.Now()
		return currentWarID
	}

	return 0
}
