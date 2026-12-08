package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"global-tap-war/services/api/internal/middleware"
)

func TestRequireAdminRejectsMissingAllowlist(t *testing.T) {
	t.Setenv("ADMIN_TELEGRAM_IDS", "")

	handler := &AdminHandler{}
	req := httptest.NewRequest(http.MethodGet, "/api/admin/overview", nil)
	ctx := context.WithValue(req.Context(), middleware.ContextKeyTelegramUserID, int64(123))
	ctx = context.WithValue(ctx, middleware.ContextKeyUserID, int64(1))
	rec := httptest.NewRecorder()

	if _, ok := handler.requireAdmin(rec, req.WithContext(ctx)); ok {
		t.Fatal("expected admin check to reject missing allowlist")
	}
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestRequireAdminAcceptsAllowlistedTelegramID(t *testing.T) {
	t.Setenv("ADMIN_TELEGRAM_IDS", "111, 222,333")

	handler := &AdminHandler{}
	req := httptest.NewRequest(http.MethodGet, "/api/admin/overview", nil)
	ctx := context.WithValue(req.Context(), middleware.ContextKeyTelegramUserID, int64(222))
	ctx = context.WithValue(ctx, middleware.ContextKeyUserID, int64(9))
	rec := httptest.NewRecorder()

	userID, ok := handler.requireAdmin(rec, req.WithContext(ctx))
	if !ok {
		t.Fatal("expected admin check to accept allowlisted Telegram ID")
	}
	if userID != 9 {
		t.Fatalf("expected internal user id 9, got %d", userID)
	}
}

func TestQueryLimitParsesAndFallsBack(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/admin/users?limit=75", nil)
	if got := queryLimit(req, 25); got != 75 {
		t.Fatalf("expected limit 75, got %d", got)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/admin/users?limit=bad", nil)
	if got := queryLimit(req, 25); got != 25 {
		t.Fatalf("expected fallback 25, got %d", got)
	}
}
