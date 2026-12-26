package auth

import (
	"errors"
	"testing"
	"time"
)

func TestLoginAndVerify(t *testing.T) {
	a := New("admin", "right", "s")
	now := time.Unix(1000, 0)
	a.now = func() time.Time { return now }

	if _, err := a.Login("admin", "wrong", time.Hour); !errors.Is(err, ErrCredentials) {
		t.Fatalf("wrong password: %v", err)
	}
	token, err := a.Login("admin", "right", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if user, ok := a.Verify(token); !ok || user != "admin" {
		t.Fatal("valid token refused")
	}
	if _, ok := a.Verify(token + "x"); ok {
		t.Fatal("tampered token accepted")
	}
	if _, ok := New("admin", "changed", "s").Verify(token); ok {
		t.Fatal("token survived a password change")
	}
	now = now.Add(2 * time.Hour)
	if _, ok := a.Verify(token); ok {
		t.Fatal("expired token accepted")
	}
}

func TestThrottle(t *testing.T) {
	a := New("admin", "right", "s")
	now := time.Unix(1000, 0)
	a.now = func() time.Time { return now }
	for range maxFailures {
		_, _ = a.Login("admin", "wrong", time.Hour)
	}
	if _, err := a.Login("admin", "right", time.Hour); !errors.Is(err, ErrThrottled) {
		t.Fatalf("expected throttle, got %v", err)
	}
	now = now.Add(window + time.Second)
	if _, err := a.Login("admin", "right", time.Hour); err != nil {
		t.Fatalf("still throttled: %v", err)
	}
}
