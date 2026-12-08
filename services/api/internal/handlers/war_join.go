package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"global-tap-war/services/api/internal/domain"
	"global-tap-war/services/api/internal/middleware"
	"global-tap-war/services/api/internal/rediskeys"
	"global-tap-war/services/api/internal/repo"
)

// joinWarLuaScript handles atomicity for joining.
// KEYS[1] = War Participants Set Key (war:{id}:participants)
// KEYS[2] = User Daily Free Entry Key (user:{id}:free_entry:{date})
// ARGV[1] = User ID (String)
// ARGV[2] = Expiry Seconds (172800 = 48h)
//
// Returns:
// 0: Success
// 1: Already joined (in participants set)
// 2: Free attempt already used today (key exists)
const joinWarLuaScript = `
local participantKey = KEYS[1]
local freeEntryKey = KEYS[2]
local userID = ARGV[1]
local expiry = ARGV[2]

if redis.call("SISMEMBER", participantKey, userID) == 1 then
    return 1
end

if redis.call("EXISTS", freeEntryKey) == 1 then
    return 2
end

redis.call("SET", freeEntryKey, "1", "EX", expiry)
redis.call("SADD", participantKey, userID)
return 0
`

// JoinRequest body
type JoinRequest struct {
	WarID       int64  `json:"war_id"` // Optional
	GroupChatID int64  `json:"group_chat_id,omitempty"`
	GroupToken  string `json:"group_token,omitempty"`
}

