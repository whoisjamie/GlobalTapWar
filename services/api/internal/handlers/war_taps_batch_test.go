package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"global-tap-war/services/api/internal/rediskeys"
)

func TestTapBatchLuaScript(t *testing.T) {
	s := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: s.Addr()})
	ctx := context.Background()

	key := rediskeys.WarSessionKey("sess")
	if err := rdb.HSet(ctx, key, map[string]interface{}{
		"war_id":                 9,
		"user_id":                100,
		"tap_total":              0,
		"last_seq":               0,
		"last_client_elapsed_ms": 0,
		"suspicious_score":       0,
		"finalized":              "0",
	}).Err(); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	res, err := rdb.Eval(ctx, tapBatchLuaScript, []string{key}, "9", "100", 1, 12, 250, 150, 40, 0, 5500).Slice()
	if err != nil {
		t.Fatalf("eval batch: %v", err)
	}
	if redisInt(res, 0) != 0 || redisInt(res, 1) != 12 || redisInt(res, 2) != 1 {
		t.Fatalf("unexpected success response: %#v", res)
	}

	res, err = rdb.Eval(ctx, tapBatchLuaScript, []string{key}, "9", "100", 1, 12, 250, 150, 40, 0, 5500).Slice()
	if err != nil {
		t.Fatalf("eval duplicate: %v", err)
	}
	if redisInt(res, 0) != 4 {
		t.Fatalf("expected duplicate code 4, got %#v", res)
	}

	res, err = rdb.Eval(ctx, tapBatchLuaScript, []string{key}, "9", "100", 2, 200, 500, 150, 40, 0, 5500).Slice()
	if err != nil {
		t.Fatalf("eval invalid delta: %v", err)
	}
	if redisInt(res, 0) != 5 {
		t.Fatalf("expected invalid delta code 5, got %#v", res)
	}
}

func TestRequireInternalSecretFailsClosed(t *testing.T) {
	t.Setenv("INTERNAL_API_SECRET", "")
	t.Setenv("TELEGRAM_SECRET_TOKEN", "")

	req := httptest.NewRequest(http.MethodPost, "/internal", nil)
	rec := httptest.NewRecorder()

	if requireInternalSecret(rec, req) {
		t.Fatal("expected missing internal secret to fail closed")
	}
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

func TestRequireInternalSecretAcceptsConfiguredSecret(t *testing.T) {
	t.Setenv("INTERNAL_API_SECRET", "secret")
	t.Setenv("TELEGRAM_SECRET_TOKEN", "")

	req := httptest.NewRequest(http.MethodPost, "/internal", nil)
	req.Header.Set("X-Internal-Secret", "secret")
	rec := httptest.NewRecorder()

	if !requireInternalSecret(rec, req) {
		t.Fatal("expected configured internal secret to pass")
	}
}
