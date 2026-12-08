package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"global-tap-war/services/api/internal/domain"
	"global-tap-war/services/api/internal/middleware"
	"global-tap-war/services/api/internal/rediskeys"
	"global-tap-war/services/api/internal/repo"
)

type SubmitRequest struct {
	WarID     int64  `json:"war_id"`
	SessionID string `json:"session_id"`
	Taps      int    `json:"taps,omitempty"` // Ignored in production; kept for old clients.
}

func (h *WarHandler) SubmitWar(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, ok := ctx.Value(middleware.ContextKeyUserID).(int64)
	if !ok || userID == 0 {
		h.writeError(w, http.StatusUnauthorized, "unauthorized", "missing user context")
		return
	}
	userIDStr := strconv.FormatInt(userID, 10)

	var req SubmitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid_json", "failed to decode body")
		return
	}
	if req.WarID <= 0 || req.SessionID == "" {
		h.writeError(w, http.StatusUnprocessableEntity, "invalid_submission", "war_id and session_id are required")
		return
	}

	if err := h.checkRateLimits(ctx, userID, r.RemoteAddr, "submit"); err != nil {
		h.writeError(w, http.StatusTooManyRequests, "rate_limit", "too many requests")
		return
	}

	sessionKey := rediskeys.WarSessionKey(req.SessionID)
	session, found, err := h.sessionsRepo.GetByToken(ctx, req.SessionID)
	if err != nil || !found {
		h.writeError(w, http.StatusForbidden, "invalid_session", "war session not found")
		return
	}
	if session.UserID != userID || session.WarID != req.WarID {
		h.writeError(w, http.StatusForbidden, "invalid_session", "war session mismatch")
		return
	}
	_ = h.cacheSession(ctx, session)

	partKey := rediskeys.WarParticipantsKey(req.WarID)
	isMember, err := h.redis.SIsMember(ctx, partKey, userIDStr).Result()
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "redis_error", "failed to check membership")
		return
	}
	if !isMember {
		h.writeError(w, http.StatusForbidden, "not_joined", "you have not joined this war")
		return
	}

	meta, err := h.redis.HGetAll(ctx, rediskeys.WarMetaKey(req.WarID)).Result()
	if err != nil || len(meta) == 0 {
		h.writeError(w, http.StatusNotFound, "war_not_found", "war meta missing")
		return
	}
	startAtUnix, _ := strconv.ParseInt(meta["start_at"], 10, 64)
	endAtUnix, _ := strconv.ParseInt(meta["end_at"], 10, 64)
	startAt := time.Unix(startAtUnix, 0).UTC()
	endAt := time.Unix(endAtUnix, 0).UTC()
	now := time.Now().UTC()
	if now.Before(startAt) {
		h.writeError(w, http.StatusConflict, "too_early", "war has not started yet")
		return
	}
	if now.After(endAt.Add(domain.SubmitGraceWindow)) {
		h.writeError(w, http.StatusConflict, "too_late", "submission window closed")
		return
	}

	submittedKey := rediskeys.WarSubmittedKey(req.WarID, userID)
	wasSet, err := h.redis.SetNX(ctx, submittedKey, "1", 24*time.Hour).Result()
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "redis_error", "failed to check duplicate submission")
		return
	}
	if !wasSet {
		h.writeError(w, http.StatusConflict, "already_submitted", "you have already submitted scores for this war")
		return
	}

	taps, _ := h.redis.HGet(ctx, sessionKey, "tap_total").Int()
	sessionSuspicion, _ := h.redis.HGet(ctx, sessionKey, "suspicious_score").Int()
	if taps == 0 && session.TapTotal > 0 {
		taps = session.TapTotal
	}

	user, err := h.usersRepo.GetSuspicionProfile(ctx, userID)
	if err != nil {
		h.redis.Del(ctx, submittedKey)
		h.writeError(w, http.StatusInternalServerError, "db_error", "failed to check user status")
		return
	}
	if user.IsBanned {
		h.redis.Del(ctx, submittedKey)
		h.writeError(w, http.StatusForbidden, "banned", "this account cannot submit")
		return
	}

	maxTaps := domain.MaxTapsPerSecond * int(domain.TapWindow.Seconds())
	isValid := true
	resultSuspiciousScore := sessionSuspicion
	if taps > maxTaps {
		isValid = false
		resultSuspiciousScore += 50
		_ = h.usersRepo.IncrementSuspicionScore(ctx, userID, 50)
	}
	if resultSuspiciousScore >= 100 {
		until := time.Now().UTC().Add(7 * 24 * time.Hour)
		_ = h.usersRepo.UpdateShadowBan(ctx, userID, true, "tap_batch_anomaly", &until)
		user.IsShadowBanned = true
	}

	finalIsValid := isValid && !user.IsShadowBanned
	lbKey := rediskeys.WarLeaderboardKey(req.WarID)
	rank := int64(0)
	var percentile *float64

	if finalIsValid {
		if err := h.redis.ZAdd(ctx, lbKey, redis.Z{Score: float64(taps), Member: userIDStr}).Err(); err != nil {
			h.redis.Del(ctx, submittedKey)
			h.writeError(w, http.StatusInternalServerError, "leaderboard_error", "failed to update leaderboard")
			return
		}
		rank0, err := h.redis.ZRevRank(ctx, lbKey, userIDStr).Result()
		if err == nil {
			rank = rank0 + 1
		}
		totalPlayers, _ := h.redis.ZCard(ctx, lbKey).Result()
		if totalPlayers > 0 && rank > 0 {
			p := 100 - ((float64(rank-1) / float64(totalPlayers)) * 100)
			percentile = &p
		}
		if session.GroupID != nil {
			_ = h.redis.ZAdd(ctx, rediskeys.WarGroupLeaderboardKey(req.WarID, *session.GroupID), redis.Z{Score: float64(taps), Member: userIDStr}).Err()
		}
	}

	if err := h.resultsRepo.CreateResult(ctx, req.WarID, userID, taps, int(rank), percentile, finalIsValid, resultSuspiciousScore); err != nil {
		if errors.Is(err, repo.ErrDuplicateResult) {
			h.writeError(w, http.StatusConflict, "already_submitted", "submission recorded previously")
			return
		}
		h.redis.Del(ctx, submittedKey)
		if finalIsValid {
			h.redis.ZRem(ctx, lbKey, userIDStr)
		}
		h.writeError(w, http.StatusInternalServerError, "db_error", "failed to persist result")
		return
	}

	_ = h.sessionsRepo.Finalize(ctx, req.SessionID, taps)
	_ = h.redis.HSet(ctx, sessionKey, "finalized", "1").Err()
	if finalIsValid {
		_ = h.resultsRepo.AddRewardXP(ctx, userID, taps)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":         true,
		"war_id":     req.WarID,
		"session_id": req.SessionID,
		"taps":       taps,
		"rank":       rank,
		"percentile": percentile,
		"valid":      finalIsValid,
		"message":    "submitted",
	})
}