func (h *WarHandler) JoinWar(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// 1. Authenticated User
	userID, ok := ctx.Value(middleware.ContextKeyUserID).(int64)
	if !ok || userID == 0 {
		h.writeError(w, http.StatusUnauthorized, "unauthorized", "missing user context")
		return
	}
	userIDStr := strconv.FormatInt(userID, 10)
	user, found, err := h.usersRepo.GetByID(ctx, userID)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "db_error", "failed to load user")
		return
	}
	if !found || user.IsBanned {
		h.writeError(w, http.StatusForbidden, "banned", "this account cannot join wars")
		return
	}

	// 2. Parse Body (Optional)
	var req JoinRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}

	// 3. Determine War ID
	targetWarID := req.WarID
	if targetWarID == 0 {
		warIDStr, err := h.redis.Get(ctx, rediskeys.CurrentWarKey()).Result()
		if err != nil {
			h.writeError(w, http.StatusBadRequest, "no_current_war", "no active or scheduled war found")
			return
		}

		id, err := strconv.ParseInt(warIDStr, 10, 64)
		if err != nil {
			h.writeError(w, http.StatusInternalServerError, "internal_error", "bad war id in redis")
			return
		}
		targetWarID = id
	}

	if targetWarID == 0 {
		h.writeError(w, http.StatusBadRequest, "invalid_war_id", "could not determine war id")
		return
	}

	// 4. Rate Limiting (IP & User)
	ip := r.RemoteAddr // naive, in prod use X-Forwarded-For if behind proxy
	// User Rate Limit: 1 request per 2 seconds
	// IP Rate Limit: 5 requests per 10 seconds
	if err := h.checkRateLimits(ctx, userID, ip, "join"); err != nil {
		h.logger.Warn("join rate limit exceeded", "user_id", userID, "ip", ip)
		h.writeError(w, http.StatusTooManyRequests, "rate_limit", "too many requests")
		return
	}

	// 5. Validate War Status & Start Time
	metaKey := rediskeys.WarMetaKey(targetWarID)
	meta, err := h.redis.HGetAll(ctx, metaKey).Result()
	if err != nil || len(meta) == 0 {
		h.logger.Warn("join war not found", "war_id", targetWarID, "user_id", userID)
		h.writeError(w, http.StatusNotFound, "war_not_found", "war does not exist")
		return
	}

	status := meta["status"]
	startAtUnix, _ := strconv.ParseInt(meta["start_at"], 10, 64)
	startAt := time.Unix(startAtUnix, 0).UTC()
	now := time.Now().UTC()

	// Strict check: Must be "scheduled" AND start_at > now
	// User rule says: "Reject join if now >= start_at"
	if now.After(startAt) || now.Equal(startAt) {
		h.logger.Info("join rejected: already started", "war_id", targetWarID, "user_id", userID)
		h.writeError(w, http.StatusConflict, "war_not_joinable", "war already started")
		return
	}

	if status != domain.WarStatusScheduled {
		h.logger.Info("join rejected: invalid status", "war_id", targetWarID, "status", status, "user_id", userID)
		h.writeError(w, http.StatusConflict, "war_not_joinable", "war is "+status)
		return
	}

	var groupID *int64
	if req.GroupChatID != 0 {
		if req.GroupToken == "" || !verifyGroupToken(req.GroupChatID, req.GroupToken) {
			h.writeError(w, http.StatusForbidden, "invalid_group_token", "group token is invalid")
			return
		}
		group, err := h.groupsRepo.UpsertByTelegramChatID(ctx, req.GroupChatID, "", nil)
		if err != nil {
			h.logger.Error("join group upsert failed", "error", err, "group_chat_id", req.GroupChatID)
			h.writeError(w, http.StatusInternalServerError, "db_error", "failed to attach group")
			return
		}
		groupID = &group.ID
	}

	// 6. Execute Entry Logic
	today := time.Now().UTC().Format("2006-01-02")
	partKey := rediskeys.WarParticipantsKey(targetWarID)
	freeKey := rediskeys.UserFreeAttemptKey(userID, today)

	entryType := "free"
	usedFreeKey := false
	hasPass, err := h.entitlementsRepo.HasActive(ctx, userID, "pass_24h")
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "db_error", "failed to check pass")
		return
	}

	if hasPass {
		entryType = "pass"
		if err := h.redis.SAdd(ctx, partKey, userIDStr).Err(); err != nil {
			h.writeError(w, http.StatusInternalServerError, "redis_error", "failed to add participant")
			return
		}
	} else {
		res, err := h.redis.Eval(ctx, joinWarLuaScript, []string{partKey, freeKey}, userIDStr, 172800).Int()
		if err != nil {
			h.logger.Error("join redis error", "error", err, "war_id", targetWarID)
			h.writeError(w, http.StatusInternalServerError, "redis_error", err.Error())
			return
		}

		switch res {
		case 1:
			h.respondWithExistingOrNewSession(w, r, targetWarID, userID, entryType, groupID, "already_joined")
			return
		case 2:
			consumed, err := h.entitlementsRepo.ConsumeCredit(ctx, userID)
			if err != nil {
				h.logger.Error("join paid credit check error", "error", err)
				h.writeError(w, http.StatusInternalServerError, "db_error", "failed to check entitlements")
				return
			}
			if !consumed {
				h.writeError(w, http.StatusForbidden, "daily_limit_reached", "daily free attempt already used")
				return
			}
			entryType = "paid"
			if err := h.redis.SAdd(ctx, partKey, userIDStr).Err(); err != nil {
				_ = h.entitlementsRepo.AddCredits(ctx, userID, 1)
				h.writeError(w, http.StatusInternalServerError, "redis_error", "failed to add participant")
				return
			}
		case 0:
			usedFreeKey = true
		default:
			h.writeError(w, http.StatusInternalServerError, "unknown_error", "unexpected redis response")
			return
		}
	}

	if err := h.entriesRepo.CreateEntry(ctx, targetWarID, userID, entryType); err != nil {
		if errors.Is(err, repo.ErrDuplicateEntry) {
			if entryType == "paid" {
				_ = h.entitlementsRepo.AddCredits(ctx, userID, 1)
			}
			h.respondWithExistingOrNewSession(w, r, targetWarID, userID, entryType, groupID, "already_joined")
			return
		}
		h.logger.Error("join db error, rolling back", "error", err, "war_id", targetWarID)
		h.redis.SRem(ctx, partKey, userIDStr)
		if usedFreeKey {
			h.redis.Del(ctx, freeKey)
		}
		if entryType == "paid" {
			_ = h.entitlementsRepo.AddCredits(ctx, userID, 1)
		}
		h.writeError(w, http.StatusInternalServerError, "db_error", "failed to persist entry")
		return
	}

	token, err := randomToken(24)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "token_error", "failed to create session")
		return
	}
	session, err := h.sessionsRepo.Create(ctx, targetWarID, userID, token, entryType, groupID)
	if err != nil {
		h.logger.Error("join session error", "error", err, "war_id", targetWarID, "user_id", userID)
		h.writeError(w, http.StatusInternalServerError, "db_error", "failed to create session")
		return
	}
	if groupID != nil {
		_ = h.groupsRepo.AddWarEntry(ctx, targetWarID, *groupID, userID)
	}
	if err := h.cacheSession(ctx, session); err != nil {
		h.logger.Warn("join session cache failed", "error", err, "session_id", session.SessionToken)
	}

	credits, _ := h.entitlementsRepo.GetCredits(ctx, userID)
	h.logger.Info("join success", "war_id", targetWarID, "user_id", userID, "type", entryType)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"ok":          true,
		"war_id":      targetWarID,
		"entry_type":  session.EntryType,
		"session_id":  session.SessionToken,
		"server_time": time.Now().UTC().Format(time.RFC3339),
		"credits":     credits,
		"has_pass":    hasPass,
		"group_id":    groupID,
		"message":     "joined",
	})
}

