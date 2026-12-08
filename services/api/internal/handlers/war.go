package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"global-tap-war/services/api/internal/rediskeys"
	"global-tap-war/services/api/internal/repo"
)

type WarHandler struct {
	redis            *redis.Client
	entriesRepo      *repo.WarEntries
	resultsRepo      *repo.WarResults
	usersRepo        *repo.Users
	entitlementsRepo *repo.Entitlements
	sessionsRepo     *repo.WarSessions
	groupsRepo       *repo.Groups
	logger           *slog.Logger
}

func NewWarHandler(rdb *redis.Client, entriesRepo *repo.WarEntries, resultsRepo *repo.WarResults, usersRepo *repo.Users, entitlementsRepo *repo.Entitlements, sessionsRepo *repo.WarSessions, groupsRepo *repo.Groups, logger *slog.Logger) *WarHandler {
	return &WarHandler{
		redis:            rdb,
		entriesRepo:      entriesRepo,
		resultsRepo:      resultsRepo,
		usersRepo:        usersRepo,
		entitlementsRepo: entitlementsRepo,
		sessionsRepo:     sessionsRepo,
		groupsRepo:       groupsRepo,
		logger:           logger,
	}
}

type WarDTO struct {
	WarID    int64  `json:"war_id"`
	Type     string `json:"type"`
	Status   string `json:"status"`
	StartsAt string `json:"starts_at"`
	EndsAt   string `json:"ends_at"`
}

func (h *WarHandler) GetCurrentWar(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	currentDTO := h.fetchWarFromRedisKey(ctx, rediskeys.CurrentWarKey())
	nextDTO := h.fetchWarFromRedisKey(ctx, rediskeys.NextWarKey())

	// If current is missing, we might want to try harder or just return nulls.
	// The scheduler is robust, so we assume Redis is eventually consistent.

	resp := map[string]interface{}{
		"server_time": time.Now().UTC().Format(time.RFC3339),
		"current_war": currentDTO,
		"next_war":    nextDTO,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func (h *WarHandler) fetchWarFromRedisKey(ctx context.Context, keyPtr string) *WarDTO {
	idStr, err := h.redis.Get(ctx, keyPtr).Result()
	if err != nil || idStr == "" {
		return nil
	}

	warID, _ := strconv.ParseInt(idStr, 10, 64)
	meta, err := h.redis.HGetAll(ctx, rediskeys.WarMetaKey(warID)).Result()
	if err != nil || len(meta) == 0 {
		return nil
	}

	startAtUnix, _ := strconv.ParseInt(meta["start_at"], 10, 64)
	endAtUnix, _ := strconv.ParseInt(meta["end_at"], 10, 64)

	return &WarDTO{
		WarID:    warID,
		Type:     meta["type"],
		Status:   meta["status"],
		StartsAt: time.Unix(startAtUnix, 0).UTC().Format(time.RFC3339),
		EndsAt:   time.Unix(endAtUnix, 0).UTC().Format(time.RFC3339),
	}
}

func (h *WarHandler) checkRateLimits(ctx context.Context, userID int64, ip, action string) error {
	pipe := h.redis.Pipeline()
	// User limit: 5 req / 2 sec (burst friendly)
	uKey := rediskeys.UserCooldownKey(userID, action)
	userLimit := pipe.Incr(ctx, uKey)
	pipe.Expire(ctx, uKey, 2*time.Second)

	// IP limit: 20 req / 10 sec
	ipKey := rediskeys.IPCooldownKey(ip, action)
	ipLimit := pipe.Incr(ctx, ipKey)
	pipe.Expire(ctx, ipKey, 10*time.Second)

	_, err := pipe.Exec(ctx)
	if err != nil {
		return err // fail open or close? fail close safe
	}

	if userLimit.Val() > 5 {
		return errors.New("user rate limit")
	}
	if ipLimit.Val() > 20 {
		return errors.New("ip rate limit")
	}
	return nil
}
