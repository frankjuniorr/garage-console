package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"garage-console/api/internal/garage"
)

var bucketName = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)

type bucketSummary struct {
	ID      string        `json:"id"`
	Name    string        `json:"name"`
	Aliases []string      `json:"aliases"`
	Web     bool          `json:"web"`
	Objects int64         `json:"objects"`
	Bytes   int64         `json:"bytes"`
	Quotas  garage.Quotas `json:"quotas"`
	Keys    int           `json:"keys"`
}

type permission struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	garage.Permissions
}

type bucketDetail struct {
	bucketSummary
	IndexDocument string          `json:"indexDocument"`
	ErrorDocument string          `json:"errorDocument"`
	SiteURL       string          `json:"siteUrl"`
	Permissions   []permission    `json:"permissions"`
	CORS          []corsRule      `json:"cors"`
	Lifecycle     json.RawMessage `json:"lifecycle"`
	ExpireDays    *int            `json:"expireDays"`
	Uploads       int64           `json:"incompleteUploads"`
}

// summary ignores the console's own key.
func (s *Server) summary(b garage.Bucket) bucketSummary {
	out := bucketSummary{
		ID: b.ID, Aliases: b.GlobalAliases, Web: b.WebsiteAccess,
		Objects: b.Objects, Bytes: b.Bytes, Quotas: b.Quotas,
	}
	if out.Aliases == nil {
		out.Aliases = []string{}
	}
	if len(b.GlobalAliases) > 0 {
		out.Name = b.GlobalAliases[0]
	} else {
		out.Name = b.ID[:min(16, len(b.ID))]
	}
	for _, k := range b.Keys {
		if k.Name != s.storage.KeyName() && k.Permissions.Any() {
			out.Keys++
		}
	}
	return out
}

func (s *Server) listBuckets(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	refs, err := s.admin.ListBuckets(ctx)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	out := make([]bucketSummary, len(refs))
	errs := make([]error, len(refs))
	var wg sync.WaitGroup
	limit := make(chan struct{}, 8)
	for i, ref := range refs {
		wg.Go(func() {
			limit <- struct{}{}
			defer func() { <-limit }()
			b, err := s.admin.Bucket(ctx, ref.ID)
			if err != nil {
				errs[i] = err
				return
			}
			out[i] = s.summary(b)
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			s.upstream(w, r, err)
			return
		}
	}
	slices.SortFunc(out, func(a, b bucketSummary) int { return strings.Compare(a.Name, b.Name) })
	reply(w, http.StatusOK, out)
}

func (s *Server) detail(w http.ResponseWriter, r *http.Request, id string, status int) {
	b, err := s.admin.Bucket(r.Context(), id)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	// Every key is listed, with or without access, so that access can be granted.
	keys, err := s.admin.ListKeys(r.Context())
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	d := bucketDetail{
		bucketSummary: s.summary(b), Permissions: []permission{}, Uploads: b.Uploads,
		CORS: fromGarageCORS(b.CORSRules), Lifecycle: orEmpty(b.LifecycleRules),
		ExpireDays: expireDays(b.LifecycleRules),
	}
	if b.WebsiteConfig != nil {
		d.IndexDocument, d.ErrorDocument = b.WebsiteConfig.IndexDocument, b.WebsiteConfig.ErrorDocument
	}
	for _, alias := range b.GlobalAliases {
		if site := s.cfg.Sites[alias]; site != "" && b.WebsiteAccess {
			d.SiteURL = site
		}
	}
	for _, k := range keys {
		if k.Name == s.storage.KeyName() {
			continue
		}
		p := permission{ID: k.ID, Name: k.Name}
		for _, have := range b.Keys {
			if have.ID == k.ID {
				p.Permissions = have.Permissions
			}
		}
		d.Permissions = append(d.Permissions, p)
	}
	slices.SortFunc(d.Permissions, func(a, b permission) int { return strings.Compare(a.Name, b.Name) })
	reply(w, status, d)
}

func orEmpty(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return json.RawMessage("[]")
	}
	return raw
}

func (s *Server) getBucket(w http.ResponseWriter, r *http.Request) {
	s.detail(w, r, chi.URLParam(r, "bucket"), http.StatusOK)
}

func (s *Server) createBucket(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !bucketName.MatchString(in.Name) {
		fail(w, http.StatusBadRequest, "Nome inválido: use de 3 a 63 caracteres (a-z, 0-9, ponto e hífen).")
		return
	}
	b, err := s.admin.CreateBucket(r.Context(), in.Name)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	s.detail(w, r, b.ID, http.StatusCreated)
}

func (s *Server) deleteBucket(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "bucket")
	b, err := s.admin.Bucket(r.Context(), id)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	if b.Objects > 0 {
		fail(w, http.StatusConflict, "Esvazie o bucket antes de excluir.")
		return
	}
	if err := s.admin.DeleteBucket(r.Context(), id); err != nil {
		s.upstream(w, r, err)
		return
	}
	s.storage.Forget()
	w.WriteHeader(http.StatusNoContent)
}

