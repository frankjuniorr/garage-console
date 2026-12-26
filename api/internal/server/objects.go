package server

import (
	"io"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"garage-console/api/internal/storage"
)

const (
	maxKeyBytes = 1024
	maxLinkTTL  = 7 * 24 * time.Hour // limit of SigV4 presigned URLs
)

func validKey(key string) bool {
	return key != "" && len(key) <= maxKeyBytes && utf8.ValidString(key) && !strings.HasPrefix(key, "/")
}

func (s *Server) open(w http.ResponseWriter, r *http.Request) (*storage.Bucket, bool) {
	b, err := s.storage.Open(r.Context(), chi.URLParam(r, "bucket"))
	if err != nil {
		s.upstream(w, r, err)
		return nil, false
	}
	return b, true
}

// keyParam opens the bucket and validates the ?key= parameter.
func (s *Server) keyParam(w http.ResponseWriter, r *http.Request) (*storage.Bucket, string, bool) {
	key := r.URL.Query().Get("key")
	if !validKey(key) {
		fail(w, http.StatusBadRequest, "Caminho de objeto inválido.")
		return nil, "", false
	}
	b, ok := s.open(w, r)
	return b, key, ok
}

func (s *Server) listObjects(w http.ResponseWriter, r *http.Request) {
	b, ok := s.open(w, r)
	if !ok {
		return
	}
	list, err := b.List(r.Context(), r.URL.Query().Get("prefix"))
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	reply(w, http.StatusOK, list)
}

func (s *Server) putObject(w http.ResponseWriter, r *http.Request) {
	b, key, ok := s.keyParam(w, r)
	if !ok {
		return
	}
	// The extension decides; browsers and the CLI often send a generic type.
	contentType := mime.TypeByExtension(path.Ext(key))
	if contentType == "" {
		contentType = r.Header.Get("Content-Type")
	}
	if r.URL.Query().Get("new") == "true" {
		exists, err := b.Exists(r.Context(), key)
		if err != nil {
			s.upstream(w, r, err)
			return
		}
		if exists {
			fail(w, http.StatusConflict, "Já existe um objeto com esse caminho.")
			return
		}
	}
	if err := b.Put(r.Context(), key, contentType, r.Body, r.ContentLength); err != nil {
		s.upstream(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// getObject streams the content, used by the text editor. It is never rendered by the browser.
func (s *Server) getObject(w http.ResponseWriter, r *http.Request) {
	b, key, ok := s.keyParam(w, r)
	if !ok {
		return
	}
	body, info, err := b.Get(r.Context(), key)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	defer func() { _ = body.Close() }()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment")
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size, 10))
	_, _ = io.Copy(w, body)
}

// download redirects to a short-lived link on the S3 endpoint.
func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	b, key, ok := s.keyParam(w, r)
	if !ok {
		return
	}
	link, err := b.Link(r.Context(), key, 5*time.Minute, r.URL.Query().Get("inline") != "true")
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	http.Redirect(w, r, link, http.StatusFound) // #nosec G710 -- signed by us for the configured S3 endpoint; only the object key is user input
}

func (s *Server) link(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Key     string `json:"key"`
		Seconds int    `json:"seconds"`
	}
	if !decode(w, r, &in) {
		return
	}
	ttl := time.Duration(in.Seconds) * time.Second
	if !validKey(in.Key) || ttl <= 0 || ttl > maxLinkTTL {
		fail(w, http.StatusBadRequest, "Informe o objeto e uma validade de até 7 dias.")
		return
	}
	b, ok := s.open(w, r)
	if !ok {
		return
	}
	url, err := b.Link(r.Context(), in.Key, ttl, false)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	reply(w, http.StatusOK, map[string]string{"url": url})
}

func (s *Server) move(w http.ResponseWriter, r *http.Request) {
	var in struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !validKey(in.From) || !validKey(in.To) || in.From == in.To || strings.HasSuffix(in.To, "/") {
		fail(w, http.StatusBadRequest, "Caminho de destino inválido.")
		return
	}
	b, ok := s.open(w, r)
	if !ok {
		return
	}
	exists, err := b.Exists(r.Context(), in.To)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	if exists {
		fail(w, http.StatusConflict, "Já existe um objeto com esse caminho.")
		return
	}
	if err := b.Move(r.Context(), in.From, in.To); err != nil {
		s.upstream(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteObjects(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Keys []string `json:"keys"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.Keys) == 0 {
		fail(w, http.StatusBadRequest, "Nada selecionado.")
		return
	}
	for _, key := range in.Keys {
		if !validKey(key) {
			fail(w, http.StatusBadRequest, "Caminho de objeto inválido.")
			return
		}
	}
	b, ok := s.open(w, r)
	if !ok {
		return
	}
	n, err := b.Delete(r.Context(), in.Keys)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	reply(w, http.StatusOK, map[string]int{"deleted": n})
}
