package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"global-tap-war/services/api/internal/domain"
	"global-tap-war/services/api/internal/middleware"
	"global-tap-war/services/api/internal/rediskeys"
)

const tapBatchLuaScript = `
local sessionKey = KEYS[1]
local expectedWarID = ARGV[1]
local expectedUserID = ARGV[2]
local seq = tonumber(ARGV[3])
local delta = tonumber(ARGV[4])
local elapsed = tonumber(ARGV[5])
local maxTotal = tonumber(ARGV[6])
local maxDelta = tonumber(ARGV[7])
local suspiciousDelta = tonumber(ARGV[8])
local tapWindowMS = tonumber(ARGV[9])

if redis.call("EXISTS", sessionKey) == 0 then
    return {1, 0, 0, 0}
end
if redis.call("HGET", sessionKey, "war_id") ~= expectedWarID or redis.call("HGET", sessionKey, "user_id") ~= expectedUserID then
    return {2, 0, 0, 0}
end
if redis.call("HGET", sessionKey, "finalized") == "1" then
    return {3, 0, 0, 0}
end

local lastSeq = tonumber(redis.call("HGET", sessionKey, "last_seq") or "0")
local lastElapsed = tonumber(redis.call("HGET", sessionKey, "last_client_elapsed_ms") or "0")
local total = tonumber(redis.call("HGET", sessionKey, "tap_total") or "0")
local suspiciousScore = tonumber(redis.call("HGET", sessionKey, "suspicious_score") or "0")

if seq <= lastSeq then
    return {4, total, lastSeq, suspiciousScore}
end
if delta < 0 or delta > maxDelta then
    return {5, total, lastSeq, suspiciousScore}
end
if elapsed < lastElapsed or elapsed > tapWindowMS then
    return {6, total, lastSeq, suspiciousScore}
end
if total + delta > maxTotal then
    suspiciousScore = suspiciousScore + 25
    redis.call("HSET", sessionKey, "suspicious_score", suspiciousScore)
    return {7, total, lastSeq, suspiciousScore}
end

total = total + delta
suspiciousScore = suspiciousScore + suspiciousDelta
redis.call("HSET", sessionKey,
    "tap_total", total,
    "last_seq", seq,
    "last_client_elapsed_ms", elapsed,
    "suspicious_score", suspiciousScore
)
return {0, total, seq, suspiciousScore}
`

type TapBatchRequest struct {
	WarID           int64  `json:"war_id"`
	SessionID       string `json:"session_id"`
	Seq             int    `json:"seq"`
	TapDelta        int    `json:"tap_delta"`
	ClientElapsedMS int    `json:"client_elapsed_ms"`
}

func (h *WarHandler) SubmitTapBatch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, ok := ctx.Value(middleware.ContextKeyUserID).(int64)
	if !ok || userID == 0 {
		h.writeError(w, http.StatusUnauthorized, "unauthorized", "missing user context")
		return
	}

	var req TapBatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid_json", "failed to decode body")
		return
	}
	if req.WarID <= 0 || req.SessionID == "" || req.Seq <= 0 || req.TapDelta < 0 || req.ClientElapsedMS < 0 {
		h.writeError(w, http.StatusUnprocessableEntity, "invalid_batch", "war_id, session_id, seq, tap_delta and elapsed time are required")
		return
	}
	if err := h.checkRateLimits(ctx, userID, r.RemoteAddr, "tap_batch"); err != nil {
		h.writeError(w, http.StatusTooManyRequests, "rate_limit", "too many tap batches")
		return
	}

	user, err := h.usersRepo.GetSuspicionProfile(ctx, userID)
	if err != nil || user.IsBanned {
		h.writeError(w, http.StatusForbidden, "banned", "this account cannot submit taps")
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
	if now.Before(startAt) || now.After(endAt.Add(1*time.Second)) {
		h.writeError(w, http.StatusConflict, "batch_window_closed", "tap batch outside active window")
		return
	}

	sessionKey := rediskeys.WarSessionKey(req.SessionID)
	if exists, _ := h.redis.Exists(ctx, sessionKey).Result(); exists == 0 {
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
	}

	maxTotal := int(domain.MaxTapsPerSecond * int(domain.TapWindow.Seconds()))
	maxDelta := 40
	suspiciousDelta := 0
	if req.TapDelta > 18 {
		suspiciousDelta = 3
	}

	res, err := h.redis.Eval(ctx, tapBatchLuaScript, []string{sessionKey},
		strconv.FormatInt(req.WarID, 10),
		strconv.FormatInt(userID, 10),
		req.Seq,
		req.TapDelta,
		req.ClientElapsedMS,
		maxTotal,
		maxDelta,
		suspiciousDelta,
		int(domain.TapWindow.Milliseconds())+500,
	).Slice()
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "redis_error", "failed to record tap batch")
		return
	}

	code := redisInt(res, 0)
	total := int(redisInt(res, 1))
	lastSeq := int(redisInt(res, 2))
	suspiciousScore := int(redisInt(res, 3))

	if code != 0 {
		if code == 4 {
			writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "duplicate": true, "tap_total": total, "last_seq": lastSeq})
			return
		}
		h.writeError(w, http.StatusUnprocessableEntity, "invalid_batch", "tap batch rejected")
		return
	}

	_ = h.sessionsRepo.UpdateTapState(ctx, req.SessionID, total, lastSeq, req.ClientElapsedMS, suspiciousDelta)
	if suspiciousScore >= 25 {
		_ = h.usersRepo.IncrementSuspicionScore(ctx, userID, suspiciousScore)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":               true,
		"war_id":           req.WarID,
		"session_id":       req.SessionID,
		"tap_total":        total,
		"last_seq":         lastSeq,
		"suspicious_score": suspiciousScore,
	})
}

func redisInt(values []interface{}, idx int) int64 {
	if idx >= len(values) {
		return 0
	}
	switch v := values[idx].(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case string:
		n, _ := strconv.ParseInt(v, 10, 64)
		return n
	default:
		return 0
	}
}
