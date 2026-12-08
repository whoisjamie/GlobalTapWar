package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	"global-tap-war/services/api/internal/middleware"
	"global-tap-war/services/api/internal/repo"
)

type UserHandler struct {
	usersRepo        *repo.Users
	resultsRepo      *repo.WarResults
	entitlementsRepo *repo.Entitlements
}

func NewUserHandler(usersRepo *repo.Users, resultsRepo *repo.WarResults, entitlementsRepo *repo.Entitlements) *UserHandler {
	return &UserHandler{
		usersRepo:        usersRepo,
		resultsRepo:      resultsRepo,
		entitlementsRepo: entitlementsRepo,
	}
}

type UserProfileResponse struct {
	OK            bool                      `json:"ok"`
	User          *UserProfile              `json:"user"`
	Stats         *repo.UserStats           `json:"stats"`
	Entitlements  []repo.EntitlementSummary `json:"entitlements"`
	RecentResults []repo.ResultSummary      `json:"recent_results"`
}

type UserProfile struct {
	UserID         int64  `json:"user_id"`
	TelegramUserID int64  `json:"telegram_user_id"`
	Username       string `json:"username"`
	IsBanned       bool   `json:"is_banned"`
	IsShadowBanned bool   `json:"is_shadow_banned"`
	SuspicionScore int    `json:"suspicion_score"`
	FirstSeenAt    string `json:"first_seen_at"`
	LastSeenAt     string `json:"last_seen_at"`
}

func (h *UserHandler) GetMe(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// 1. Authenticated User
	userID, ok := ctx.Value(middleware.ContextKeyUserID).(int64)
	if !ok || userID == 0 {
		h.writeError(w, http.StatusUnauthorized, "unauthorized", "missing user context")
		return
	}

	// 2. Fetch User Details
	user, found, err := h.usersRepo.GetByID(ctx, userID)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "db_error", "failed to fetch user")
		return
	}
	if !found {
		h.writeError(w, http.StatusNotFound, "not_found", "user not found")
		return
	}

	// 3. Fetch Recent Results
	recent, err := h.resultsRepo.ListRecentByUser(ctx, userID, 10)
	if err != nil {
		// Non-critical, return empty list? or error?
		// Let's log and return empty.
		recent = []repo.ResultSummary{}
	}
	if recent == nil {
		recent = []repo.ResultSummary{} // ensure JSON array not null
	}
	credits, _ := h.entitlementsRepo.GetCredits(ctx, userID)
	entitlements, err := h.entitlementsRepo.ListActive(ctx, userID)
	if err != nil {
		entitlements = []repo.EntitlementSummary{}
	}
	if entitlements == nil {
		entitlements = []repo.EntitlementSummary{}
	}
	xp, streak, _ := h.resultsRepo.GetRewardState(ctx, userID)
	stats, err := h.resultsRepo.GetUserStats(ctx, userID, credits, xp, streak)
	if err != nil {
		stats = &repo.UserStats{Credits: credits}
	}

	resp := UserProfileResponse{
		OK: true,
		User: &UserProfile{
			UserID:         user.ID,
			TelegramUserID: user.TelegramUserID,
			Username:       user.Username,
			IsBanned:       user.IsBanned,
			IsShadowBanned: user.IsShadowBanned,
			SuspicionScore: user.SuspicionScore,
			FirstSeenAt:    user.FirstSeenAt.Format(time.RFC3339),
			LastSeenAt:     user.LastSeenAt.Format(time.RFC3339),
		},
		Stats:         stats,
		Entitlements:  entitlements,
		RecentResults: recent,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func (h *UserHandler) writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{
		"error":   code,
		"message": message,
	})
}
