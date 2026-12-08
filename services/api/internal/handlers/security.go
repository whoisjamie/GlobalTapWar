package handlers

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"
)

func randomToken(bytesLen int) (string, error) {
	b := make([]byte, bytesLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func internalSecret() (string, bool) {
	if v := os.Getenv("INTERNAL_API_SECRET"); v != "" {
		return v, true
	}
	if v := os.Getenv("TELEGRAM_SECRET_TOKEN"); v != "" {
		return v, true
	}
	return "", false
}

func requireInternalSecret(w http.ResponseWriter, r *http.Request) bool {
	expected, ok := internalSecret()
	if !ok {
		http.Error(w, "internal secret is not configured", http.StatusInternalServerError)
		return false
	}
	provided := r.Header.Get("X-Internal-Secret")
	if provided == "" {
		provided = r.Header.Get("X-Telegram-Bot-Api-Secret-Token")
	}
	if !hmac.Equal([]byte(provided), []byte(expected)) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return false
	}
	return true
}

func groupToken(chatID int64) (string, bool) {
	secret, ok := internalSecret()
	if !ok {
		return "", false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(chatID, 10)))
	return hex.EncodeToString(mac.Sum(nil)), true
}

func verifyGroupToken(chatID int64, token string) bool {
	expected, ok := groupToken(chatID)
	return ok && hmac.Equal([]byte(token), []byte(expected))
}

func isAdminTelegramID(telegramUserID int64) bool {
	raw := os.Getenv("ADMIN_TELEGRAM_IDS")
	if raw == "" {
		return false
	}
	for _, part := range strings.Split(raw, ",") {
		v, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
		if err == nil && v == telegramUserID {
			return true
		}
	}
	return false
}

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
