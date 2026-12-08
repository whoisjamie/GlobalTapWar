package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"global-tap-war/services/api/internal/middleware"
	"global-tap-war/services/api/internal/repo"
)

type AdminHandler struct {
	adminRepo    *repo.AdminRepo
	productsRepo *repo.Products
	paymentsRepo *repo.Payments
	logger       *slog.Logger
}

func NewAdminHandler(adminRepo *repo.AdminRepo, productsRepo *repo.Products, paymentsRepo *repo.Payments, logger *slog.Logger) *AdminHandler {
	return &AdminHandler{adminRepo: adminRepo, productsRepo: productsRepo, paymentsRepo: paymentsRepo, logger: logger}
}

func (h *AdminHandler) requireAdmin(w http.ResponseWriter, r *http.Request) (int64, bool) {
	telegramID, _ := r.Context().Value(middleware.ContextKeyTelegramUserID).(int64)
	userID, _ := r.Context().Value(middleware.ContextKeyUserID).(int64)
	if telegramID == 0 || !isAdminTelegramID(telegramID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden", "message": "admin access required"})
		return 0, false
	}
	return userID, true
}

func (h *AdminHandler) Overview(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	overview, err := h.adminRepo.Overview(r.Context())
	if err != nil {
		h.logger.Error("admin overview failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_error", "message": "failed to load overview"})
		return
	}
	payments, _ := h.paymentsRepo.ListRecent(r.Context(), 25)
	writeJSON(w, http.StatusOK, map[string]interface{}{"overview": overview, "recent_payments": payments})
}

func (h *AdminHandler) Products(w http.ResponseWriter, r *http.Request) {
	adminUserID, ok := h.requireAdmin(w, r)
	if !ok {
		return
	}

	switch r.Method {
	case http.MethodGet:
		products, err := h.productsRepo.ListAll(r.Context())
		if err != nil {
			h.logger.Error("admin products failed", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_error", "message": "failed to load products"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"products": products})
	case http.MethodPost:
		var p repo.Product
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json", "message": "failed to decode product"})
			return
		}
		if p.SKU == "" || p.Title == "" || p.Kind == "" || p.PriceXTR <= 0 {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "invalid_product", "message": "sku, title, kind and positive price are required"})
			return
		}
		if err := h.productsRepo.Upsert(r.Context(), p); err != nil {
			h.logger.Error("admin product upsert failed", "error", err, "sku", p.SKU)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_error", "message": "failed to save product"})
			return
		}
		_ = h.adminRepo.Audit(r.Context(), adminUserID, "product_upsert", "product", p.SKU)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (h *AdminHandler) Payments(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	payments, err := h.paymentsRepo.ListRecent(r.Context(), queryLimit(r, 50))
	if err != nil {
		h.logger.Error("admin payments failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_error", "message": "failed to load payments"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"payments": payments})
}

func (h *AdminHandler) Users(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	users, err := h.adminRepo.ListUsers(r.Context(), strings.TrimSpace(r.URL.Query().Get("q")), queryLimit(r, 50))
	if err != nil {
		h.logger.Error("admin users failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_error", "message": "failed to load users"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"users": users})
}

type UserModerationRequest struct {
	UserID         int64  `json:"user_id"`
	IsBanned       bool   `json:"is_banned"`
	IsShadowBanned bool   `json:"is_shadow_banned"`
	Reason         string `json:"reason"`
	ShadowBanHours int    `json:"shadow_ban_hours"`
	ShadowBanUntil string `json:"shadow_ban_until"`
}

func (h *AdminHandler) ModerateUser(w http.ResponseWriter, r *http.Request) {
	adminUserID, ok := h.requireAdmin(w, r)
	if !ok {
		return
	}
	var req UserModerationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json", "message": "failed to decode user moderation request"})
		return
	}
	if req.UserID <= 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "invalid_user", "message": "user_id is required"})
		return
	}
	reason := strings.TrimSpace(req.Reason)
	var until *time.Time
	if req.IsShadowBanned {
		if req.ShadowBanUntil != "" {
			parsed, err := time.Parse(time.RFC3339, req.ShadowBanUntil)
			if err != nil {
				writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "invalid_until", "message": "shadow_ban_until must be RFC3339"})
				return
			}
			utc := parsed.UTC()
			until = &utc
		} else if req.ShadowBanHours > 0 {
			utc := time.Now().UTC().Add(time.Duration(req.ShadowBanHours) * time.Hour)
			until = &utc
		}
		if reason == "" {
			reason = "admin_action"
		}
	}

	if err := h.adminRepo.SetUserModeration(r.Context(), adminUserID, req.UserID, req.IsBanned, req.IsShadowBanned, reason, until); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found", "message": "user not found"})
			return
		}
		h.logger.Error("admin user moderation failed", "error", err, "user_id", req.UserID)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_error", "message": "failed to update user"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *AdminHandler) Groups(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	groups, err := h.adminRepo.ListGroups(r.Context(), queryLimit(r, 50))
	if err != nil {
		h.logger.Error("admin groups failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_error", "message": "failed to load groups"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"groups": groups})
}

func (h *AdminHandler) Seasons(w http.ResponseWriter, r *http.Request) {
	adminUserID, ok := h.requireAdmin(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		seasons, err := h.adminRepo.ListSeasons(r.Context(), queryLimit(r, 25))
		if err != nil {
			h.logger.Error("admin seasons failed", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_error", "message": "failed to load seasons"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"seasons": seasons})
	case http.MethodPost:
		var s repo.AdminSeason
		if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json", "message": "failed to decode season"})
			return
		}
		if s.Name == "" || s.StartsAt.IsZero() || s.EndsAt.IsZero() || s.Status == "" {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "invalid_season", "message": "name, starts_at, ends_at and status are required"})
			return
		}
		if !s.EndsAt.After(s.StartsAt) {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "invalid_season", "message": "ends_at must be after starts_at"})
			return
		}
		if s.Status != "scheduled" && s.Status != "active" && s.Status != "ended" {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "invalid_status", "message": "status must be scheduled, active, or ended"})
			return
		}
		saved, err := h.adminRepo.UpsertSeason(r.Context(), adminUserID, s)
		if err != nil {
			h.logger.Error("admin season save failed", "error", err, "season_id", s.ID)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_error", "message": "failed to save season"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "season": saved})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (h *AdminHandler) Metrics(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	metrics, err := h.adminRepo.Metrics(r.Context())
	if err != nil {
		h.logger.Error("admin metrics failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_error", "message": "failed to load metrics"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"metrics": metrics})
}

func (h *AdminHandler) AuditLogs(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	logs, err := h.adminRepo.ListAuditLogs(r.Context(), queryLimit(r, 50))
	if err != nil {
		h.logger.Error("admin audit logs failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_error", "message": "failed to load audit logs"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"audit_logs": logs})
}

func queryLimit(r *http.Request, fallback int) int {
	limit := fallback
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			limit = parsed
		}
	}
	return limit
}
