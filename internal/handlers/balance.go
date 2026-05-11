package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/Linar2401/go-musthave-diploma-tpl/internal/auth"
	"github.com/Linar2401/go-musthave-diploma-tpl/internal/luhn"
	"github.com/Linar2401/go-musthave-diploma-tpl/internal/storage"
	"go.uber.org/zap"
)

// balanceResponse — ответ GET /api/user/balance.
type balanceResponse struct {
	Current   float64 `json:"current"`
	Withdrawn float64 `json:"withdrawn"`
}

// withdrawRequest — тело запроса POST /api/user/balance/withdraw.
type withdrawRequest struct {
	Order string  `json:"order"`
	Sum   float64 `json:"sum"`
}

// withdrawalResponse — элемент ответа GET /api/user/withdrawals.
type withdrawalResponse struct {
	Order       string  `json:"order"`
	Sum         float64 `json:"sum"`
	ProcessedAt string  `json:"processed_at"`
}

// Balance — GET /api/user/balance.
func (h *Handlers) Balance(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	b, err := h.storage.Balance(r.Context(), userID)
	if err != nil {
		h.logger.Error("balance", zap.Error(err))
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	h.writeJSON(w, http.StatusOK, balanceResponse{Current: b.Current, Withdrawn: b.Withdrawn})
}

// Withdraw — POST /api/user/balance/withdraw.
func (h *Handlers) Withdraw(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var req withdrawRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if req.Sum <= 0 {
		http.Error(w, "invalid sum", http.StatusUnprocessableEntity)
		return
	}
	if !luhn.Valid(req.Order) {
		http.Error(w, "invalid order number", http.StatusUnprocessableEntity)
		return
	}

	err := h.storage.Withdraw(r.Context(), userID, req.Order, req.Sum)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusOK)
	case errors.Is(err, storage.ErrInsufficientFunds):
		http.Error(w, "insufficient funds", http.StatusPaymentRequired)
	default:
		h.logger.Error("withdraw", zap.Error(err))
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}

// Withdrawals — GET /api/user/withdrawals.
func (h *Handlers) Withdrawals(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	items, err := h.storage.WithdrawalsByUser(r.Context(), userID)
	if err != nil {
		h.logger.Error("list withdrawals", zap.Error(err))
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if len(items) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	out := make([]withdrawalResponse, 0, len(items))
	for _, it := range items {
		out = append(out, withdrawalResponse{
			Order:       it.OrderNumber,
			Sum:         it.Sum,
			ProcessedAt: it.ProcessedAt.Format(time.RFC3339),
		})
	}
	h.writeJSON(w, http.StatusOK, out)
}
