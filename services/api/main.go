package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/lib/pq" // Standard postgres driver
	"github.com/redis/go-redis/v9"

	"global-tap-war/services/api/internal/handlers"
	"global-tap-war/services/api/internal/middleware"
	"global-tap-war/services/api/internal/repo"
	"global-tap-war/services/api/internal/scheduler"
)

type Response struct {
	OK      bool   `json:"ok,omitempty"`
	Service string `json:"service,omitempty"`
	Version string `json:"version,omitempty"`
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// Database Connection
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		logger.Error("DATABASE_URL is not set")
		os.Exit(1)
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		logger.Error("failed to open db", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		logger.Error("failed to ping db", "error", err)
		os.Exit(1)
	}

	// Redis Connection
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		logger.Error("REDIS_URL is not set")
		os.Exit(1)
	}
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		logger.Error("invalid redis url", "error", err)
		os.Exit(1)
	}
	rdb := redis.NewClient(opt)
	defer rdb.Close()

	// Repositories
	usersRepo := repo.NewUsers(db)
	warsRepo := repo.NewWars(db)
	entriesRepo := repo.NewWarEntries(db)
	resultsRepo := repo.NewWarResults(db)
	entitlementsRepo := repo.NewEntitlements(db)
	productsRepo := repo.NewProducts(db)
	paymentsRepo := repo.NewPayments(db)
	sessionsRepo := repo.NewWarSessions(db)
	groupsRepo := repo.NewGroups(db)
	adminRepo := repo.NewAdminRepo(db)

	// Scheduler
	warScheduler := scheduler.NewWarScheduler(warsRepo, rdb, logger)
	warScheduler.Start()
	defer warScheduler.Stop()

	// Handlers
	warHandler := handlers.NewWarHandler(rdb, entriesRepo, resultsRepo, usersRepo, entitlementsRepo, sessionsRepo, groupsRepo, logger)
	userHandler := handlers.NewUserHandler(usersRepo, resultsRepo, entitlementsRepo)
	internalHandler := handlers.NewInternalHandler(entitlementsRepo, productsRepo, paymentsRepo, groupsRepo, logger)
	shopHandler := handlers.NewShopHandler(productsRepo, logger)
	adminHandler := handlers.NewAdminHandler(adminRepo, productsRepo, paymentsRepo, logger)

	mux := http.NewServeMux()

	// GET /api/health
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(Response{OK: true, Service: "api"})
	})

	// GET /api/version
	mux.HandleFunc("GET /api/version", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(Response{Version: "0.1.0"})
	})

	// POST /api/internal/entitlements/add (Internal)
	mux.HandleFunc("POST /api/internal/entitlements/add", internalHandler.AddCredits)
	mux.HandleFunc("POST /api/internal/payments/telegram-success", internalHandler.TelegramPaymentSuccess)
	mux.HandleFunc("POST /api/internal/groups/register", internalHandler.RegisterGroup)

	// GET /api/war/current (Unprotected)
	mux.HandleFunc("GET /api/war/current", warHandler.GetCurrentWar)
	mux.HandleFunc("GET /api/shop/products", shopHandler.ListProducts)

	// GET /api/me-test (Protected)
	authMiddleware := middleware.TelegramWebAppAuth(usersRepo)
	optionalAuthMiddleware := middleware.TelegramWebAppAuthOptional(usersRepo)

	mux.Handle("GET /api/me-test", authMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID := r.Context().Value(middleware.ContextKeyUserID).(int64)
		telegramUserID := r.Context().Value(middleware.ContextKeyTelegramUserID).(int64)
		username := r.Context().Value(middleware.ContextKeyUsername).(string)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"ok":               true,
			"user_id":          userID,
			"telegram_user_id": telegramUserID,
			"username":         username,
		})
	})))

	// GET /api/user/me (Protected Profile)
	mux.Handle("GET /api/user/me", authMiddleware(http.HandlerFunc(userHandler.GetMe)))

	// GET /api/war/{id}/leaderboard (Public/Optional Auth)
	mux.Handle("GET /api/war/{id}/leaderboard", optionalAuthMiddleware(http.HandlerFunc(warHandler.GetLeaderboard)))

	// POST /api/war/join (Protected)
	mux.Handle("POST /api/war/join", authMiddleware(http.HandlerFunc(warHandler.JoinWar)))

	// POST /api/war/submit (Protected)
	mux.Handle("POST /api/war/submit", authMiddleware(http.HandlerFunc(warHandler.SubmitWar)))
	mux.Handle("POST /api/war/taps/batch", authMiddleware(http.HandlerFunc(warHandler.SubmitTapBatch)))

	// POST /api/payment/invoice (Protected)
	mux.Handle("POST /api/payment/invoice", authMiddleware(http.HandlerFunc(internalHandler.CreateInvoice)))

	mux.Handle("GET /api/admin/overview", authMiddleware(http.HandlerFunc(adminHandler.Overview)))
	mux.Handle("GET /api/admin/products", authMiddleware(http.HandlerFunc(adminHandler.Products)))
	mux.Handle("POST /api/admin/products", authMiddleware(http.HandlerFunc(adminHandler.Products)))
	mux.Handle("GET /api/admin/payments", authMiddleware(http.HandlerFunc(adminHandler.Payments)))
	mux.Handle("GET /api/admin/users", authMiddleware(http.HandlerFunc(adminHandler.Users)))
	mux.Handle("POST /api/admin/users/moderation", authMiddleware(http.HandlerFunc(adminHandler.ModerateUser)))
	mux.Handle("GET /api/admin/groups", authMiddleware(http.HandlerFunc(adminHandler.Groups)))
	mux.Handle("GET /api/admin/seasons", authMiddleware(http.HandlerFunc(adminHandler.Seasons)))
	mux.Handle("POST /api/admin/seasons", authMiddleware(http.HandlerFunc(adminHandler.Seasons)))
	mux.Handle("GET /api/admin/metrics", authMiddleware(http.HandlerFunc(adminHandler.Metrics)))
	mux.Handle("GET /api/admin/audit-logs", authMiddleware(http.HandlerFunc(adminHandler.AuditLogs)))

	srv := &http.Server{
		Addr:    ":" + port,
		Handler: mux,
	}

	// Server run context
	go func() {
		logger.Info("starting api service", "port", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server failed", "error", err)
			os.Exit(1)
		}
	}()

	// Graceful shutdown
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	logger.Info("shutting down api service")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("process forced to shutdown", "error", err)
	}

	logger.Info("api service exited")
}