// expireRule is the only lifecycle rule the console manages: expire every object after N days.
const expireRule = "garage-console-expire"

type lifecycleRule struct {
	ID         string `json:"ID"`
	Status     string `json:"Status"`
	Expiration *struct {
		Days int `json:"Days"`
	} `json:"Expiration,omitempty"`
}

func expireDays(raw json.RawMessage) *int {
	var rules []lifecycleRule
	if json.Unmarshal(raw, &rules) != nil {
		return nil
	}
	for _, rule := range rules {
		if rule.ID == expireRule && rule.Expiration != nil {
			return &rule.Expiration.Days
		}
	}
	return nil
}

// withExpiry replaces the console's rule and keeps every other rule as it is. days 0 removes it.
func withExpiry(raw json.RawMessage, days int) ([]json.RawMessage, error) {
	var rules []json.RawMessage
	if err := json.Unmarshal(orEmpty(raw), &rules); err != nil {
		return nil, err
	}
	kept := []json.RawMessage{}
	for _, rule := range rules {
		var id struct{ ID string }
		if json.Unmarshal(rule, &id) != nil || id.ID != expireRule {
			kept = append(kept, rule)
		}
	}
	if days > 0 {
		rule, err := json.Marshal(map[string]any{
			"ID": expireRule, "Status": "Enabled", "Filter": map[string]any{},
			"Expiration": map[string]int{"Days": days},
		})
		if err != nil {
			return nil, err
		}
		kept = append(kept, rule)
	}
	return kept, nil
}

func (s *Server) updateBucket(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "bucket")
	var in struct {
		Website    *garage.Website `json:"website"`
		Quotas     *garage.Quotas  `json:"quotas"`
		CORS       *[]corsRule     `json:"cors"`
		ExpireDays *int            `json:"expireDays"`
	}
	if !decode(w, r, &in) {
		return
	}
	change := map[string]any{}
	if site := in.Website; site != nil {
		if site.Enabled && site.IndexDocument == "" {
			site.IndexDocument = "index.html"
		}
		if !site.Enabled {
			*site = garage.Website{}
		}
		change["websiteAccess"] = site
	}
	if q := in.Quotas; q != nil {
		if (q.MaxSize != nil && *q.MaxSize <= 0) || (q.MaxObjects != nil && *q.MaxObjects <= 0) {
			fail(w, http.StatusBadRequest, "Cotas devem ser positivas ou vazias.")
			return
		}
		change["quotas"] = q
	}
	if in.CORS != nil {
		rules, err := toGarageCORS(*in.CORS)
		if err != nil {
			fail(w, http.StatusBadRequest, sentence(err.Error()))
			return
		}
		change["corsRules"] = rules
	}
	if days := in.ExpireDays; days != nil {
		if *days < 0 {
			fail(w, http.StatusBadRequest, "Os dias devem ser zero ou mais.")
			return
		}
		b, err := s.admin.Bucket(r.Context(), id)
		if err != nil {
			s.upstream(w, r, err)
			return
		}
		rules, err := withExpiry(b.LifecycleRules, *days)
		if err != nil {
			s.upstream(w, r, err)
			return
		}
		change["lifecycleRules"] = rules
	}
	if len(change) == 0 {
		fail(w, http.StatusBadRequest, "Nada para alterar.")
		return
	}
	if err := s.admin.UpdateBucket(r.Context(), id, change); err != nil {
		s.upstream(w, r, err)
		return
	}
	s.detail(w, r, id, http.StatusOK)
}

func (s *Server) addAlias(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !bucketName.MatchString(in.Name) {
		fail(w, http.StatusBadRequest, "Alias inválido.")
		return
	}
	id := chi.URLParam(r, "bucket")
	if err := s.admin.AddAlias(r.Context(), id, in.Name); err != nil {
		s.upstream(w, r, err)
		return
	}
	s.detail(w, r, id, http.StatusOK)
}

func (s *Server) removeAlias(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "bucket")
	b, err := s.admin.Bucket(r.Context(), id)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	if len(b.GlobalAliases) <= 1 {
		fail(w, http.StatusConflict, "O bucket precisa de pelo menos um alias.")
		return
	}
	if err := s.admin.RemoveAlias(r.Context(), id, chi.URLParam(r, "alias")); err != nil {
		s.upstream(w, r, err)
		return
	}
	s.detail(w, r, id, http.StatusOK)
}

func (s *Server) setPermissions(w http.ResponseWriter, r *http.Request) {
	var in garage.Permissions
	if !decode(w, r, &in) {
		return
	}
	id := chi.URLParam(r, "bucket")
	if err := s.admin.SetPermissions(r.Context(), id, chi.URLParam(r, "key"), in); err != nil {
		s.upstream(w, r, err)
		return
	}
	s.detail(w, r, id, http.StatusOK)
}

func (s *Server) cleanup(w http.ResponseWriter, r *http.Request) {
	// A day of margin so that uploads still in progress survive.
	n, err := s.admin.CleanupUploads(r.Context(), chi.URLParam(r, "bucket"), 24*time.Hour)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	reply(w, http.StatusOK, map[string]int64{"deleted": n})
}
