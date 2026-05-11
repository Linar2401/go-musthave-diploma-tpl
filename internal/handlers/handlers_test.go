package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Linar2401/go-musthave-diploma-tpl/internal/auth"
	"github.com/Linar2401/go-musthave-diploma-tpl/internal/domain"
	"github.com/Linar2401/go-musthave-diploma-tpl/internal/storage"
	"go.uber.org/zap"
)

// fakeStorage — программируемая in-memory реализация интерфейса Storage.
// Поля представляют собой функции, которые тесты переопределяют по
// необходимости.
type fakeStorage struct {
	createUser     func(ctx context.Context, login, hash string) (*domain.User, error)
	userByLogin    func(ctx context.Context, login string) (*domain.User, error)
	createOrder    func(ctx context.Context, number string, userID int64) error
	ordersByUser   func(ctx context.Context, userID int64) ([]domain.Order, error)
	balance        func(ctx context.Context, userID int64) (*domain.Balance, error)
	withdraw       func(ctx context.Context, userID int64, order string, sum float64) error
	withdrawalList func(ctx context.Context, userID int64) ([]domain.Withdrawal, error)
}

func (f *fakeStorage) CreateUser(ctx context.Context, login, hash string) (*domain.User, error) {
	return f.createUser(ctx, login, hash)
}
func (f *fakeStorage) UserByLogin(ctx context.Context, login string) (*domain.User, error) {
	return f.userByLogin(ctx, login)
}
func (f *fakeStorage) CreateOrder(ctx context.Context, n string, u int64) error {
	return f.createOrder(ctx, n, u)
}
func (f *fakeStorage) OrdersByUser(ctx context.Context, u int64) ([]domain.Order, error) {
	return f.ordersByUser(ctx, u)
}
func (f *fakeStorage) Balance(ctx context.Context, u int64) (*domain.Balance, error) {
	return f.balance(ctx, u)
}
func (f *fakeStorage) Withdraw(ctx context.Context, u int64, o string, s float64) error {
	return f.withdraw(ctx, u, o, s)
}
func (f *fakeStorage) WithdrawalsByUser(ctx context.Context, u int64) ([]domain.Withdrawal, error) {
	return f.withdrawalList(ctx, u)
}

// testServer создаёт хендлеры и возвращает их роутер вместе с auth-менеджером.
func testServer(s Storage) (http.Handler, *auth.Manager) {
	authMgr := auth.NewManager("test-secret")
	h := New(s, authMgr, zap.NewNop())
	return h.Router(), authMgr
}

