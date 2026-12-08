package telegramauth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"testing"
	"time"
)

func generateInitData(pairs map[string]string, botToken string) string {
	keys := make([]string, 0, len(pairs))
	for k := range pairs {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var sb strings.Builder
	for i, k := range keys {
		if i > 0 {
			sb.WriteByte('\n')
		}
		sb.WriteString(k)
		sb.WriteString("=")
		sb.WriteString(pairs[k])
	}
	dataCheckString := sb.String()

	skHmac := hmac.New(sha256.New, []byte("WebAppData"))
	skHmac.Write([]byte(botToken))
	secretKey := skHmac.Sum(nil)

	h := hmac.New(sha256.New, secretKey)
	h.Write([]byte(dataCheckString))
	hash := hex.EncodeToString(h.Sum(nil))

	v := url.Values{}
	for k, val := range pairs {
		v.Set(k, val)
	}
	// Warning: url.Values.Encode sorts keys, which puts hash in the middle.
	// We want to simulate the raw string often received, but for VerifyInitData parsing:
	// it parses standard Query params so order doesn't matter for parsing,
	// only the data-check-string reconstruction matters (which sorts keys excluding hash).
	v.Set("hash", hash)
	return v.Encode()
}

func TestVerifyInitData(t *testing.T) {
	token := "12345:TEST_TOKEN"
	validMaxAge := time.Hour

	t.Run("Valid", func(t *testing.T) {
		now := time.Now().UTC().Unix()
		pairs := map[string]string{
			"auth_date": fmt.Sprintf("%d", now),
			"user":      `{"id": 999, "first_name": "Test", "username": "testuser"}`,
			"query_id":  "AABBCC",
		}
		initData := generateInitData(pairs, token)

		claims, err := VerifyInitData(initData, token, validMaxAge)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if claims.TelegramUserID != 999 {
			t.Errorf("expected userID 999, got %d", claims.TelegramUserID)
		}
		if claims.Username != "testuser" {
			t.Errorf("expected username testuser, got %s", claims.Username)
		}
	})

	t.Run("Expired", func(t *testing.T) {
		old := time.Now().UTC().Add(-2 * time.Hour).Unix()
		pairs := map[string]string{
			"auth_date": fmt.Sprintf("%d", old),
			"user":      `{"id": 999}`,
		}
		initData := generateInitData(pairs, token)

		_, err := VerifyInitData(initData, token, validMaxAge)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if err != ErrTooOld {
			t.Errorf("expected ErrTooOld, got %v", err)
		}
	})

	t.Run("BadHash", func(t *testing.T) {
		now := time.Now().UTC().Unix()
		pairs := map[string]string{
			"auth_date": fmt.Sprintf("%d", now),
			"user":      `{"id": 999}`,
		}
		initData := generateInitData(pairs, token)
		// Tamper
		values, parseErr := url.ParseQuery(initData)
		if parseErr != nil {
			t.Fatalf("failed to parse generated initData: %v", parseErr)
		}
		values.Set("user", `{"id": 888}`)
		initData = values.Encode()

		_, err := VerifyInitData(initData, token, validMaxAge)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if err != ErrBadHash {
			t.Errorf("expected ErrBadHash, got %v", err)
		}
	})

	t.Run("InvalidHexHash", func(t *testing.T) {
		now := time.Now().UTC().Unix()
		pairs := map[string]string{
			"auth_date": fmt.Sprintf("%d", now),
			"user":      `{"id": 999}`,
		}
		initData := generateInitData(pairs, token)
		// Corrupt hash with non-hex char
		initData = strings.Replace(initData, "&hash=", "&hash=ZZZ", 1)

		_, err := VerifyInitData(initData, token, validMaxAge)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if err == ErrBadHash { // Should be ErrParse
			t.Errorf("expected ErrParse for invalid hex, got ErrBadHash")
		}
	})

	t.Run("MissingHash", func(t *testing.T) {
		initData := "auth_date=12345&user={}"
		_, err := VerifyInitData(initData, token, validMaxAge)
		if err != ErrMissingHash {
			t.Errorf("expected ErrMissingHash, got %v", err)
		}
	})
}
