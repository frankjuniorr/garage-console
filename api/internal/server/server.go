// Package server is the HTTP API used by the web interface and the CLI.
package server

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/minio/minio-go/v7"

	"garage-console/api/internal/auth"
	"garage-console/api/internal/config"
	"garage-console/api/internal/garage"
	"garage-console/api/internal/storage"
)

const (
	cookieName = "gc_session"
	// csrfHeader must be present on cookie-authenticated writes: another origin cannot set it without a
	// CORS preflight, which this API never allows.
	csrfHeader = "X-Garage-Console"
	maxBody    = 1 << 20
)

// Server wires the handlers.
type Server struct {
	cfg     config.Config
	version string
	auth    *auth.Auth
	admin   *garage.Client
	storage *storage.Storage
}

// New builds the server.
func New(cfg config.Config, version string) *Server {
	admin := garage.New(cfg.AdminURL, cfg.AdminToken)
	return &Server{
		cfg: cfg, version: version,
		auth:    auth.New(cfg.User, cfg.Password, cfg.SessionSecret),
		admin:   admin,
		storage: storage.New(admin, cfg.S3URL, cfg.S3PublicURL, cfg.S3Region, cfg.KeyName),
	}
}

// Handler returns the router.
func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	// Liveness only: it must not depend on Garage, or an outage there would restart the pod.
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok\n")) })
	r.Route("/api/v1", func(r chi.Router) {
		r.Use(noStore)
		r.Post("/auth/login", s.login)
		r.Post("/auth/logout", s.logout)
		r.Group(func(r chi.Router) {
			r.Use(s.authenticate)
			r.Get("/auth/me", s.me)
			r.Get("/cluster", s.cluster)

			r.Get("/buckets", s.listBuckets)
			r.Post("/buckets", s.createBucket)
			r.Route("/buckets/{bucket}", func(r chi.Router) {
				r.Get("/", s.getBucket)
				r.Patch("/", s.updateBucket)
				r.Delete("/", s.deleteBucket)
				r.Post("/aliases", s.addAlias)
				r.Delete("/aliases/{alias}", s.removeAlias)
				r.Put("/keys/{key}", s.setPermissions)
				r.Post("/cleanup", s.cleanup)
				r.Get("/objects", s.listObjects)
				r.Put("/object", s.putObject)
				r.Get("/object", s.getObject)
				r.Get("/download", s.download)
				r.Post("/link", s.link)
				r.Post("/move", s.move)
				r.Post("/delete", s.deleteObjects)
			})

			r.Get("/keys", s.listKeys)
			r.Post("/keys", s.createKey)
			r.Delete("/keys/{key}", s.deleteKey)
		})
	})
	return r
}

func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
			if _, valid := s.auth.Verify(token); valid {
				next.ServeHTTP(w, r)
				return
			}
		} else if c, err := r.Cookie(cookieName); err == nil {
			if _, valid := s.auth.Verify(c.Value); valid {
				safe := r.Method == http.MethodGet || r.Method == http.MethodHead
				if !safe && r.Header.Get(csrfHeader) == "" {
					fail(w, http.StatusForbidden, "requisição recusada")
					return
				}
				next.ServeHTTP(w, r)
				return
			}
		}
		fail(w, http.StatusUnauthorized, "sessão expirada; entre novamente")
	})
}

func (s *Server) cookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{ // #nosec G124 -- Secure is configurable for local http development
		Name: cookieName, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: s.cfg.CookieSecure, SameSite: http.SameSiteStrictMode,
	}
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		User     string `json:"user"`
		Password string `json:"password"`
		Keep     bool   `json:"keep"`
	}
	if !decode(w, r, &in) {
		return
	}
	ttl, maxAge := auth.ShortSession, 0 // cookie ends with the browser session
	if in.Keep {
		ttl = auth.LongSession
		maxAge = int(ttl.Seconds())
	}
	token, err := s.auth.Login(in.User, in.Password, ttl)
	if err != nil {
		status := http.StatusUnauthorized
		if errors.Is(err, auth.ErrThrottled) {
			status = http.StatusTooManyRequests
		}
		slog.Warn("login refused", "status", status)
		fail(w, status, sentence(err.Error()))
		return
	}
	http.SetCookie(w, s.cookie(token, maxAge))
	reply(w, http.StatusOK, map[string]string{"token": token, "user": in.User})
}

func (s *Server) logout(w http.ResponseWriter, _ *http.Request) {
	http.SetCookie(w, s.cookie("", -1))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter, _ *http.Request) {
	reply(w, http.StatusOK, map[string]string{"user": s.cfg.User, "version": s.version, "s3Url": s.cfg.S3PublicURL, "region": s.cfg.S3Region})
}

func sentence(s string) string { return strings.ToUpper(s[:1]) + s[1:] + "." }

func decode(w http.ResponseWriter, r *http.Request, into any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(into); err != nil {
		fail(w, http.StatusBadRequest, "Corpo da requisição inválido.")
		return false
	}
	return true
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

func fail(w http.ResponseWriter, status int, message string) {
	reply(w, status, map[string]string{"error": message})
}

// upstream maps a Garage (admin or S3) error to an answer. Client errors keep Garage's message.
func (s *Server) upstream(w http.ResponseWriter, r *http.Request, err error) {
	var admin *garage.Error
	if errors.As(err, &admin) {
		if admin.Status == http.StatusBadRequest || admin.Status == http.StatusNotFound || admin.Status == http.StatusConflict {
			if admin.Code == "BucketNotEmpty" {
				fail(w, http.StatusConflict, "Esvazie o bucket antes de excluir.")
				return
			}
			fail(w, admin.Status, admin.Message)
			return
		}
	}
	if res := minio.ToErrorResponse(err); res.Code != "" {
		switch res.Code {
		case minio.NoSuchKey, minio.NoSuchBucket:
			fail(w, http.StatusNotFound, "Objeto ou bucket não encontrado.")
			return
		case minio.AccessDenied, "InvalidAccessKeyId":
			s.storage.Forget() // the console key or its grant changed under us: rebuild on the next call
			fail(w, http.StatusBadGateway, "O Garage recusou o acesso. Tente de novo.")
			return
		case "QuotaExceeded":
			fail(w, http.StatusInsufficientStorage, "A cota do bucket foi atingida.")
			return
		}
	}
	slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	fail(w, http.StatusBadGateway, "Falha ao falar com o Garage.")
}
