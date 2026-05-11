package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Linar2401/go-musthave-diploma-tpl/internal/auth"
	"github.com/Linar2401/go-musthave-diploma-tpl/internal/storage"
	"go.uber.org/zap"
)

// credentials — тело запроса для регистрации и логина.
type credentials struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

func decodeCredentials(r *http.Request) (*credentials, error) {
	var c credentials
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		return nil, err
	}
	if c.Login == "" || c.Password == "" {
		return nil, errors.New("login and password are required")
	}
	return &c, nil
}

// Register — POST /api/user/register.
func (h *Handlers) Register(w http.ResponseWriter, r *http.Request) {
	c, err := decodeCredentials(r)
	if err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	hash, err := auth.HashPassword(c.Password)
	if err != nil {
		h.logger.Error("hash password", zap.Error(err))
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	user, err := h.storage.CreateUser(r.Context(), c.Login, hash)
	if err != nil {
		if errors.Is(err, storage.ErrLoginTaken) {
			http.Error(w, "login already taken", http.StatusConflict)
			return
		}
		h.logger.Error("create user", zap.Error(err))
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	h.issueToken(w, user.ID)
}

// Login — POST /api/user/login.
func (h *Handlers) Login(w http.ResponseWriter, r *http.Request) {
	c, err := decodeCredentials(r)
	if err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	user, err := h.storage.UserByLogin(r.Context(), c.Login)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			http.Error(w, "invalid credentials", http.StatusUnauthorized)
			return
		}
		h.logger.Error("get user", zap.Error(err))
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if !auth.CheckPassword(user.PasswordHash, c.Password) {
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
		return
	}
	h.issueToken(w, user.ID)
}

func (h *Handlers) issueToken(w http.ResponseWriter, userID int64) {
	token, err := h.auth.Issue(userID)
	if err != nil {
		h.logger.Error("issue token", zap.Error(err))
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Authorization", "Bearer "+token)
	w.WriteHeader(http.StatusOK)
}
