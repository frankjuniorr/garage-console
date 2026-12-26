package server

import (
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	"garage-console/api/internal/garage"
)

type keyBucket struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	garage.Permissions
}

type accessKey struct {
	ID      string      `json:"id"`
	Name    string      `json:"name"`
	Buckets []keyBucket `json:"buckets"`
}

func (s *Server) listKeys(w http.ResponseWriter, r *http.Request) {
	refs, err := s.admin.ListKeys(r.Context())
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	out := []accessKey{}
	for _, ref := range refs {
		if ref.Name == s.storage.KeyName() {
			continue
		}
		k, err := s.admin.Key(r.Context(), ref.ID, false)
		if err != nil {
			s.upstream(w, r, err)
			return
		}
		item := accessKey{ID: k.ID, Name: k.Name, Buckets: []keyBucket{}}
		for _, b := range k.Buckets {
			if !b.Permissions.Any() {
				continue
			}
			name := b.ID[:min(16, len(b.ID))]
			if len(b.GlobalAliases) > 0 {
				name = b.GlobalAliases[0]
			}
			item.Buckets = append(item.Buckets, keyBucket{ID: b.ID, Name: name, Permissions: b.Permissions})
		}
		out = append(out, item)
	}
	slices.SortFunc(out, func(a, b accessKey) int { return strings.Compare(a.Name, b.Name) })
	reply(w, http.StatusOK, out)
}

func (s *Server) createKey(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 128 || in.Name == s.storage.KeyName() {
		fail(w, http.StatusBadRequest, "Dê outro nome à chave.")
		return
	}
	k, err := s.admin.CreateKey(r.Context(), in.Name)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	// The only time the secret leaves the API.
	reply(w, http.StatusCreated, map[string]string{"id": k.ID, "name": k.Name, "secret": k.Secret})
}

func (s *Server) deleteKey(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "key")
	k, err := s.admin.Key(r.Context(), id, false)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	if k.Name == s.storage.KeyName() {
		fail(w, http.StatusForbidden, "Essa chave é do próprio console.")
		return
	}
	if err := s.admin.DeleteKey(r.Context(), k.ID); err != nil {
		s.upstream(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
