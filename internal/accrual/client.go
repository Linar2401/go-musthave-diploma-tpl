// Package accrual инкапсулирует взаимодействие с внешней системой расчёта
// баллов лояльности.
package accrual

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

// AccrualStatus — статус заказа, возвращаемый внешней системой.
type AccrualStatus string

// Статусы внешней accrual-системы.
const (
	StatusRegistered AccrualStatus = "REGISTERED"
	StatusInvalid    AccrualStatus = "INVALID"
	StatusProcessing AccrualStatus = "PROCESSING"
	StatusProcessed  AccrualStatus = "PROCESSED"
)

// Response — ответ accrual-системы.
type Response struct {
	Order   string        `json:"order"`
	Status  AccrualStatus `json:"status"`
	Accrual *float64      `json:"accrual,omitempty"`
}

// ErrNotRegistered — заказ не зарегистрирован в системе расчёта (204).
var ErrNotRegistered = errors.New("order not registered in accrual system")

// ErrRateLimited — превышен лимит запросов. RetryAfter содержит рекомендуемую
// паузу.
type ErrRateLimited struct {
	RetryAfter time.Duration
}

func (e *ErrRateLimited) Error() string {
	return fmt.Sprintf("accrual rate limited, retry after %s", e.RetryAfter)
}

// Client — HTTP-клиент к accrual-системе.
type Client struct {
	baseURL string
	http    *http.Client
}

// NewClient создаёт клиент с указанным базовым URL и таймаутом.
func NewClient(baseURL string) *Client {
	return &Client{
		baseURL: baseURL,
		http:    &http.Client{Timeout: 10 * time.Second},
	}
}

// GetOrder запрашивает информацию о расчёте начисления для заказа.
func (c *Client) GetOrder(ctx context.Context, number string) (*Response, error) {
	url := c.baseURL + "/api/orders/" + number
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	switch resp.StatusCode {
	case http.StatusOK:
		var out Response
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			return nil, err
		}
		return &out, nil
	case http.StatusNoContent:
		return nil, ErrNotRegistered
	case http.StatusTooManyRequests:
		retry := parseRetryAfter(resp.Header.Get("Retry-After"))
		return nil, &ErrRateLimited{RetryAfter: retry}
	default:
		return nil, fmt.Errorf("accrual: unexpected status %d", resp.StatusCode)
	}
}

func parseRetryAfter(v string) time.Duration {
	if v == "" {
		return 60 * time.Second
	}
	if secs, err := strconv.Atoi(v); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	return 60 * time.Second
}
