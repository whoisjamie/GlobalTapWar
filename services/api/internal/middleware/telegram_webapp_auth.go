package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"

	"global-tap-war/services/api/internal/repo"
	"global-tap-war/services/api/internal/telegramauth"
)

type contextKey string

const (
	ContextKeyUserID         contextKey = "user_id"          // Database ID
	ContextKeyTelegramUserID contextKey = "telegram_user_id" // Telegram ID
	ContextKeyUsername       contextKey = "username"
)

// UsersRepo defines the minimal interface we need.
type UsersRepo interface {
	UpsertByTelegramID(ctx context.Context, telegramUserID int64, username string) (int64, error)
}

// TelegramWebAppAuth validates the init data and acts as a barrier.
// It also upserts the user into the database.
func TelegramWebAppAuth(usersRepo UsersRepo) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			initData := r.Header.Get("X-Telegram-Init-Data")
			if initData == "" {
				initData = r.URL.Query().Get("initData")
			}

			if initData == "" {
				writeUnauthorized(w, "missing init data")
				return
			}

			botToken := os.Getenv("BOT_TOKEN")
			if botToken == "" {
				http.Error(w, "server configuration error", http.StatusInternalServerError)
				return
			}

			// Verify data
			claims, err := telegramauth.VerifyInitData(initData, botToken, 24*time.Hour)
			if err != nil {
				writeUnauthorized(w, err.Error())
				return
			}

			// Upsert user
			// Note: We do this synchronously. For high load, this might be cached or async,
			// but explicitly requested to upsert here.
			dbID, err := usersRepo.UpsertByTelegramID(r.Context(), claims.TelegramUserID, claims.Username)
			if err != nil {
				// If DB is down, we probably fail the request
				http.Error(w, "internal database error", http.StatusInternalServerError)
				return
			}

			// Set Context
			ctx := context.WithValue(r.Context(), ContextKeyTelegramUserID, claims.TelegramUserID)
			ctx = context.WithValue(ctx, ContextKeyUsername, claims.Username)
			ctx = context.WithValue(ctx, ContextKeyUserID, dbID)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// TelegramWebAppAuthOptional attempts to authenticate but does not block if missing/invalid.
// It sets context keys if successful.
func TelegramWebAppAuthOptional(usersRepo *repo.Users) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			initData := r.Header.Get("X-Telegram-Init-Data")
			if initData == "" {
				initData = r.URL.Query().Get("initData")
			}
			if initData == "" {
				authHeader := r.Header.Get("Authorization")
				if authHeader == "" {
					next.ServeHTTP(w, r)
					return
				}
				parts := strings.SplitN(authHeader, " ", 2)
				if len(parts) != 2 || parts[0] != "tma" {
					next.ServeHTTP(w, r)
					return
				}
				initData = parts[1]
			}

			// Verify
			token := os.Getenv("BOT_TOKEN")
			if token == "" {
				next.ServeHTTP(w, r)
				return
			}
			payload, err := telegramauth.VerifyInitData(initData, token, 1*time.Hour)
			if err != nil {
				// Verification failed
				next.ServeHTTP(w, r)
				return
			}

			// Validate expiration
			if time.Since(payload.AuthDate) > 24*time.Hour {
				next.ServeHTTP(w, r)
				return
			}

			// Upsert user (get internal ID)
			id, err := usersRepo.UpsertByTelegramID(r.Context(), payload.TelegramUserID, payload.Username)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}

			ctx := context.WithValue(r.Context(), ContextKeyUserID, id)
			ctx = context.WithValue(ctx, ContextKeyTelegramUserID, payload.TelegramUserID)
			ctx = context.WithValue(ctx, ContextKeyUsername, payload.Username)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func writeUnauthorized(w http.ResponseWriter, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	json.NewEncoder(w).Encode(map[string]string{
		"error":   "unauthorized",
		"message": message,
	})
}
