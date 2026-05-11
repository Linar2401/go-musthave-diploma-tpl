// Package storage инкапсулирует доступ к PostgreSQL.
//
// Все методы безопасны для конкурентного использования; конкурентность
// обеспечивается пулом соединений pgxpool.
package storage

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Ошибки бизнес-уровня, возвращаемые методами хранилища.
var (
	// ErrNotFound — запрошенная сущность отсутствует в БД.
	ErrNotFound = errors.New("not found")
	// ErrLoginTaken — логин уже занят.
	ErrLoginTaken = errors.New("login already taken")
	// ErrOrderOwnedByOther — заказ уже загружен другим пользователем.
	ErrOrderOwnedByOther = errors.New("order owned by another user")
	// ErrOrderAlreadyUploaded — заказ уже загружен текущим пользователем.
	ErrOrderAlreadyUploaded = errors.New("order already uploaded by user")
	// ErrInsufficientFunds — на счёте недостаточно баллов для списания.
	ErrInsufficientFunds = errors.New("insufficient funds")
)

// Storage — обёртка над пулом соединений PostgreSQL.
type Storage struct {
	pool *pgxpool.Pool
}

// New создаёт пул соединений и проверяет доступность БД.
func New(ctx context.Context, dsn string) (*Storage, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Storage{pool: pool}, nil
}

// Close закрывает пул соединений.
func (s *Storage) Close() {
	s.pool.Close()
}
