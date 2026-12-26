package client

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"time"
)

// Quotas of a bucket; nil means no limit.
type Quotas struct {
	MaxSize    *int64 `json:"maxSize"`
	MaxObjects *int64 `json:"maxObjects"`
}

// Perms of a key on a bucket.
type Perms struct {
	Read  bool `json:"read"`
	Write bool `json:"write"`
	Owner bool `json:"owner"`
}

// Grant is a permission entry: of a key on a bucket, or of a bucket on a key.
type Grant struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Perms
}

// BucketSummary is a row of the bucket list.
type BucketSummary struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Aliases []string `json:"aliases"`
	Web     bool     `json:"web"`
	Objects int64    `json:"objects"`
	Bytes   int64    `json:"bytes"`
	Quotas  Quotas   `json:"quotas"`
	Keys    int      `json:"keys"`
}

// CORSRule in the shape of the AWS CLI.
type CORSRule struct {
	ID             string   `json:"ID,omitempty"`
	AllowedOrigins []string `json:"AllowedOrigins"`
	AllowedMethods []string `json:"AllowedMethods"`
	AllowedHeaders []string `json:"AllowedHeaders,omitempty"`
	ExposeHeaders  []string `json:"ExposeHeaders,omitempty"`
	MaxAgeSeconds  *int     `json:"MaxAgeSeconds,omitempty"`
}

// Bucket detail.
type Bucket struct {
	BucketSummary
	IndexDocument string     `json:"indexDocument"`
	ErrorDocument string     `json:"errorDocument"`
	SiteURL       string     `json:"siteUrl"`
	Permissions   []Grant    `json:"permissions"`
	CORS          []CORSRule `json:"cors"`
	ExpireDays    *int       `json:"expireDays"`
	Uploads       int64      `json:"incompleteUploads"`
}

// Folder is a common prefix.
type Folder struct {
	Name   string `json:"name"`
	Prefix string `json:"prefix"`
}

