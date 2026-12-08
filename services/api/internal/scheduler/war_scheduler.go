package scheduler

import (
	"context"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	"global-tap-war/services/api/internal/domain"
	"global-tap-war/services/api/internal/rediskeys"
	"global-tap-war/services/api/internal/repo"
)

type WarScheduler struct {
	db       *repo.Wars
	redis    *redis.Client
	logger   *slog.Logger
	stopChan chan struct{}

	// simple state cache to reduce redis writes
	lastCurrentID     int64
	lastCurrentStatus string
	lastNextID        int64
	lastNextStatus    string
}

func NewWarScheduler(db *repo.Wars, rdb *redis.Client, logger *slog.Logger) *WarScheduler {
	return &WarScheduler{
		db:     db,
		redis:  rdb,
		logger: logger,
	}
}

func (s *WarScheduler) Start() {
	s.stopChan = make(chan struct{})
	go s.runLoop()
}

func (s *WarScheduler) Stop() {
	close(s.stopChan)
}

func (s *WarScheduler) runLoop() {
	// Run more frequently to handle transitions accurately
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	// Initial check
	s.tick(context.Background())

	for {
		select {
		case <-s.stopChan:
			return
		case <-ticker.C:
			s.tick(context.Background())
		}
	}
}

func (s *WarScheduler) tick(ctx context.Context) {
	now := time.Now().UTC()

	// 1. Ensure Upcoming Wars Exist
	// Policy: Next boundary and boundary after that
	nextBoundary := now.Truncate(domain.WarInterval).Add(domain.WarInterval)
	nextNextBoundary := nextBoundary.Add(domain.WarInterval)

	s.ensureWarExists(ctx, nextBoundary)
	s.ensureWarExists(ctx, nextNextBoundary)

	// 2. Lifecycle Transitions & State Resolution
	// We need to determine:
	// - Active War (if any)
	// - Next Scheduled War
	// And update DB status if needed.

	// Strategy: Load relevant wars around NOW.
	// We can use a broader query or just checking specific candidates.
	// Let's get "Latest Scheduled or Active" from DB as anchor.

	// Better: Get "Current" candidate.
	// Active war should be one where starts_at <= now < ends_at.
	// Scheduled war should be one where starts_at > now.

	var currentWar *repo.War
	var nextWar *repo.War

	// We scan DB for "Active" or Close "Scheduled".
	// Let's re-use GetLatestScheduledOrActiveGlobalWar but it might return a scheduled one if no active.
	candidate, found, err := s.db.GetLatestScheduledOrActiveGlobalWar(ctx)
	if err != nil {
		s.logger.Error("scheduler: db error", "error", err)
		return
	}

	if found {
		// Process Candidate
		updatedC, _ := s.processWarLifecycle(ctx, candidate, now)
		candidate = updatedC

		switch candidate.Status {
		case domain.WarStatusActive:
			currentWar = candidate
		case domain.WarStatusScheduled:
			// It's coming up.
			// Is it the "current" focus? Yes, if no active war.
			currentWar = candidate
		case domain.WarStatusEnded:
			// If it ended, we need to find the NEXT one to be current.
			// (The query filtered ends_at > now-5m, so it shouldn't be long ended)
		}
	}

	// If currentWar is active, nextWar is the one after it (by start time).
	// If currentWar is scheduled, currentWar IS the focus. Next is the one after it.

	if currentWar != nil {
		// Find Next after Current
		cwStart := currentWar.StartsAt
		futures, err := s.db.GetFutureWars(ctx, cwStart, 1)
		if err == nil && len(futures) > 0 {
			nextWar = futures[0]
			// Ensure next war is scheduled (it should be)
			nw, _ := s.processWarLifecycle(ctx, nextWar, now)
			nextWar = nw
		}
	} else {
		// No current found? Maybe all ended?
		// We just ensured nextBoundary exists. It should be picked up.
		// Try fetching strictly future wars.
		futures, err := s.db.GetFutureWars(ctx, now, 2)
		if err == nil && len(futures) > 0 {
			currentWar = futures[0]
			if len(futures) > 1 {
				nextWar = futures[1]
			}
		}
	}

	// 3. Update Redis Pointers
	s.updateRedisPointers(ctx, currentWar, nextWar)
}

