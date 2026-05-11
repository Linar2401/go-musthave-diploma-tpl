package accrual

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Linar2401/go-musthave-diploma-tpl/internal/domain"
	"go.uber.org/zap"
)

// WorkerStorage описывает методы хранилища, нужные воркеру.
// Использование интерфейса упрощает тестирование без БД.
type WorkerStorage interface {
	PendingOrders(ctx context.Context, limit int) ([]domain.Order, error)
	ApplyAccrual(ctx context.Context, number string, status domain.OrderStatus, accrual *float64) error
}

// pollBatchSize — сколько заказов берём в работу за один тик.
const pollBatchSize = 50

// workerCount — число параллельных воркеров, опрашивающих accrual.
const workerCount = 4

// pollInterval — пауза между тиками, если нет работы.
const pollInterval = 2 * time.Second

// Worker периодически опрашивает БД на предмет необработанных заказов и
// обновляет их статусы данными из accrual-системы.
type Worker struct {
	storage WorkerStorage
	client  *Client
	logger  *zap.Logger

	// pauseUntil содержит UnixNano времени, до которого опрос приостановлен
	// после получения 429. Доступ атомарный.
	pauseUntil atomic.Int64
}

// NewWorker создаёт нового воркера.
func NewWorker(s WorkerStorage, c *Client, logger *zap.Logger) *Worker {
	return &Worker{storage: s, client: c, logger: logger}
}

// Run запускает основной цикл воркера. Завершается при отмене ctx.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.tick(ctx)
		}
	}
}

func (w *Worker) tick(ctx context.Context) {
	if until := w.pauseUntil.Load(); until > 0 && time.Now().UnixNano() < until {
		return
	}

	orders, err := w.storage.PendingOrders(ctx, pollBatchSize)
	if err != nil {
		w.logger.Error("fetch pending orders", zap.Error(err))
		return
	}
	if len(orders) == 0 {
		return
	}

	jobs := make(chan domain.Order)
	var wg sync.WaitGroup
	for i := 0; i < workerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for o := range jobs {
				w.processOne(ctx, o)
			}
		}()
	}
	for _, o := range orders {
		select {
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			return
		case jobs <- o:
		}
	}
	close(jobs)
	wg.Wait()
}

func (w *Worker) processOne(ctx context.Context, o domain.Order) {
	resp, err := w.client.GetOrder(ctx, o.Number)
	if err != nil {
		var rl *ErrRateLimited
		if errors.As(err, &rl) {
			w.pauseUntil.Store(time.Now().Add(rl.RetryAfter).UnixNano())
			w.logger.Warn("accrual rate limited", zap.Duration("retry_after", rl.RetryAfter))
			return
		}
		if errors.Is(err, ErrNotRegistered) {
			return
		}
		w.logger.Error("accrual request failed", zap.String("order", o.Number), zap.Error(err))
		return
	}

	newStatus := mapStatus(resp.Status)
	if newStatus == o.Status && resp.Accrual == nil {
		return
	}
	if err := w.storage.ApplyAccrual(ctx, o.Number, newStatus, resp.Accrual); err != nil {
		w.logger.Error("apply accrual", zap.String("order", o.Number), zap.Error(err))
	}
}

// mapStatus переводит статус accrual-системы в доменный статус заказа.
func mapStatus(s AccrualStatus) domain.OrderStatus {
	switch s {
	case StatusProcessed:
		return domain.OrderStatusProcessed
	case StatusInvalid:
		return domain.OrderStatusInvalid
	case StatusProcessing:
		return domain.OrderStatusProcessing
	default:
		return domain.OrderStatusNew
	}
}
