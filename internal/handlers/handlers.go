// Package handlers содержит HTTP-хендлеры сервиса лояльности и фабрику
// маршрутизатора.
package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/Linar2401/go-musthave-diploma-tpl/internal/auth"
	"github.com/Linar2401/go-musthave-diploma-tpl/internal/storage"
	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

// Handlers — обёртка над зависимостями HTTP-уровня.
type Handlers struct {
	storage *storage.Storage
	auth    *auth.Manager
	logger  *zap.Logger
}

// New создаёт набор хендлеров.
func New(s *storage.Storage, a *auth.Manager, logger *zap.Logger) *Handlers {
	return &Handlers{storage: s, auth: a, logger: logger}
}

// Router возвращает chi-роутер со всеми эндпоинтами сервиса.
func (h *Handlers) Router() http.Handler {
	r := chi.NewRouter()

	r.Post("/api/user/register", h.Register)
	r.Post("/api/user/login", h.Login)

	r.Group(func(r chi.Router) {
		r.Use(h.auth.Middleware)
		r.Post("/api/user/orders", h.UploadOrder)
		r.Get("/api/user/orders", h.ListOrders)
		r.Get("/api/user/balance", h.Balance)
		r.Post("/api/user/balance/withdraw", h.Withdraw)
		r.Get("/api/user/withdrawals", h.Withdrawals)
	})

	return r
}

// writeJSON сериализует payload и пишет его в ответ с указанным статусом.
func (h *Handlers) writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if payload == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		h.logger.Error("write json", zap.Error(err))
	}
}