// processWarLifecycle checks if a war needs status update and persists it.
func (s *WarScheduler) processWarLifecycle(ctx context.Context, w *repo.War, now time.Time) (*repo.War, bool) {
	changed := false
	newStatus := w.Status

	switch w.Status {
	case domain.WarStatusScheduled:
		// scheduled -> active
		if !now.Before(w.StartsAt) && now.Before(w.EndsAt) {
			newStatus = domain.WarStatusActive
			changed = true
		} else if !now.Before(w.EndsAt) {
			// missed the window?
			newStatus = domain.WarStatusEnded
			changed = true
		}
	case domain.WarStatusActive:
		// active -> ended
		if !now.Before(w.EndsAt) {
			newStatus = domain.WarStatusEnded
			changed = true
		}
	}

	if changed {
		s.logger.Info("scheduler: updating status", "war_id", w.ID, "old", w.Status, "new", newStatus)
		if err := s.db.UpdateWarStatus(ctx, w.ID, newStatus); err != nil {
			s.logger.Error("scheduler: update status db failed", "error", err)
			return w, false
		}
		w.Status = newStatus
		// Update Redis Meta immediately
		s.updateWarMeta(ctx, w)
		return w, true
	}

	return w, false
}

func (s *WarScheduler) ensureWarExists(ctx context.Context, startAt time.Time) {
	_, found, _ := s.db.GetWarByStartAt(ctx, startAt)
	if !found {
		s.createWarForTime(ctx, startAt)
	}
}

func (s *WarScheduler) createWarForTime(ctx context.Context, startAt time.Time) (int64, *repo.War) {
	endAt := startAt.Add(domain.TapWindow)

	id, err := s.db.CreateWar(ctx, domain.WarTypeGlobal, domain.WarStatusScheduled, startAt, endAt)
	if err != nil {
		s.logger.Error("scheduler: failed to create war", "error", err)
		return 0, nil
	}
	s.logger.Info("scheduler: created new war", "id", id, "start", startAt)
	w := &repo.War{
		ID:       id,
		Type:     domain.WarTypeGlobal,
		Status:   domain.WarStatusScheduled,
		StartsAt: startAt,
		EndsAt:   endAt,
	}
	// Initial meta set
	s.updateWarMeta(ctx, w)
	return id, w
}

func (s *WarScheduler) updateWarMeta(ctx context.Context, w *repo.War) {
	metaKey := rediskeys.WarMetaKey(w.ID)
	pipe := s.redis.Pipeline()
	pipe.HSet(ctx, metaKey, map[string]interface{}{
		"start_at": w.StartsAt.Unix(),
		"end_at":   w.EndsAt.Unix(),
		"status":   w.Status,
		"type":     w.Type,
	})

	// TTL: max(10m, timeUntilEnd + 2h)
	timeLeft := time.Until(w.EndsAt)
	if timeLeft < 0 {
		timeLeft = 0
	}
	ttl := timeLeft + 2*time.Hour
	if ttl < 10*time.Minute {
		ttl = 10 * time.Minute
	}

	pipe.Expire(ctx, metaKey, ttl)

	_, err := pipe.Exec(ctx)
	if err != nil {
		s.logger.Error("scheduler: redis update meta failed", "error", err)
	}
}

func (s *WarScheduler) updateRedisPointers(ctx context.Context, current *repo.War, next *repo.War) {
	currID := int64(0)
	currStatus := ""
	if current != nil {
		currID = current.ID
		currStatus = current.Status
	}

	nextID := int64(0)
	nextStatus := ""
	if next != nil {
		nextID = next.ID
		nextStatus = next.Status
	}

	// Only update if changed (ID OR Status)
	if currID == s.lastCurrentID && currStatus == s.lastCurrentStatus &&
		nextID == s.lastNextID && nextStatus == s.lastNextStatus {
		return
	}

	pipe := s.redis.Pipeline()

	if current != nil {
		pipe.Set(ctx, rediskeys.CurrentWarKey(), current.ID, 0)
		// Ensure meta is fresh/exists
		s.updateWarMeta(ctx, current)
	} else {
		pipe.Del(ctx, rediskeys.CurrentWarKey())
	}

	if next != nil {
		pipe.Set(ctx, rediskeys.NextWarKey(), next.ID, 0)
		s.updateWarMeta(ctx, next)
	} else {
		pipe.Del(ctx, rediskeys.NextWarKey())
	}

	_, err := pipe.Exec(ctx)
	if err != nil {
		s.logger.Error("scheduler: update pointers failed", "error", err)
		return
	}

	s.lastCurrentID = currID
	s.lastCurrentStatus = currStatus
	s.lastNextID = nextID
	s.lastNextStatus = nextStatus
}