// File is one object.
type File struct {
	Name     string    `json:"name"`
	Key      string    `json:"key"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

// Listing of one folder.
type Listing struct {
	Prefix    string   `json:"prefix"`
	Folders   []Folder `json:"folders"`
	Files     []File   `json:"files"`
	Truncated bool     `json:"truncated"`
}

// Key and the buckets it reaches.
type Key struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Buckets []Grant `json:"buckets"`
}

// NewKey carries the secret, shown once.
type NewKey struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Secret string `json:"secret"`
}

// Cluster health and layout.
type Cluster struct {
	Health struct {
		Status           string `json:"status"`
		KnownNodes       int    `json:"knownNodes"`
		ConnectedNodes   int    `json:"connectedNodes"`
		Partitions       int    `json:"partitions"`
		PartitionsQuorum int    `json:"partitionsQuorum"`
		PartitionsAllOk  int    `json:"partitionsAllOk"`
	} `json:"health"`
	Nodes []struct {
		ID          string `json:"id"`
		Hostname    string `json:"hostname"`
		Zone        string `json:"zone"`
		Version     string `json:"version"`
		Up          bool   `json:"up"`
		Capacity    int64  `json:"capacity"`
		DiskTotal   int64  `json:"diskTotal"`
		DiskFree    int64  `json:"diskFree"`
		ResyncQueue int64  `json:"resyncQueue"`
	} `json:"nodes"`
	Endpoints []struct {
		Label string `json:"label"`
		URL   string `json:"url"`
	} `json:"endpoints"`
	ReplicationFactor int `json:"replicationFactor"`
}

// Me describes the session and the S3 endpoint.
type Me struct {
	User   string `json:"user"`
	S3URL  string `json:"s3Url"`
	Region string `json:"region"`
}

func bucketPath(id string) string { return "/buckets/" + url.PathEscape(id) }

func keyQuery(id, what, key string) string {
	return bucketPath(id) + "/" + what + "?" + url.Values{"key": {key}}.Encode()
}

// Login opens a session and keeps its token in the client.
func (c *Client) Login(ctx context.Context, user, password string) error {
	var out struct {
		Token string `json:"token"`
	}
	in := map[string]any{"user": user, "password": password, "keep": true}
	if err := c.call(ctx, http.MethodPost, "/auth/login", in, &out); err != nil {
		return err
	}
	c.Token = out.Token
	return nil
}

// Me returns the current session.
func (c *Client) Me(ctx context.Context) (out Me, err error) {
	return out, c.call(ctx, http.MethodGet, "/auth/me", nil, &out)
}

// Cluster returns health and nodes.
func (c *Client) Cluster(ctx context.Context) (out Cluster, err error) {
	return out, c.call(ctx, http.MethodGet, "/cluster", nil, &out)
}

// Buckets lists every bucket.
func (c *Client) Buckets(ctx context.Context) (out []BucketSummary, err error) {
	return out, c.call(ctx, http.MethodGet, "/buckets", nil, &out)
}

// Bucket returns one bucket.
func (c *Client) Bucket(ctx context.Context, id string) (out Bucket, err error) {
	return out, c.call(ctx, http.MethodGet, bucketPath(id), nil, &out)
}

// CreateBucket creates a bucket.
func (c *Client) CreateBucket(ctx context.Context, name string) (out Bucket, err error) {
	return out, c.call(ctx, http.MethodPost, "/buckets", map[string]string{"name": name}, &out)
}

// UpdateBucket changes website, quotas, CORS or expiry.
func (c *Client) UpdateBucket(ctx context.Context, id string, change map[string]any) (out Bucket, err error) {
	return out, c.call(ctx, http.MethodPatch, bucketPath(id), change, &out)
}

// DeleteBucket removes an empty bucket.
func (c *Client) DeleteBucket(ctx context.Context, id string) error {
	return c.call(ctx, http.MethodDelete, bucketPath(id), nil, nil)
}

// AddAlias adds a global alias.
func (c *Client) AddAlias(ctx context.Context, id, alias string) (out Bucket, err error) {
	return out, c.call(ctx, http.MethodPost, bucketPath(id)+"/aliases", map[string]string{"name": alias}, &out)
}

// RemoveAlias removes a global alias.
func (c *Client) RemoveAlias(ctx context.Context, id, alias string) (out Bucket, err error) {
	return out, c.call(ctx, http.MethodDelete, bucketPath(id)+"/aliases/"+url.PathEscape(alias), nil, &out)
}

// SetPermissions sets what a key may do on a bucket.
func (c *Client) SetPermissions(ctx context.Context, id, keyID string, p Perms) (out Bucket, err error) {
	return out, c.call(ctx, http.MethodPut, bucketPath(id)+"/keys/"+url.PathEscape(keyID), p, &out)
}

// Cleanup removes stale incomplete uploads.
func (c *Client) Cleanup(ctx context.Context, id string) (int64, error) {
	var out struct {
		Deleted int64 `json:"deleted"`
	}
	err := c.call(ctx, http.MethodPost, bucketPath(id)+"/cleanup", nil, &out)
	return out.Deleted, err
}

// List returns one folder.
func (c *Client) List(ctx context.Context, id, prefix string) (out Listing, err error) {
	path := bucketPath(id) + "/objects?" + url.Values{"prefix": {prefix}}.Encode()
	return out, c.call(ctx, http.MethodGet, path, nil, &out)
}

// Put uploads an object.
func (c *Client) Put(ctx context.Context, id, key string, r io.Reader, size int64) error {
	res, err := c.send(ctx, http.MethodPut, keyQuery(id, "object", key), r, size, "application/octet-stream")
	if err != nil {
		return err
	}
	return res.Body.Close()
}

// Get opens an object; the caller closes it.
func (c *Client) Get(ctx context.Context, id, key string) (io.ReadCloser, int64, error) {
	res, err := c.send(ctx, http.MethodGet, keyQuery(id, "object", key), nil, -1, "")
	if err != nil {
		return nil, 0, err
	}
	return res.Body, res.ContentLength, nil
}

// Link returns a temporary public link to an object.
func (c *Client) Link(ctx context.Context, id, key string, ttl time.Duration) (string, error) {
	var out struct {
		URL string `json:"url"`
	}
	err := c.call(ctx, http.MethodPost, bucketPath(id)+"/link", map[string]any{"key": key, "seconds": int(ttl.Seconds())}, &out)
	return out.URL, err
}

// Move renames an object.
func (c *Client) Move(ctx context.Context, id, from, to string) error {
	return c.call(ctx, http.MethodPost, bucketPath(id)+"/move", map[string]string{"from": from, "to": to}, nil)
}

// Delete removes objects; a key ending in "/" removes the folder.
func (c *Client) Delete(ctx context.Context, id string, keys []string) (int, error) {
	var out struct {
		Deleted int `json:"deleted"`
	}
	err := c.call(ctx, http.MethodPost, bucketPath(id)+"/delete", map[string]any{"keys": keys}, &out)
	return out.Deleted, err
}

// Keys lists access keys.
func (c *Client) Keys(ctx context.Context) (out []Key, err error) {
	return out, c.call(ctx, http.MethodGet, "/keys", nil, &out)
}

// CreateKey creates a key.
func (c *Client) CreateKey(ctx context.Context, name string) (out NewKey, err error) {
	return out, c.call(ctx, http.MethodPost, "/keys", map[string]string{"name": name}, &out)
}

// DeleteKey revokes a key.
func (c *Client) DeleteKey(ctx context.Context, id string) error {
	return c.call(ctx, http.MethodDelete, "/keys/"+url.PathEscape(id), nil, nil)
}
