// Package storage reads and writes objects through the S3 API.
//
// The Garage admin API cannot touch objects, so the console creates an access key of its own and grants
// it read and write on a bucket the first time that bucket is browsed.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"garage-console/api/internal/garage"
)

// Storage is the S3 side of the console.
type Storage struct {
	admin                    *garage.Client
	internal, public, region string
	keyName                  string

	mu      sync.Mutex
	keyID   string
	client  *minio.Client
	signer  *minio.Client
	granted map[string]bool
}

// New builds a Storage; the key is created on first use.
func New(admin *garage.Client, internalURL, publicURL, region, keyName string) *Storage {
	return &Storage{admin: admin, internal: internalURL, public: publicURL, region: region, keyName: keyName, granted: map[string]bool{}}
}

// KeyName is the name of the console's own key, hidden from the interfaces.
func (s *Storage) KeyName() string { return s.keyName }

// Forget drops what is cached, e.g. after the console key stops working.
func (s *Storage) Forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.client, s.signer, s.keyID = nil, nil, ""
	s.granted = map[string]bool{}
}

func (s *Storage) connect(ctx context.Context) error {
	if s.client != nil {
		return nil
	}
	refs, err := s.admin.ListKeys(ctx)
	if err != nil {
		return err
	}
	var key garage.Key
	for _, ref := range refs {
		if ref.Name == s.keyName {
			if key, err = s.admin.Key(ctx, ref.ID, true); err != nil {
				return err
			}
			break
		}
	}
	if key.ID == "" {
		if key, err = s.admin.CreateKey(ctx, s.keyName); err != nil {
			return err
		}
	}
	if key.Secret == "" {
		return errors.New("the console key has no readable secret")
	}
	creds := credentials.NewStaticV4(key.ID, key.Secret, "")
	build := func(endpoint string) (*minio.Client, error) {
		u, err := url.Parse(endpoint)
		if err != nil {
			return nil, err
		}
		return minio.New(u.Host, &minio.Options{Creds: creds, Secure: u.Scheme == "https", Region: s.region, BucketLookup: minio.BucketLookupPath})
	}
	client, err := build(s.internal)
	if err != nil {
		return err
	}
	signer, err := build(s.public)
	if err != nil {
		return err
	}
	s.client, s.signer, s.keyID = client, signer, key.ID
	return nil
}

// Bucket is an open bucket.
type Bucket struct {
	client, signer *minio.Client
	name           string
}

// Open grants the console key on the bucket (once) and returns it.
func (s *Storage) Open(ctx context.Context, bucketID string) (*Bucket, error) {
	info, err := s.admin.Bucket(ctx, bucketID)
	if err != nil {
		return nil, err
	}
	if len(info.GlobalAliases) == 0 {
		return nil, errors.New("o bucket não tem alias global: adicione um para ver os arquivos")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.connect(ctx); err != nil {
		return nil, err
	}
	if !s.granted[bucketID] {
		if err := s.admin.SetPermissions(ctx, bucketID, s.keyID, garage.Permissions{Read: true, Write: true}); err != nil {
			return nil, err
		}
		s.granted[bucketID] = true
	}
	return &Bucket{client: s.client, signer: s.signer, name: info.GlobalAliases[0]}, nil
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

// Listing is one level of the bucket.
type Listing struct {
	Prefix    string   `json:"prefix"`
	Folders   []Folder `json:"folders"`
	Files     []File   `json:"files"`
	Truncated bool     `json:"truncated"`
}

// MaxEntries bounds one listing.
const MaxEntries = 5000

// List returns the folders and files directly under prefix.
func (b *Bucket) List(ctx context.Context, prefix string) (Listing, error) {
	out := Listing{Prefix: prefix, Folders: []Folder{}, Files: []File{}}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	count := 0
	for o := range b.client.ListObjects(ctx, b.name, minio.ListObjectsOptions{Prefix: prefix}) {
		if o.Err != nil {
			return out, o.Err
		}
		if count == MaxEntries {
			out.Truncated = true
			break
		}
		name := strings.TrimPrefix(o.Key, prefix)
		switch {
		case name == "": // the marker of this folder
		case strings.HasSuffix(name, "/"):
			out.Folders = append(out.Folders, Folder{Name: strings.TrimSuffix(name, "/"), Prefix: o.Key})
			count++
		default:
			out.Files = append(out.Files, File{Name: name, Key: o.Key, Size: o.Size, Modified: o.LastModified})
			count++
		}
	}
	return out, nil
}

// Put stores an object; size may be -1 when unknown.
func (b *Bucket) Put(ctx context.Context, key, contentType string, r io.Reader, size int64) error {
	opts := minio.PutObjectOptions{ContentType: contentType}
	if size < 0 {
		opts.PartSize = 16 << 20
	}
	_, err := b.client.PutObject(ctx, b.name, key, r, size, opts)
	return err
}

// Get opens an object for reading.
func (b *Bucket) Get(ctx context.Context, key string) (io.ReadCloser, minio.ObjectInfo, error) {
	o, err := b.client.GetObject(ctx, b.name, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, minio.ObjectInfo{}, err
	}
	info, err := o.Stat()
	if err != nil {
		_ = o.Close()
		return nil, info, err
	}
	return o, info, nil
}

// Exists reports whether an object exists.
func (b *Bucket) Exists(ctx context.Context, key string) (bool, error) {
	_, err := b.client.StatObject(ctx, b.name, key, minio.StatObjectOptions{})
	if err == nil {
		return true, nil
	}
	if minio.ToErrorResponse(err).Code == minio.NoSuchKey {
		return false, nil
	}
	return false, err
}

// Move copies an object to a new key and deletes the original.
func (b *Bucket) Move(ctx context.Context, from, to string) error {
	if _, err := b.client.CopyObject(ctx,
		minio.CopyDestOptions{Bucket: b.name, Object: to},
		minio.CopySrcOptions{Bucket: b.name, Object: from}); err != nil {
		return err
	}
	return b.client.RemoveObject(ctx, b.name, from, minio.RemoveObjectOptions{})
}

// Delete removes objects. A key ending in "/" removes everything under it.
func (b *Bucket) Delete(ctx context.Context, keys []string) (int, error) {
	deleted := 0
	remove := func(key string) error {
		if err := b.client.RemoveObject(ctx, b.name, key, minio.RemoveObjectOptions{}); err != nil {
			return fmt.Errorf("delete %q: %w", key, err)
		}
		deleted++
		return nil
	}
	for _, key := range keys {
		if !strings.HasSuffix(key, "/") {
			if err := remove(key); err != nil {
				return deleted, err
			}
			continue
		}
		// Collected first: deleting while paging would shift the listing.
		var under []string
		for o := range b.client.ListObjects(ctx, b.name, minio.ListObjectsOptions{Prefix: key, Recursive: true}) {
			if o.Err != nil {
				return deleted, o.Err
			}
			under = append(under, o.Key)
		}
		for _, k := range under {
			if err := remove(k); err != nil {
				return deleted, err
			}
		}
	}
	return deleted, nil
}

// Link returns a presigned GET on the public endpoint. download forces "save as".
func (b *Bucket) Link(ctx context.Context, key string, ttl time.Duration, download bool) (string, error) {
	q := url.Values{}
	if download {
		name := key[strings.LastIndex(key, "/")+1:]
		q.Set("response-content-disposition", "attachment; filename*=UTF-8''"+url.PathEscape(name))
	}
	u, err := b.signer.PresignedGetObject(ctx, b.name, key, ttl, q)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}
