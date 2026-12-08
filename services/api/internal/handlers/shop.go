package handlers

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"global-tap-war/services/api/internal/repo"
)

type ShopHandler struct {
	productsRepo *repo.Products
	logger       *slog.Logger
}

func NewShopHandler(productsRepo *repo.Products, logger *slog.Logger) *ShopHandler {
	return &ShopHandler{productsRepo: productsRepo, logger: logger}
}

func (h *ShopHandler) ListProducts(w http.ResponseWriter, r *http.Request) {
	products, err := h.productsRepo.ListActive(r.Context())
	if err != nil {
		h.logger.Error("shop products failed", "error", err)
		http.Error(w, "failed to load products", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"products": products,
	})
}
