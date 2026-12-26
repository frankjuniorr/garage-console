// Package garage is a small client of the Garage admin API (v2).
package garage

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// Client talks to the admin API with the admin token.
type Client struct {
	base  string
	token string
	http  *http.Client
}

// New builds a client for the admin API at base.
func New(base, token string) *Client {
	return &Client{base: base, token: token, http: &http.Client{Timeout: 30 * time.Second}}
}

// Error is a non-2xx answer of the admin API.
type Error struct {
	Status  int
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string {
	return fmt.Sprintf("garage admin API: %d %s: %s", e.Status, e.Code, e.Message)
}

// Permissions of a key on a bucket.
type Permissions struct {
	Read  bool `json:"read"`
	Write bool `json:"write"`
	Owner bool `json:"owner"`
}

// Any reports whether at least one permission is set.
func (p Permissions) Any() bool { return p.Read || p.Write || p.Owner }

// Quotas of a bucket; nil means no limit.
type Quotas struct {
	MaxSize    *int64 `json:"maxSize"`
	MaxObjects *int64 `json:"maxObjects"`
}

// Website settings of a bucket.
type Website struct {
	Enabled       bool   `json:"enabled"`
	IndexDocument string `json:"indexDocument,omitempty"`
	ErrorDocument string `json:"errorDocument,omitempty"`
}

// BucketKey is a key with access to a bucket.
type BucketKey struct {
	ID          string      `json:"accessKeyId"`
	Name        string      `json:"name"`
	Permissions Permissions `json:"permissions"`
}

// Bucket is the answer of GetBucketInfo.
type Bucket struct {
	ID            string      `json:"id"`
	Created       time.Time   `json:"created"`
	GlobalAliases []string    `json:"globalAliases"`
	WebsiteAccess bool        `json:"websiteAccess"`
	WebsiteConfig *Website    `json:"websiteConfig"`
	Keys          []BucketKey `json:"keys"`
	Objects       int64       `json:"objects"`
	Bytes         int64       `json:"bytes"`
	Uploads       int64       `json:"unfinishedMultipartUploads"`
	Quotas        Quotas      `json:"quotas"`
	// Kept as raw JSON: the console edits them as text and Garage validates them.
	CORSRules      json.RawMessage `json:"corsRules"`
	LifecycleRules json.RawMessage `json:"lifecycleRules"`
}

// BucketRef is an entry of ListBuckets.
type BucketRef struct {
	ID            string   `json:"id"`
	GlobalAliases []string `json:"globalAliases"`
}

// KeyRef is an entry of ListKeys.
type KeyRef struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Created *time.Time `json:"created"`
}

// Key is the answer of GetKeyInfo and CreateKey.
type Key struct {
	ID      string `json:"accessKeyId"`
	Name    string `json:"name"`
	Secret  string `json:"secretAccessKey"`
	Buckets []struct {
		ID            string      `json:"id"`
		GlobalAliases []string    `json:"globalAliases"`
		Permissions   Permissions `json:"permissions"`
	} `json:"buckets"`
}

// Node of the cluster.
type Node struct {
	ID       string `json:"id"`
	Hostname string `json:"hostname"`
	Version  string `json:"garageVersion"`
	IsUp     bool   `json:"isUp"`
	Role     *struct {
		Zone     string `json:"zone"`
		Capacity *int64 `json:"capacity"`
	} `json:"role"`
	DataPartition *struct {
		Available int64 `json:"available"`
		Total     int64 `json:"total"`
	} `json:"dataPartition"`
	ResyncQueue int64 `json:"resyncQueueLen"`
}

// Health is the answer of GetClusterHealth.
type Health struct {
	Status           string `json:"status"`
	KnownNodes       int    `json:"knownNodes"`
	ConnectedNodes   int    `json:"connectedNodes"`
	StorageNodes     int    `json:"storageNodes"`
	StorageNodesUp   int    `json:"storageNodesUp"`
	Partitions       int    `json:"partitions"`
	PartitionsQuorum int    `json:"partitionsQuorum"`
	PartitionsAllOk  int    `json:"partitionsAllOk"`
}

