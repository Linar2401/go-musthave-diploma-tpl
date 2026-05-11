package accrual

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/Linar2401/go-musthave-diploma-tpl/internal/domain"
	"go.uber.org/zap"
)

// fakeWorkerStorage — программируемый фейк WorkerStorage.
type fakeWorkerStorage struct {
	mu             sync.Mutex
	pending        []domain.Order
	pendingErr     error
	applied        []appliedCall
	applyErr       error
}

type appliedCall struct {
	number  string
	status  domain.OrderStatus
	accrual *float64
}

func (f *fakeWorkerStorage) PendingOrders(_ context.Context, _ int) ([]domain.Order, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.pendingErr != nil {
		return nil, f.pendingErr
	}
	out := f.pending
	f.pending = nil
	return out, nil
}

func (f *fakeWorkerStorage) ApplyAccrual(_ context.Context, n string, s domain.OrderStatus, a *float64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.applyErr != nil {
		return f.applyErr
	}
	f.applied = append(f.applied, appliedCall{number: n, status: s, accrual: a})
	return nil
}

func (f *fakeWorkerStorage) callsCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.applied)
}

func TestWorker_TickAppliesAccrual(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"order":"12345678903","status":"PROCESSED","accrual":42.5}`))
	}))
	defer srv.Close()

	fs := &fakeWorkerStorage{
		pending: []domain.Order{{Number: "12345678903", Status: domain.OrderStatusNew}},
	}
	w := NewWorker(fs, NewClient(srv.URL), zap.NewNop())
	w.tick(context.Background())

	if fs.callsCount() != 1 {
		t.Fatalf("ApplyAccrual called %d times", fs.callsCount())
	}
	call := fs.applied[0]
	if call.status != domain.OrderStatusProcessed {
		t.Errorf("status=%s", call.status)
	}
	if call.accrual == nil || *call.accrual != 42.5 {
		t.Errorf("accrual=%v", call.accrual)
	}
}

func TestWorker_TickSkipsWhenNotRegistered(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	fs := &fakeWorkerStorage{
		pending: []domain.Order{{Number: "1", Status: domain.OrderStatusNew}},
	}
	w := NewWorker(fs, NewClient(srv.URL), zap.NewNop())
	w.tick(context.Background())

	if fs.callsCount() != 0 {
		t.Fatalf("ApplyAccrual should not be called on 204, got %d", fs.callsCount())
	}
}

func TestWorker_TickHonorsRateLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()

	fs := &fakeWorkerStorage{
		pending: []domain.Order{{Number: "1", Status: domain.OrderStatusNew}},
	}
	w := NewWorker(fs, NewClient(srv.URL), zap.NewNop())
	w.tick(context.Background())

	// После 429 pauseUntil должен быть в будущем.
	if w.pauseUntil.Load() <= time.Now().UnixNano() {
		t.Fatal("pauseUntil not set after 429")
	}
	// Следующий тик должен пропустить запросы (pending не должен опустошаться).
	fs.pending = []domain.Order{{Number: "2", Status: domain.OrderStatusNew}}
	w.tick(context.Background())
	if fs.callsCount() != 0 {
		t.Fatalf("worker should pause after 429")
	}
}

func TestWorker_TickEmpty(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { t.Fatal("should not be called") }))
	defer srv.Close()

	fs := &fakeWorkerStorage{}
	w := NewWorker(fs, NewClient(srv.URL), zap.NewNop())
	w.tick(context.Background())
}

func TestWorker_RunStopsOnContext(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	w := NewWorker(&fakeWorkerStorage{}, NewClient(srv.URL), zap.NewNop())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop after cancel")
	}
}