func (h *WarHandler) respondWithExistingOrNewSession(w http.ResponseWriter, r *http.Request, warID, userID int64, entryType string, groupID *int64, message string) {
	ctx := r.Context()
	session, found, err := h.sessionsRepo.GetByWarUser(ctx, warID, userID)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "db_error", "failed to load existing session")
		return
	}
	if !found {
		token, err := randomToken(24)
		if err != nil {
			h.writeError(w, http.StatusInternalServerError, "token_error", "failed to create session")
			return
		}
		session, err = h.sessionsRepo.Create(ctx, warID, userID, token, entryType, groupID)
		if err != nil {
			h.writeError(w, http.StatusInternalServerError, "db_error", "failed to create session")
			return
		}
	} else if groupID != nil && session.GroupID == nil {
		session, err = h.sessionsRepo.AttachGroupIfMissing(ctx, session.SessionToken, *groupID)
		if err != nil {
			h.writeError(w, http.StatusInternalServerError, "db_error", "failed to attach group to session")
			return
		}
	}
	if groupID != nil {
		_ = h.groupsRepo.AddWarEntry(ctx, warID, *groupID, userID)
	}
	_ = h.cacheSession(ctx, session)
	credits, _ := h.entitlementsRepo.GetCredits(ctx, userID)
	hasPass, _ := h.entitlementsRepo.HasActive(ctx, userID, "pass_24h")
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":          true,
		"war_id":      warID,
		"entry_type":  session.EntryType,
		"session_id":  session.SessionToken,
		"server_time": time.Now().UTC().Format(time.RFC3339),
		"credits":     credits,
		"has_pass":    hasPass,
		"group_id":    session.GroupID,
		"message":     message,
	})
}

func (h *WarHandler) cacheSession(ctx context.Context, session *repo.WarSession) error {
	groupID := ""
	if session.GroupID != nil {
		groupID = strconv.FormatInt(*session.GroupID, 10)
	}
	pipe := h.redis.Pipeline()
	pipe.HSet(ctx, rediskeys.WarSessionKey(session.SessionToken), map[string]interface{}{
		"war_id":                 session.WarID,
		"user_id":                session.UserID,
		"entry_type":             session.EntryType,
		"group_id":               groupID,
		"tap_total":              session.TapTotal,
		"last_seq":               session.LastSeq,
		"last_client_elapsed_ms": session.LastClientElapsedMS,
		"suspicious_score":       session.SuspiciousScore,
		"finalized":              "0",
	})
	pipe.Expire(ctx, rediskeys.WarSessionKey(session.SessionToken), 24*time.Hour)
	_, err := pipe.Exec(ctx)
	return err
}