func (c *Client) do(ctx context.Context, method, op string, query url.Values, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	target := c.base + "/v2/" + op
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("garage admin API: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode/100 != 2 {
		e := &Error{Status: res.StatusCode}
		_ = json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(e)
		return e
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}

// Health returns the cluster health.
func (c *Client) Health(ctx context.Context) (h Health, err error) {
	err = c.do(ctx, http.MethodGet, "GetClusterHealth", nil, nil, &h)
	return h, err
}

// Nodes returns the cluster nodes.
func (c *Client) Nodes(ctx context.Context) ([]Node, error) {
	var out struct {
		Nodes []Node `json:"nodes"`
	}
	err := c.do(ctx, http.MethodGet, "GetClusterStatus", nil, nil, &out)
	return out.Nodes, err
}

// ListBuckets returns every bucket.
func (c *Client) ListBuckets(ctx context.Context) (out []BucketRef, err error) {
	err = c.do(ctx, http.MethodGet, "ListBuckets", nil, nil, &out)
	return out, err
}

// Bucket returns one bucket by id.
func (c *Client) Bucket(ctx context.Context, id string) (b Bucket, err error) {
	err = c.do(ctx, http.MethodGet, "GetBucketInfo", url.Values{"id": {id}}, nil, &b)
	return b, err
}

// CreateBucket creates a bucket with a global alias.
func (c *Client) CreateBucket(ctx context.Context, alias string) (b Bucket, err error) {
	err = c.do(ctx, http.MethodPost, "CreateBucket", nil, map[string]string{"globalAlias": alias}, &b)
	return b, err
}

// DeleteBucket removes an empty bucket.
func (c *Client) DeleteBucket(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodPost, "DeleteBucket", url.Values{"id": {id}}, nil, nil)
}

// UpdateBucket changes only the fields present in change.
func (c *Client) UpdateBucket(ctx context.Context, id string, change map[string]any) error {
	return c.do(ctx, http.MethodPost, "UpdateBucket", url.Values{"id": {id}}, change, nil)
}

// AddAlias adds a global alias.
func (c *Client) AddAlias(ctx context.Context, id, alias string) error {
	return c.do(ctx, http.MethodPost, "AddBucketAlias", nil, map[string]string{"bucketId": id, "globalAlias": alias}, nil)
}

// RemoveAlias removes a global alias.
func (c *Client) RemoveAlias(ctx context.Context, id, alias string) error {
	return c.do(ctx, http.MethodPost, "RemoveBucketAlias", nil, map[string]string{"bucketId": id, "globalAlias": alias}, nil)
}

// SetPermissions makes the permissions of a key on a bucket exactly p.
func (c *Client) SetPermissions(ctx context.Context, bucketID, keyID string, p Permissions) error {
	change := func(op string, flags Permissions) error {
		if !flags.Any() {
			return nil
		}
		return c.do(ctx, http.MethodPost, op, nil, map[string]any{"bucketId": bucketID, "accessKeyId": keyID, "permissions": flags}, nil)
	}
	if err := change("AllowBucketKey", p); err != nil {
		return err
	}
	return change("DenyBucketKey", Permissions{Read: !p.Read, Write: !p.Write, Owner: !p.Owner})
}

// CleanupUploads removes incomplete multipart uploads older than age.
func (c *Client) CleanupUploads(ctx context.Context, id string, age time.Duration) (int64, error) {
	var out struct {
		Deleted int64 `json:"uploadsDeleted"`
	}
	err := c.do(ctx, http.MethodPost, "CleanupIncompleteUploads", nil,
		map[string]any{"bucketId": id, "olderThanSecs": int64(age.Seconds())}, &out)
	return out.Deleted, err
}

// ListKeys returns every access key.
func (c *Client) ListKeys(ctx context.Context) (out []KeyRef, err error) {
	err = c.do(ctx, http.MethodGet, "ListKeys", nil, nil, &out)
	return out, err
}

// Key returns one key; withSecret also returns its secret.
func (c *Client) Key(ctx context.Context, id string, withSecret bool) (k Key, err error) {
	q := url.Values{"id": {id}}
	if withSecret {
		q.Set("showSecretKey", "true")
	}
	err = c.do(ctx, http.MethodGet, "GetKeyInfo", q, nil, &k)
	return k, err
}

// CreateKey creates a key; the answer carries the secret.
func (c *Client) CreateKey(ctx context.Context, name string) (k Key, err error) {
	err = c.do(ctx, http.MethodPost, "CreateKey", nil, map[string]any{"name": name, "neverExpires": true}, &k)
	return k, err
}

// DeleteKey revokes a key.
func (c *Client) DeleteKey(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodPost, "DeleteKey", url.Values{"id": {id}}, nil, nil)
}
