// Package domain содержит доменные типы, общие для всех слоёв сервиса.
package domain

import "time"

// OrderStatus — статус обработки заказа в системе лояльности.
type OrderStatus string

// Возможные статусы заказа.
const (
	OrderStatusNew        OrderStatus = "NEW"
	OrderStatusProcessing OrderStatus = "PROCESSING"
	OrderStatusInvalid    OrderStatus = "INVALID"
	OrderStatusProcessed  OrderStatus = "PROCESSED"
)

// User представляет зарегистрированного пользователя.
type User struct {
	ID           int64
	Login        string
	PasswordHash string
	CreatedAt    time.Time
}

// Order представляет загруженный пользователем номер заказа.
type Order struct {
	Number     string
	UserID     int64
	Status     OrderStatus
	Accrual    *float64
	UploadedAt time.Time
}

// Balance представляет текущий баланс пользователя.
type Balance struct {
	Current   float64
	Withdrawn float64
}

// Withdrawal представляет факт списания баллов в счёт оплаты заказа.
type Withdrawal struct {
	ID          int64
	UserID      int64
	OrderNumber string
	Sum         float64
	ProcessedAt time.Time
}
