package handlers

import (
	"context"
	"testing"
	"time"

	"global-tap-war/services/api/internal/rediskeys"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestJoinWarLuaScript(t *testing.T) {
	s := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{
		Addr: s.Addr(),
	})
	ctx := context.Background()

	userID := int64(100)
	warID := int64(999)
	today := time.Now().UTC().Format("2006-01-02")

	partKey := rediskeys.WarParticipantsKey(warID)
	freeKey := rediskeys.UserFreeAttemptKey(userID, today)
	expiry := 100 // seconds

	// 1. Success Case
	res, err := rdb.Eval(ctx, joinWarLuaScript, []string{partKey, freeKey}, userID, expiry).Int()
	if err != nil {
		t.Fatalf("script failed: %v", err)
	}
	if res != 0 {
		t.Errorf("expected 0 (success), got %d", res)
	}

	// Verify keys
	if !s.Exists(freeKey) {
		t.Error("expected free key to be set")
	}
	isMember, _ := s.IsMember(partKey, "100")
	if !isMember {
		t.Error("expected user in participants set")
	}

	// 2. Already Joined (Same War)
	res, err = rdb.Eval(ctx, joinWarLuaScript, []string{partKey, freeKey}, userID, expiry).Int()
	if err != nil {
		t.Fatalf("script failed: %v", err)
	}
	if res != 1 {
		// Wait, script checks participants FIRST (return 1)
		// OR free key (return 2).
		// Since we set free key in step 1, it might return 2 if we check free key first.
		// Let's check script order:
		// if SISMEMBER return 1
		// if EXISTS free return 2
		// User 100 IS in SISMEMBER. So should return 1.
		t.Errorf("expected 1 (already joined), got %d", res)
	}

	// 3. Free Attempt Used (Different War)
	// User tries to join war 888. NOT in participants. BUT free key exists.
	warID2 := int64(888)
	partKey2 := rediskeys.WarParticipantsKey(warID2)

	res, err = rdb.Eval(ctx, joinWarLuaScript, []string{partKey2, freeKey}, userID, expiry).Int()
	if err != nil {
		t.Fatalf("script failed: %v", err)
	}
	if res != 2 {
		t.Errorf("expected 2 (free used), got %d", res)
	}
}
