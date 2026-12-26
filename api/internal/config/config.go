// Package config reads the API settings from the environment.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Config holds every setting of the API.
type Config struct {
	Addr string

	AdminURL   string // Garage admin API, e.g. http://garage:3903
	AdminToken string

	S3URL       string // S3 endpoint the API itself uses
	S3PublicURL string // S3 endpoint the browser uses: temporary links are signed for it
	S3Region    string
	KeyName     string // access key the console creates for itself to read and write objects

	User          string
	Password      string
	SessionSecret string
	CookieSecure  bool

	Sites             map[string]string // bucket alias -> public website URL
	ReplicationFactor int
}

// Load reads and validates the environment.
func Load() (Config, error) {
	c := Config{
		Addr:          env("GC_ADDR", ":8080"),
		AdminURL:      strings.TrimRight(os.Getenv("GC_ADMIN_URL"), "/"),
		AdminToken:    os.Getenv("GC_ADMIN_TOKEN"),
		S3URL:         strings.TrimRight(os.Getenv("GC_S3_URL"), "/"),
		S3PublicURL:   strings.TrimRight(os.Getenv("GC_S3_PUBLIC_URL"), "/"),
		S3Region:      env("GC_S3_REGION", "garage"),
		KeyName:       env("GC_KEY_NAME", "garage-console"),
		User:          os.Getenv("GC_USER"),
		Password:      os.Getenv("GC_PASSWORD"),
		SessionSecret: os.Getenv("GC_SESSION_SECRET"),
		CookieSecure:  env("GC_COOKIE_SECURE", "true") != "false",
		Sites:         map[string]string{},
	}
	for name, value := range map[string]string{
		"GC_ADMIN_URL": c.AdminURL, "GC_ADMIN_TOKEN": c.AdminToken, "GC_S3_URL": c.S3URL,
		"GC_USER": c.User, "GC_PASSWORD": c.Password, "GC_SESSION_SECRET": c.SessionSecret,
	} {
		if value == "" {
			return c, fmt.Errorf("%s is required", name)
		}
	}
	if c.S3PublicURL == "" {
		c.S3PublicURL = c.S3URL
	}
	for _, raw := range []string{c.AdminURL, c.S3URL, c.S3PublicURL} {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return c, errors.New("endpoints must be http(s) URLs")
		}
	}
	if len(c.SessionSecret) < 32 {
		return c, errors.New("GC_SESSION_SECRET must have at least 32 characters")
	}
	// "assets=https://assets.example,docs=https://docs.example"
	for _, pair := range strings.Split(os.Getenv("GC_SITES"), ",") {
		if name, site, ok := strings.Cut(strings.TrimSpace(pair), "="); ok {
			c.Sites[name] = site
		}
	}
	rf, err := strconv.Atoi(env("GC_REPLICATION_FACTOR", "1"))
	if err != nil || rf < 1 {
		return c, errors.New("GC_REPLICATION_FACTOR must be a positive number")
	}
	c.ReplicationFactor = rf
	return c, nil
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
