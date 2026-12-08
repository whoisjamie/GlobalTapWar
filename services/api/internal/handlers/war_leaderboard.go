package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"global-tap-war/services/api/internal/middleware"
	"global-tap-war/services/api/internal/rediskeys"

	"github.com/redis/go-redis/v9"
)

type LeaderboardItem struct {
	Rank   int64  `json:"rank"`
	UserID string `json:"user_id"`
	Taps   int    `json:"taps"`
}

type LeaderboardResponse struct {
	WarID        int64             `json:"war_id"`
	TotalPlayers int64             `json:"total_players"`
	Items        []LeaderboardItem `json:"items"`
	Me           *LeaderboardItem  `json:"me"`
}

func (h *WarHandler) GetLeaderboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// 1. Parse War ID from path
	// Go 1.22 mux path value? NO, we are using Go 1.23 but in main.go we didn't specify path wildcard in HandleFunc yet.
	// We need to use "GET /api/war/{id}/leaderboard" pattern.
	warIDStr := r.PathValue("id")
	warID, err := strconv.ParseInt(warIDStr, 10, 64)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid_war_id", "war id must be an integer")
		return
	}

	// 2. Parse Limit
	limit := 50
	if l := r.URL.Query().Get("limit"); l != "" {
		if val, err := strconv.Atoi(l); err == nil {
			limit = val
		}
	}
	if limit > 100 {
		limit = 100
	}
	if limit < 1 {
		limit = 1
	}

	// 3. Optional Auth
	userID, _ := ctx.Value(middleware.ContextKeyUserID).(int64)
	userIDStr := ""
	if userID != 0 {
		userIDStr = strconv.FormatInt(userID, 10)
	}

	// 4. Redis Pipeline
	lbKey := rediskeys.WarLeaderboardKey(warID)
	groupID := int64(0)
	if rawGroupID := r.URL.Query().Get("group_id"); rawGroupID != "" {
		if parsed, err := strconv.ParseInt(rawGroupID, 10, 64); err == nil && parsed > 0 {
			groupID = parsed
			lbKey = rediskeys.WarGroupLeaderboardKey(warID, groupID)
		}
	}
	pipe := h.redis.Pipeline()

	// Range: ZREVRANGE WITHSCORES 0 limit-1
	rangeCmd := pipe.ZRevRangeWithScores(ctx, lbKey, 0, int64(limit-1))
	// Total: ZCARD
	cardCmd := pipe.ZCard(ctx, lbKey)

	var rankCmd *redis.IntCmd
	var scoreCmd *redis.FloatCmd

	if userIDStr != "" {
		rankCmd = pipe.ZRevRank(ctx, lbKey, userIDStr)
		scoreCmd = pipe.ZScore(ctx, lbKey, userIDStr)
	}

	_, err = pipe.Exec(ctx)
	if err != nil && err != redis.Nil {
		// Try to proceed if at least range worked?
		// Pipeline returns err if ANY failed.
		// Redis convention: check individual Cmd errors if pipe execution succeeded partially,
		// but usually piping with network error fails all.
		// If just ZREVRANK failed (user not found), it returns redis.Nil.
		// We handle individual errors below.
	}

	// 5. Construct Response
	// Total Players
	total, _ := cardCmd.Result()

	// Items
	itemsData, err := rangeCmd.Result()
	if err != nil {
		h.logger.Error("leaderboard: range failed", "error", err)
		h.writeError(w, http.StatusInternalServerError, "redis_error", "failed to fetch leaderboard")
		return
	}
	items := make([]LeaderboardItem, 0, len(itemsData))
	for i, z := range itemsData {
		// z.Member is interface{}, cast to string
		uid := fmt.Sprintf("%v", z.Member)
		items = append(items, LeaderboardItem{
			Rank:   int64(i + 1),
			UserID: uid,
			Taps:   int(z.Score),
		})
	}

	// Me
	var me *LeaderboardItem
	if userIDStr != "" {
		// Check rank err
		myRank0, errRank := rankCmd.Result()
		myScore, errScore := scoreCmd.Result()

		if errRank == nil && errScore == nil {
			me = &LeaderboardItem{
				Rank:   myRank0 + 1,
				UserID: userIDStr,
				Taps:   int(myScore),
			}
		}
	}

	resp := LeaderboardResponse{
		WarID:        warID,
		TotalPlayers: total,
		Items:        items,
		Me:           me,
	}
	if groupID > 0 {
		w.Header().Set("X-Group-Leaderboard", strconv.FormatInt(groupID, 10))
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}