// do — удобный шорткат для выполнения тестового запроса.
func do(t *testing.T, h http.Handler, method, path, body, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func TestRegister_Success(t *testing.T) {
	fs := &fakeStorage{
		createUser: func(_ context.Context, login, _ string) (*domain.User, error) {
			if login != "alice" {
				t.Errorf("login=%s", login)
			}
			return &domain.User{ID: 1, Login: login, CreatedAt: time.Now()}, nil
		},
	}
	h, _ := testServer(fs)

	rr := do(t, h, http.MethodPost, "/api/user/register", `{"login":"alice","password":"x"}`, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d", rr.Code)
	}
	if !strings.HasPrefix(rr.Header().Get("Authorization"), "Bearer ") {
		t.Fatalf("Authorization header missing: %q", rr.Header().Get("Authorization"))
	}
}

func TestRegister_BadJSON(t *testing.T) {
	h, _ := testServer(&fakeStorage{})
	rr := do(t, h, http.MethodPost, "/api/user/register", "not-json", "")
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestRegister_EmptyCredentials(t *testing.T) {
	h, _ := testServer(&fakeStorage{})
	rr := do(t, h, http.MethodPost, "/api/user/register", `{"login":"","password":""}`, "")
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestRegister_LoginTaken(t *testing.T) {
	fs := &fakeStorage{
		createUser: func(_ context.Context, _, _ string) (*domain.User, error) {
			return nil, storage.ErrLoginTaken
		},
	}
	h, _ := testServer(fs)
	rr := do(t, h, http.MethodPost, "/api/user/register", `{"login":"a","password":"b"}`, "")
	if rr.Code != http.StatusConflict {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestRegister_StorageError(t *testing.T) {
	fs := &fakeStorage{
		createUser: func(_ context.Context, _, _ string) (*domain.User, error) {
			return nil, errors.New("boom")
		},
	}
	h, _ := testServer(fs)
	rr := do(t, h, http.MethodPost, "/api/user/register", `{"login":"a","password":"b"}`, "")
	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestLogin_Success(t *testing.T) {
	hash, _ := auth.HashPassword("p")
	fs := &fakeStorage{
		userByLogin: func(_ context.Context, login string) (*domain.User, error) {
			return &domain.User{ID: 5, Login: login, PasswordHash: hash}, nil
		},
	}
	h, _ := testServer(fs)
	rr := do(t, h, http.MethodPost, "/api/user/login", `{"login":"alice","password":"p"}`, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestLogin_WrongPassword(t *testing.T) {
	hash, _ := auth.HashPassword("good")
	fs := &fakeStorage{
		userByLogin: func(_ context.Context, _ string) (*domain.User, error) {
			return &domain.User{ID: 1, PasswordHash: hash}, nil
		},
	}
	h, _ := testServer(fs)
	rr := do(t, h, http.MethodPost, "/api/user/login", `{"login":"a","password":"bad"}`, "")
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestLogin_UserNotFound(t *testing.T) {
	fs := &fakeStorage{
		userByLogin: func(_ context.Context, _ string) (*domain.User, error) {
			return nil, storage.ErrNotFound
		},
	}
	h, _ := testServer(fs)
	rr := do(t, h, http.MethodPost, "/api/user/login", `{"login":"a","password":"b"}`, "")
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestUploadOrder_AllStatuses(t *testing.T) {
	var nextErr error
	fs := &fakeStorage{
		createOrder: func(_ context.Context, _ string, _ int64) error { return nextErr },
	}
	h, mgr := testServer(fs)
	tok, _ := mgr.Issue(42)

	cases := []struct {
		name     string
		body     string
		setupErr error
		want     int
	}{
		{"no auth", "12345678903", nil, http.StatusUnauthorized},
		{"empty body", "", nil, http.StatusBadRequest},
		{"invalid luhn", "12345", nil, http.StatusUnprocessableEntity},
		{"accepted", "12345678903", nil, http.StatusAccepted},
		{"same user duplicate", "12345678903", storage.ErrOrderAlreadyUploaded, http.StatusOK},
		{"other user", "12345678903", storage.ErrOrderOwnedByOther, http.StatusConflict},
		{"internal", "12345678903", errors.New("boom"), http.StatusInternalServerError},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			nextErr = c.setupErr
			token := tok
			if c.name == "no auth" {
				token = ""
			}
			rr := do(t, h, http.MethodPost, "/api/user/orders", c.body, token)
			if rr.Code != c.want {
				t.Fatalf("status=%d, want %d", rr.Code, c.want)
			}
		})
	}
}

func TestListOrders(t *testing.T) {
	accrual := 500.0
	now := time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC)
	tests := []struct {
		name   string
		stub   func(int64) ([]domain.Order, error)
		want   int
		expect string
	}{
		{
			name:   "empty",
			stub:   func(_ int64) ([]domain.Order, error) { return nil, nil },
			want:   http.StatusNoContent,
			expect: "",
		},
		{
			name: "with data",
			stub: func(_ int64) ([]domain.Order, error) {
				return []domain.Order{{Number: "1", Status: domain.OrderStatusProcessed, Accrual: &accrual, UploadedAt: now}}, nil
			},
			want:   http.StatusOK,
			expect: `"accrual":500`,
		},
		{
			name:   "error",
			stub:   func(_ int64) ([]domain.Order, error) { return nil, errors.New("boom") },
			want:   http.StatusInternalServerError,
			expect: "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fs := &fakeStorage{ordersByUser: func(_ context.Context, u int64) ([]domain.Order, error) { return tc.stub(u) }}
			h, mgr := testServer(fs)
			tok, _ := mgr.Issue(1)
			rr := do(t, h, http.MethodGet, "/api/user/orders", "", tok)
			if rr.Code != tc.want {
				t.Fatalf("status=%d", rr.Code)
			}
			if tc.expect != "" && !strings.Contains(rr.Body.String(), tc.expect) {
				t.Fatalf("body=%s", rr.Body.String())
			}
		})
	}
}

func TestBalance(t *testing.T) {
	fs := &fakeStorage{
		balance: func(_ context.Context, _ int64) (*domain.Balance, error) {
			return &domain.Balance{Current: 100.5, Withdrawn: 42}, nil
		},
	}
	h, mgr := testServer(fs)
	tok, _ := mgr.Issue(1)
	rr := do(t, h, http.MethodGet, "/api/user/balance", "", tok)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d", rr.Code)
	}
	var got balanceResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Current != 100.5 || got.Withdrawn != 42 {
		t.Fatalf("got=%+v", got)
	}
}

func TestBalance_NoAuth(t *testing.T) {
	h, _ := testServer(&fakeStorage{})
	rr := do(t, h, http.MethodGet, "/api/user/balance", "", "")
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestWithdraw(t *testing.T) {
	cases := []struct {
		name string
		body string
		stub func(int64, string, float64) error
		want int
	}{
		{"ok", `{"order":"2377225624","sum":50}`, func(int64, string, float64) error { return nil }, http.StatusOK},
		{"invalid sum", `{"order":"2377225624","sum":0}`, nil, http.StatusUnprocessableEntity},
		{"invalid luhn", `{"order":"123","sum":50}`, nil, http.StatusUnprocessableEntity},
		{"bad json", `not-json`, nil, http.StatusBadRequest},
		{"insufficient", `{"order":"2377225624","sum":50}`, func(int64, string, float64) error { return storage.ErrInsufficientFunds }, http.StatusPaymentRequired},
		{"internal", `{"order":"2377225624","sum":50}`, func(int64, string, float64) error { return errors.New("x") }, http.StatusInternalServerError},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fs := &fakeStorage{withdraw: func(_ context.Context, u int64, o string, s float64) error {
				if c.stub != nil {
					return c.stub(u, o, s)
				}
				return nil
			}}
			h, mgr := testServer(fs)
			tok, _ := mgr.Issue(1)
			rr := do(t, h, http.MethodPost, "/api/user/balance/withdraw", c.body, tok)
			if rr.Code != c.want {
				t.Fatalf("status=%d, want %d", rr.Code, c.want)
			}
		})
	}
}

func TestWithdrawals(t *testing.T) {
	now := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	tests := []struct {
		name   string
		stub   func() ([]domain.Withdrawal, error)
		want   int
		expect string
	}{
		{"empty", func() ([]domain.Withdrawal, error) { return nil, nil }, http.StatusNoContent, ""},
		{"data", func() ([]domain.Withdrawal, error) {
			return []domain.Withdrawal{{OrderNumber: "2377225624", Sum: 50, ProcessedAt: now}}, nil
		}, http.StatusOK, `"sum":50`},
		{"error", func() ([]domain.Withdrawal, error) { return nil, errors.New("boom") }, http.StatusInternalServerError, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fs := &fakeStorage{withdrawalList: func(_ context.Context, _ int64) ([]domain.Withdrawal, error) {
				return tc.stub()
			}}
			h, mgr := testServer(fs)
			tok, _ := mgr.Issue(1)
			rr := do(t, h, http.MethodGet, "/api/user/withdrawals", "", tok)
			if rr.Code != tc.want {
				t.Fatalf("status=%d", rr.Code)
			}
			if tc.expect != "" && !strings.Contains(rr.Body.String(), tc.expect) {
				t.Fatalf("body=%s", rr.Body.String())
			}
		})
	}
}
