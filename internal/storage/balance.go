package storage

import (
	"context"
	"errors"

	"github.com/Linar2401/go-musthave-diploma-tpl/internal/domain"
	"github.com/jackc/pgx/v5"
)

// Balance возвращает текущий баланс пользователя.
func (s *Storage) Balance(ctx context.Context, userID int64) (*domain.Balance, error) {
	b := &domain.Balance{}
	err := s.pool.QueryRow(ctx,
		`SELECT current, withdrawn FROM balances WHERE user_id = $1`, userID,
	).Scan(&b.Current, &b.Withdrawn)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return b, nil
}

// Withdraw списывает sum баллов со счёта пользователя и регистрирует факт
// списания в одной транзакции. Возвращает ErrInsufficientFunds, если на
// счёте недостаточно баллов.
func (s *Storage) Withdraw(ctx context.Context, userID int64, orderNumber string, sum float64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var current float64
	if err := tx.QueryRow(ctx,
		`SELECT current FROM balances WHERE user_id = $1 FOR UPDATE`, userID,
	).Scan(&current); err != nil {
		return err
	}
	if current < sum {
		return ErrInsufficientFunds
	}

	if _, err := tx.Exec(ctx,
		`UPDATE balances SET current = current - $1, withdrawn = withdrawn + $1 WHERE user_id = $2`,
		sum, userID,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO withdrawals (user_id, order_number, sum) VALUES ($1, $2, $3)`,
		userID, orderNumber, sum,
	); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// WithdrawalsByUser возвращает выводы пользователя в порядке от самых новых
// к самым старым.
func (s *Storage) WithdrawalsByUser(ctx context.Context, userID int64) ([]domain.Withdrawal, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, user_id, order_number, sum, processed_at
		 FROM withdrawals WHERE user_id = $1 ORDER BY processed_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []domain.Withdrawal
	for rows.Next() {
		var w domain.Withdrawal
		if err := rows.Scan(&w.ID, &w.UserID, &w.OrderNumber, &w.Sum, &w.ProcessedAt); err != nil {
			return nil, err
		}
		result = append(result, w)
	}
	return result, rows.Err()
}
