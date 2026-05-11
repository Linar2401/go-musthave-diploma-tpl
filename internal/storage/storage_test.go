package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Linar2401/go-musthave-diploma-tpl/internal/domain"
)

// uniqueCounter гарантирует уникальные значения между тестами без чистки БД.
var uniqueCounter int64

func uniq(prefix string) string {
	n := atomic.AddInt64(&uniqueCounter, 1)
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixNano(), n)
}

// luhnNumber возвращает уникальный Luhn-валидный номер заказа,
// чтобы тесты не конфликтовали ни друг с другом, ни с реальными данными в БД.
func luhnNumber() string {
	n := atomic.AddInt64(&uniqueCounter, 1)
	base := strconv.FormatInt(time.Now().UnixNano()+n*1_000_003, 10)
	sum := 0
	alt := true
	for i := len(base) - 1; i >= 0; i-- {
		d := int(base[i] - '0')
		if alt {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		alt = !alt
	}
	check := (10 - sum%10) % 10
	return base + strconv.Itoa(check)
}

// newTestStorage создаёт хранилище для интеграционных тестов.
// Тест пропускается, если переменная TEST_DATABASE_URI не задана.
func newTestStorage(t *testing.T) *Storage {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URI")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URI is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s, err := New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(s.Close)
	return s
}

func TestStorage_UserLifecycle(t *testing.T) {
	s := newTestStorage(t)
	ctx := context.Background()

	login := uniq("alice")
	u, err := s.CreateUser(ctx, login, "hash")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if u.ID == 0 {
		t.Fatal("user ID not set")
	}

	got, err := s.UserByLogin(ctx, login)
	if err != nil {
		t.Fatalf("UserByLogin: %v", err)
	}
	if got.ID != u.ID || got.Login != login {
		t.Errorf("got=%+v want id=%d login=%s", got, u.ID, login)
	}

	if _, err := s.CreateUser(ctx, login, "hash"); !errors.Is(err, ErrLoginTaken) {
		t.Fatalf("duplicate: want ErrLoginTaken, got %v", err)
	}

	if _, err := s.UserByLogin(ctx, uniq("ghost")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: want ErrNotFound, got %v", err)
	}
}

func TestStorage_OrdersLifecycle(t *testing.T) {
	s := newTestStorage(t)
	ctx := context.Background()

	u, _ := s.CreateUser(ctx, uniq("u"), "h")
	other, _ := s.CreateUser(ctx, uniq("u"), "h")

	order := luhnNumber()
	if err := s.CreateOrder(ctx, order, u.ID); err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}

	if err := s.CreateOrder(ctx, order, u.ID); !errors.Is(err, ErrOrderAlreadyUploaded) {
		t.Errorf("same user duplicate: %v", err)
	}
	if err := s.CreateOrder(ctx, order, other.ID); !errors.Is(err, ErrOrderOwnedByOther) {
		t.Errorf("other user: %v", err)
	}

	orders, err := s.OrdersByUser(ctx, u.ID)
	if err != nil {
		t.Fatalf("OrdersByUser: %v", err)
	}
	if len(orders) != 1 || orders[0].Number != order || orders[0].Status != domain.OrderStatusNew {
		t.Fatalf("orders=%+v", orders)
	}

	accrual := 90.0
	if err := s.ApplyAccrual(ctx, order, domain.OrderStatusProcessed, &accrual); err != nil {
		t.Fatalf("ApplyAccrual: %v", err)
	}

	bal, err := s.Balance(ctx, u.ID)
	if err != nil {
		t.Fatalf("Balance: %v", err)
	}
	if bal.Current != 90 || bal.Withdrawn != 0 {
		t.Errorf("balance=%+v", bal)
	}

	pending, err := s.PendingOrders(ctx, 10)
	if err != nil {
		t.Fatalf("PendingOrders: %v", err)
	}
	for _, p := range pending {
		if p.Number == order {
			t.Errorf("processed order in pending list: %s", p.Number)
		}
	}
}

func TestStorage_Withdraw(t *testing.T) {
	s := newTestStorage(t)
	ctx := context.Background()

	u, _ := s.CreateUser(ctx, uniq("u"), "h")
	withdrawOrder := luhnNumber()

	// Недостаточно средств.
	if err := s.Withdraw(ctx, u.ID, withdrawOrder, 10); !errors.Is(err, ErrInsufficientFunds) {
		t.Fatalf("empty balance withdraw: %v", err)
	}

	// Наполняем счёт через начисление.
	order := luhnNumber()
	if err := s.CreateOrder(ctx, order, u.ID); err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	accrual := 200.0
	if err := s.ApplyAccrual(ctx, order, domain.OrderStatusProcessed, &accrual); err != nil {
		t.Fatalf("ApplyAccrual: %v", err)
	}

	if err := s.Withdraw(ctx, u.ID, withdrawOrder, 50); err != nil {
		t.Fatalf("Withdraw: %v", err)
	}

	bal, _ := s.Balance(ctx, u.ID)
	if bal.Current != 150 || bal.Withdrawn != 50 {
		t.Errorf("balance after withdraw=%+v", bal)
	}

	wds, err := s.WithdrawalsByUser(ctx, u.ID)
	if err != nil {
		t.Fatalf("WithdrawalsByUser: %v", err)
	}
	if len(wds) != 1 || wds[0].Sum != 50 || wds[0].OrderNumber != withdrawOrder {
		t.Errorf("wds=%+v", wds)
	}
}

func TestStorage_PendingOrdersOrdering(t *testing.T) {
	s := newTestStorage(t)
	ctx := context.Background()

	u, _ := s.CreateUser(ctx, uniq("u"), "h")

	for _, n := range []string{luhnNumber(), luhnNumber()} {
		if err := s.CreateOrder(ctx, n, u.ID); err != nil {
			t.Fatalf("CreateOrder %s: %v", n, err)
		}
		// Гарантируем монотонно растущие uploaded_at между заказами.
		time.Sleep(10 * time.Millisecond)
	}

	pending, err := s.PendingOrders(ctx, 100)
	if err != nil {
		t.Fatalf("PendingOrders: %v", err)
	}
	if len(pending) < 2 {
		t.Fatalf("expected >=2 pending orders, got %d", len(pending))
	}
	// Должны быть отсортированы по возрастанию uploaded_at.
	for i := 1; i < len(pending); i++ {
		if pending[i].UploadedAt.Before(pending[i-1].UploadedAt) {
			t.Errorf("pending not sorted ascending: %v", pending)
			break
		}
	}
}
