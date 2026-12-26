// Package client talks to the Garage Console API.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Config is what `gcon` remembers between runs.
type Config struct {
	URL   string `json:"url"`
	User  string `json:"user"`
	Token string `json:"token"`
}

// ConfigPath is ~/.config/garage-console/config.json (or $GCON_CONFIG).
func ConfigPath() (string, error) {
	if p := os.Getenv("GCON_CONFIG"); p != "" {
		return p, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "garage-console", "config.json"), nil
}

// LoadConfig returns the saved config; a missing file is an empty one.
func LoadConfig() (Config, error) {
	var c Config
	path, err := ConfigPath()
	if err != nil {
		return c, err
	}
	b, err := os.ReadFile(path) // #nosec G304 -- the user's own config file
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	return c, json.Unmarshal(b, &c)
}

// Save writes the config, readable by the user only (it holds the session token).
func (c Config) Save() error {
	path, err := ConfigPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

// ErrUnauthorized means there is no valid session.
var ErrUnauthorized = errors.New("sessão expirada; entre novamente")

// Client of one console.
type Client struct {
	Base  string
	Token string
	http  *http.Client
}

// New builds a client. base is the console address, e.g. https://garage.example.
func New(base, token string) (*Client, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(base), "/"))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("endereço inválido: use http(s)://host")
	}
	// No overall timeout: transfers of large objects take as long as they take.
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 5 * time.Minute
	return &Client{Base: u.String(), Token: token, http: &http.Client{Transport: transport}}, nil
}

func (c *Client) send(ctx context.Context, method, path string, body io.Reader, size int64, contentType string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.Base+"/api/v1"+path, body)
	if err != nil {
		return nil, err
	}
	if body != nil && size >= 0 {
		req.ContentLength = size
		if size == 0 {
			req.Body = http.NoBody
		}
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	res, err := c.http.Do(req) // #nosec G704 -- the address is the one the user configured
	if err != nil {
		return nil, fmt.Errorf("não foi possível falar com o console: %w", err)
	}
	if res.StatusCode/100 == 2 {
		return res, nil
	}
	defer func() { _ = res.Body.Close() }()
	var e struct {
		Error string `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&e)
	if res.StatusCode == http.StatusUnauthorized && path != "/auth/login" {
		return nil, ErrUnauthorized
	}
	if e.Error == "" {
		e.Error = res.Status
	}
	return nil, errors.New(e.Error)
}

func (c *Client) call(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	contentType, size := "", int64(-1)
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body, contentType, size = bytes.NewReader(b), "application/json", int64(len(b))
	}
	res, err := c.send(ctx, method, path, body, size, contentType)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if out == nil || res.StatusCode == http.StatusNoContent {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}
