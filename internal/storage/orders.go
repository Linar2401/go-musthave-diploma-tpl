package storage

import (
	"context"
	"errors"

	"github.com/Linar2401/go-musthave-diploma-tpl/internal/domain"
	"github.com/jackc/pgx/v5"
)

// CreateOrder регистрирует новый заказ для указанного пользователя.
// Возможные результаты:
//   - nil — заказ создан;
//   - ErrOrderAlreadyUploaded — этот же пользователь уже загружал этот заказ;
//   - ErrOrderOwnedByOther — заказ загружен другим пользователем.
func (s *Storage) CreateOrder(ctx context.Context, number string, userID int64) error {
	var existingUserID int64
	err := s.pool.QueryRow(ctx,
		`SELECT user_id FROM orders WHERE number = $1`, number,
	).Scan(&existingUserID)
	if err == nil {
		if existingUserID == userID {
			return ErrOrderAlreadyUploaded
		}
		return ErrOrderOwnedByOther
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}

	_, err = s.pool.Exec(ctx,
		`INSERT INTO orders (number, user_id, status) VALUES ($1, $2, 'NEW')`,
		number, userID,
	)
	return err
}

// OrdersByUser возвращает заказы пользователя в порядке от самых новых
// к самым старым.
func (s *Storage) OrdersByUser(ctx context.Context, userID int64) ([]domain.Order, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT number, user_id, status, accrual, uploaded_at
		 FROM orders WHERE user_id = $1 ORDER BY uploaded_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []domain.Order
	for rows.Next() {
		var o domain.Order
		var status string
		if err := rows.Scan(&o.Number, &o.UserID, &status, &o.Accrual, &o.UploadedAt); err != nil {
			return nil, err
		}
		o.Status = domain.OrderStatus(status)
		result = append(result, o)
	}
	return result, rows.Err()
}

// PendingOrders возвращает заказы, требующие опроса внешней accrual-системы.
// Лимит ограничивает размер пачки.
func (s *Storage) PendingOrders(ctx context.Context, limit int) ([]domain.Order, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT number, user_id, status, accrual, uploaded_at
		 FROM orders WHERE status IN ('NEW', 'PROCESSING')
		 ORDER BY uploaded_at ASC LIMIT $1`,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []domain.Order
	for rows.Next() {
		var o domain.Order
		var status string
		if err := rows.Scan(&o.Number, &o.UserID, &status, &o.Accrual, &o.UploadedAt); err != nil {
			return nil, err
		}
		o.Status = domain.OrderStatus(status)
		result = append(result, o)
	}
	return result, rows.Err()
}

// ApplyAccrual обновляет статус заказа и атомарно увеличивает баланс
// пользователя на величину accrual (если она положительна).
// Все изменения выполняются в одной транзакции.
func (s *Storage) ApplyAccrual(ctx context.Context, number string, status domain.OrderStatus, accrual *float64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var userID int64
	if err := tx.QueryRow(ctx,
		`SELECT user_id FROM orders WHERE number = $1 FOR UPDATE`, number,
	).Scan(&userID); err != nil {
		return err
	}

	if accrual != nil {
		if _, err := tx.Exec(ctx,
			`UPDATE orders SET status = $1, accrual = $2 WHERE number = $3`,
			string(status), *accrual, number,
		); err != nil {
			return err
		}
		if *accrual > 0 {
			if _, err := tx.Exec(ctx,
				`UPDATE balances SET current = current + $1 WHERE user_id = $2`,
				*accrual, userID,
			); err != nil {
				return err
			}
		}
	} else {
		if _, err := tx.Exec(ctx,
			`UPDATE orders SET status = $1 WHERE number = $2`,
			string(status), number,
		); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}
