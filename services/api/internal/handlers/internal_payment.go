package handlers

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"time"

	"global-tap-war/services/api/internal/middleware"
	"global-tap-war/services/api/internal/repo"
)

type InternalHandler struct {
	entitlementsRepo *repo.Entitlements
	productsRepo     *repo.Products
	paymentsRepo     *repo.Payments
	groupsRepo       *repo.Groups
	logger           *slog.Logger
}

func NewInternalHandler(entitlementsRepo *repo.Entitlements, productsRepo *repo.Products, paymentsRepo *repo.Payments, groupsRepo *repo.Groups, logger *slog.Logger) *InternalHandler {
	return &InternalHandler{
		entitlementsRepo: entitlementsRepo,
		productsRepo:     productsRepo,
		paymentsRepo:     paymentsRepo,
		groupsRepo:       groupsRepo,
		logger:           logger,
	}
}

type AddCreditRequest struct {
	UserID  int64 `json:"user_id"`
	Credits int   `json:"credits"`
}

func (h *InternalHandler) AddCredits(w http.ResponseWriter, r *http.Request) {
	if !requireInternalSecret(w, r) {
		return
	}

	var req AddCreditRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	if req.UserID <= 0 || req.Credits <= 0 {
		http.Error(w, "Invalid credit request", http.StatusUnprocessableEntity)
		return
	}

	if err := h.entitlementsRepo.AddCredits(r.Context(), req.UserID, req.Credits); err != nil {
		h.logger.Error("failed to add credits", "error", err, "user_id", req.UserID)
		http.Error(w, "Internal Error", http.StatusInternalServerError)
		return
	}

	h.logger.Info("added credits via internal api", "user_id", req.UserID, "credits", req.Credits)
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]bool{"ok": true})
}

type CreateInvoiceRequest struct {
	SKU string `json:"sku"`
}

// CreateInvoice (Client Facing)
func (h *InternalHandler) CreateInvoice(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	// Authenticated User
	userID, ok := ctx.Value(middleware.ContextKeyUserID).(int64)
	if !ok || userID == 0 {
		// Try string key "user_id" just in case ContextKey is weird?
		// But in war_join.go it works.
		// Wait, I need to Import middleware to usage consistent keys.
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	var body CreateInvoiceRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.writePaymentError(w, http.StatusBadRequest, "invalid_json", "failed to decode invoice request")
		return
	}
	if body.SKU == "" {
		body.SKU = "ticket_1"
	}

	product, found, err := h.productsRepo.GetActiveBySKU(ctx, body.SKU)
	if err != nil {
		h.logger.Error("failed to load product", "error", err, "sku", body.SKU)
		h.writePaymentError(w, http.StatusInternalServerError, "catalog_error", "failed to load product")
		return
	}
	if !found {
		h.writePaymentError(w, http.StatusNotFound, "product_not_found", "product is not available")
		return
	}

	botURL := os.Getenv("BOT_SERVICE_URL")
	if botURL == "" {
		botURL = "http://bot:8081"
	}
	q := url.Values{}
	q.Set("user_id", fmt.Sprintf("%d", userID))
	q.Set("sku", product.SKU)
	q.Set("title", product.Title)
	q.Set("description", product.Description)
	q.Set("amount", fmt.Sprintf("%d", product.PriceXTR))
	u := fmt.Sprintf("%s/bot/invoice?%s", botURL, q.Encode())
	req, _ := http.NewRequest("GET", u, nil)

	if secret, ok := internalSecret(); ok {
		req.Header.Set("X-Internal-Secret", secret)
	}

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		h.logger.Error("failed to call bot invoice", "error", err)
		http.Error(w, "Bot Service Error", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		h.logger.Error("bot refused invoice", "status", resp.StatusCode)
		h.writePaymentError(w, http.StatusInternalServerError, "invoice_error", "failed to generate invoice")
		return
	}

	// Proxy response
	w.Header().Set("Content-Type", "application/json")
	// Copy body
	// buf := new(bytes.Buffer)
	// buf.ReadFrom(resp.Body)
	// w.Write(buf.Bytes())
	// Clean way:
	var payload map[string]string
	json.NewDecoder(resp.Body).Decode(&payload)
	json.NewEncoder(w).Encode(payload)
}

type TelegramPaymentSuccessRequest struct {
	UserID                  int64           `json:"user_id"`
	SKU                     string          `json:"sku"`
	TelegramPaymentChargeID string          `json:"telegram_payment_charge_id"`
	ProviderPaymentChargeID string          `json:"provider_payment_charge_id"`
	Amount                  int             `json:"amount"`
	Currency                string          `json:"currency"`
	InvoicePayload          string          `json:"invoice_payload"`
	RawPayload              json.RawMessage `json:"raw_payload"`
}

func (h *InternalHandler) TelegramPaymentSuccess(w http.ResponseWriter, r *http.Request) {
	if !requireInternalSecret(w, r) {
		return
	}

	var req TelegramPaymentSuccessRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	if req.UserID <= 0 || req.SKU == "" || req.Amount <= 0 {
		http.Error(w, "Invalid payment request", http.StatusUnprocessableEntity)
		return
	}

	ctx := r.Context()
	product, found, err := h.productsRepo.GetActiveBySKU(ctx, req.SKU)
	if err != nil {
		h.logger.Error("payment product lookup failed", "error", err, "sku", req.SKU)
		http.Error(w, "Catalog Error", http.StatusInternalServerError)
		return
	}
	if !found || product.PriceXTR != req.Amount {
		http.Error(w, "Product mismatch", http.StatusUnprocessableEntity)
		return
	}

	created, err := h.paymentsRepo.RecordTelegramPayment(ctx, repo.TelegramPayment{
		UserID:                  req.UserID,
		SKU:                     req.SKU,
		TelegramPaymentChargeID: req.TelegramPaymentChargeID,
		ProviderPaymentChargeID: req.ProviderPaymentChargeID,
		Amount:                  req.Amount,
		Currency:                req.Currency,
		InvoicePayload:          req.InvoicePayload,
		RawPayload:              req.RawPayload,
	})
	if err != nil {
		h.logger.Error("payment record failed", "error", err, "user_id", req.UserID)
		http.Error(w, "Payment Error", http.StatusInternalServerError)
		return
	}
	if created {
		if err := h.entitlementsRepo.GrantProduct(ctx, req.UserID, *product); err != nil {
			h.logger.Error("grant product failed", "error", err, "user_id", req.UserID, "sku", req.SKU)
			http.Error(w, "Grant Error", http.StatusInternalServerError)
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":      true,
		"created": created,
		"sku":     req.SKU,
	})
}

type RegisterGroupRequest struct {
	TelegramChatID int64  `json:"telegram_chat_id"`
	Title          string `json:"title"`
}

func (h *InternalHandler) RegisterGroup(w http.ResponseWriter, r *http.Request) {
	if !requireInternalSecret(w, r) {
		return
	}
	var req RegisterGroupRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	if req.TelegramChatID == 0 {
		http.Error(w, "Missing telegram_chat_id", http.StatusUnprocessableEntity)
		return
	}
	group, err := h.groupsRepo.UpsertByTelegramChatID(r.Context(), req.TelegramChatID, req.Title, nil)
	if err != nil {
		h.logger.Error("register group failed", "error", err, "telegram_chat_id", req.TelegramChatID)
		http.Error(w, "Internal Error", http.StatusInternalServerError)
		return
	}
	token, _ := groupToken(req.TelegramChatID)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":          true,
		"group":       group,
		"group_token": token,
	})
}

func (h *InternalHandler) writePaymentError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code, "message": message})
}
