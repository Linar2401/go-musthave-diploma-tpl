package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPasswordHashAndCheck(t *testing.T) {
	hash, err := HashPassword("hunter2")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if hash == "hunter2" {
		t.Fatal("hash equals plaintext")
	}
	if !CheckPassword(hash, "hunter2") {
		t.Fatal("correct password rejected")
	}
	if CheckPassword(hash, "wrong") {
		t.Fatal("wrong password accepted")
	}
}

func TestIssueParseRoundTrip(t *testing.T) {
	m := NewManager("secret")
	token, err := m.Issue(42)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	uid, err := m.Parse(token)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if uid != 42 {
		t.Fatalf("got uid=%d, want 42", uid)
	}
}

func TestParseInvalidToken(t *testing.T) {
	m := NewManager("secret")
	if _, err := m.Parse("not-a-token"); err == nil {
		t.Fatal("expected error on garbage token")
	}
}

func TestParseWrongSecret(t *testing.T) {
	a := NewManager("a")
	b := NewManager("b")
	tok, err := a.Issue(1)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if _, err := b.Parse(tok); err == nil {
		t.Fatal("token from other secret accepted")
	}
}

func TestMiddleware(t *testing.T) {
	m := NewManager("secret")
	token, _ := m.Issue(7)

	var gotUserID int64
	handler := m.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uid, _ := UserIDFromContext(r.Context())
		gotUserID = uid
		w.WriteHeader(http.StatusOK)
	}))

	cases := []struct {
		name    string
		header  string
		wantSC  int
		wantUID int64
	}{
		{"missing", "", http.StatusUnauthorized, 0},
		{"malformed", "Token abc", http.StatusUnauthorized, 0},
		{"bad-token", "Bearer garbage", http.StatusUnauthorized, 0},
		{"ok", "Bearer " + token, http.StatusOK, 7},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			gotUserID = 0
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if c.header != "" {
				req.Header.Set("Authorization", c.header)
			}
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)
			if rr.Code != c.wantSC {
				t.Fatalf("status=%d, want %d", rr.Code, c.wantSC)
			}
			if gotUserID != c.wantUID {
				t.Fatalf("uid=%d, want %d", gotUserID, c.wantUID)
			}
		})
	}
}
