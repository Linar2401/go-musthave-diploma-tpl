// Package auth реализует хэширование паролей и выдачу/проверку JWT-токенов.
package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// TokenTTL — время жизни выпускаемых токенов.
const TokenTTL = 24 * time.Hour

// Manager выпускает и валидирует JWT-токены.
type Manager struct {
	secret []byte
}

// NewManager создаёт менеджер токенов с заданным секретом.
func NewManager(secret string) *Manager {
	return &Manager{secret: []byte(secret)}
}

// HashPassword хэширует пароль bcrypt-ом.
func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(b), err
}

// CheckPassword проверяет соответствие пароля сохранённому хэшу.
func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// Claims — содержимое JWT-токена.
type Claims struct {
	UserID int64 `json:"uid"`
	jwt.RegisteredClaims
}

// Issue выпускает токен для указанного пользователя.
func (m *Manager) Issue(userID int64) (string, error) {
	now := time.Now()
	claims := &Claims{
		UserID: userID,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(TokenTTL)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(m.secret)
}

// Parse разбирает и валидирует токен, возвращая идентификатор пользователя.
func (m *Manager) Parse(tokenString string) (int64, error) {
	claims := &Claims{}
	tok, err := jwt.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return m.secret, nil
	})
	if err != nil {
		return 0, err
	}
	if !tok.Valid {
		return 0, errors.New("invalid token")
	}
	return claims.UserID, nil
}
