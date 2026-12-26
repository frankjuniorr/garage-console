// Package auth implements the single-user login: HMAC-signed, stateless session tokens.
package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Session lifetimes.
const (
	ShortSession = 12 * time.Hour
	LongSession  = 30 * 24 * time.Hour // "keep me signed in"
)

const (
	maxFailures = 10
	window      = time.Minute
)

// Errors of Login.
var (
	ErrCredentials = errors.New("usuário ou senha incorretos")
	ErrThrottled   = errors.New("muitas tentativas; aguarde um minuto")
)

// Auth checks the credentials and signs tokens.
type Auth struct {
	user, password [32]byte
	name           string
	key            []byte
	now            func() time.Time

	mu       sync.Mutex
	failures []time.Time
}

// New builds an Auth. Changing the password or the secret invalidates every session.
func New(user, password, secret string) *Auth {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(user + "\x00" + password))
	return &Auth{
		user: sha256.Sum256([]byte(user)), password: sha256.Sum256([]byte(password)),
		name: user, key: mac.Sum(nil), now: time.Now,
	}
}

// Login returns a token valid for ttl.
func (a *Auth) Login(user, password string, ttl time.Duration) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	for len(a.failures) > 0 && now.Sub(a.failures[0]) > window {
		a.failures = a.failures[1:]
	}
	if len(a.failures) >= maxFailures {
		return "", ErrThrottled
	}
	u, p := sha256.Sum256([]byte(user)), sha256.Sum256([]byte(password))
	if subtle.ConstantTimeCompare(u[:], a.user[:])&subtle.ConstantTimeCompare(p[:], a.password[:]) != 1 {
		a.failures = append(a.failures, now)
		return "", ErrCredentials
	}
	exp := strconv.FormatInt(now.Add(ttl).Unix(), 10)
	return exp + "." + a.sign(exp), nil
}

// Verify returns the user of a valid, unexpired token.
func (a *Auth) Verify(token string) (string, bool) {
	exp, sig, ok := strings.Cut(token, ".")
	if !ok || !hmac.Equal([]byte(sig), []byte(a.sign(exp))) {
		return "", false
	}
	unix, err := strconv.ParseInt(exp, 10, 64)
	if err != nil || a.now().Unix() >= unix {
		return "", false
	}
	return a.name, true
}

func (a *Auth) sign(s string) string {
	mac := hmac.New(sha256.New, a.key)
	mac.Write([]byte(s))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
