package accrual

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Linar2401/go-musthave-diploma-tpl/internal/domain"
)

func TestClientGetOrder_Processed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/orders/12345678903" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"order":"12345678903","status":"PROCESSED","accrual":500}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	resp, err := c.GetOrder(context.Background(), "12345678903")
	if err != nil {
		t.Fatalf("GetOrder: %v", err)
	}
	if resp.Status != StatusProcessed {
		t.Errorf("status=%s", resp.Status)
	}
	if resp.Accrual == nil || *resp.Accrual != 500 {
		t.Errorf("accrual=%v", resp.Accrual)
	}
}

func TestClientGetOrder_NoContent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	if _, err := c.GetOrder(context.Background(), "1"); !errors.Is(err, ErrNotRegistered) {
		t.Fatalf("want ErrNotRegistered, got %v", err)
	}
}

func TestClientGetOrder_RateLimited(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "5")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	_, err := c.GetOrder(context.Background(), "1")
	var rl *ErrRateLimited
	if !errors.As(err, &rl) {
		t.Fatalf("want ErrRateLimited, got %v", err)
	}
	if rl.RetryAfter.Seconds() != 5 {
		t.Errorf("RetryAfter=%s", rl.RetryAfter)
	}
}

func TestClientGetOrder_RateLimitedDefaultRetry(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	_, err := c.GetOrder(context.Background(), "1")
	var rl *ErrRateLimited
	if !errors.As(err, &rl) {
		t.Fatalf("want ErrRateLimited, got %v", err)
	}
	if rl.RetryAfter.Seconds() != 60 {
		t.Errorf("default RetryAfter=%s", rl.RetryAfter)
	}
}

func TestClientGetOrder_UnexpectedStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	if _, err := c.GetOrder(context.Background(), "1"); err == nil {
		t.Fatal("expected error on 500")
	}
}

func TestMapStatus(t *testing.T) {
	cases := map[AccrualStatus]domain.OrderStatus{
		StatusProcessed:  domain.OrderStatusProcessed,
		StatusInvalid:    domain.OrderStatusInvalid,
		StatusProcessing: domain.OrderStatusProcessing,
		StatusRegistered: domain.OrderStatusNew,
		"UNKNOWN":        domain.OrderStatusNew,
	}
	for in, want := range cases {
		if got := mapStatus(in); got != want {
			t.Errorf("mapStatus(%s)=%s, want %s", in, got, want)
		}
	}
}
