package storage

import (
	"context"
	"errors"

	"github.com/Linar2401/go-musthave-diploma-tpl/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// uniqueViolationCode — SQLSTATE для unique_violation.
const uniqueViolationCode = "23505"

// CreateUser создаёт нового пользователя с уже захэшированным паролем
// и инициализирует строку в таблице balances в одной транзакции.
// Возвращает ErrLoginTaken, если логин уже существует.
func (s *Storage) CreateUser(ctx context.Context, login, passwordHash string) (*domain.User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	u := &domain.User{Login: login, PasswordHash: passwordHash}
	err = tx.QueryRow(ctx,
		`INSERT INTO users (login, password_hash) VALUES ($1, $2) RETURNING id, created_at`,
		login, passwordHash,
	).Scan(&u.ID, &u.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode {
			return nil, ErrLoginTaken
		}
		return nil, err
	}

	if _, err := tx.Exec(ctx, `INSERT INTO balances (user_id) VALUES ($1)`, u.ID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return u, nil
}

// UserByLogin возвращает пользователя по логину или ErrNotFound.
func (s *Storage) UserByLogin(ctx context.Context, login string) (*domain.User, error) {
	u := &domain.User{}
	err := s.pool.QueryRow(ctx,
		`SELECT id, login, password_hash, created_at FROM users WHERE login = $1`,
		login,
	).Scan(&u.ID, &u.Login, &u.PasswordHash, &u.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return u, nil
}
