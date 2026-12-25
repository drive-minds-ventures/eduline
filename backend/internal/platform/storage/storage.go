// Package storage hands out short-lived presigned URLs for an S3-compatible bucket.
// Clients use signed URLs for direct transfers. The API can also upload validated files.
// Works with Cloudflare R2, AWS S3, MinIO or any S3-compatible store. Off while S3_ENDPOINT is empty.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

var ErrNotFound = errors.New("storage: not found")

type ObjectInfo struct {
	Size    int64
	ModTime time.Time
	// ContentType as stored; empty when the store doesn't say.
	ContentType string
}

type Store interface {
	Put(ctx context.Context, key string, content io.Reader, size int64, contentType string) error
	PutWithMeta(ctx context.Context, key string, content io.Reader, size int64, contentType string, meta map[string]string) error
	PresignPut(ctx context.Context, key string, ttl time.Duration) (string, error)
	PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
	PresignGetWithType(ctx context.Context, key string, ttl time.Duration, contentType string) (string, error)
	// Get reads a whole object, up to max bytes (more is an error). For files the API builds from, not for
	// streaming to clients: those get a presigned URL.
	Get(ctx context.Context, key string, max int64) ([]byte, error)
	// Open streams an object with seek support (e.g. for http.ServeContent).
	Open(ctx context.Context, key string) (io.ReadSeekCloser, ObjectInfo, error)
	Delete(ctx context.Context, key string) error
	// Size of a stored object; an error if it doesn't exist (e.g. an upload that never finished).
	Size(ctx context.Context, key string) (int64, error)
}

type Options struct {
	ExistingBucketOnly                             bool // Workers with read-only object credentials skip provisioning.
	Endpoint, Region, Bucket, AccessKey, SecretKey string
	UseSSL                                         bool
	// PublicEndpoint is the host:port that apps and browsers reach the bucket on, when it differs from
	// Endpoint (local Docker: the API talks to minio:9000, a phone to <your Mac's IP>:9000). Presigned
	// URLs are signed for it. Empty = Endpoint. With a scheme ("https://dev.example.com") it also sets
	// whether those URLs use HTTPS, independently of UseSSL (the Pi: plain HTTP inside Docker, HTTPS
	// through ngrok); without one they follow UseSSL.
	PublicEndpoint string
}

type s3Store struct {
	c      *minio.Client // talks to the bucket
	pc     *minio.Client // signs URLs for clients (= c unless PublicEndpoint is set)
	bucket string
}

func New(o Options) (Store, error) {
	if o.Endpoint == "" {
		return disabled{}, nil
	}
	c, err := minio.New(o.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(o.AccessKey, o.SecretKey, ""),
		Secure: o.UseSSL,
		Region: o.Region,
	})
	if err != nil {
		return nil, err
	}
	if !o.ExistingBucketOnly {
		// Create the bucket on first start (fresh local volumes). Failure isn't fatal: the API still runs.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		ok, err := c.BucketExists(ctx, o.Bucket)
		if err == nil && !ok {
			err = c.MakeBucket(ctx, o.Bucket, minio.MakeBucketOptions{Region: o.Region})
		}
		if err != nil {
			slog.Warn("storage: bucket check failed; uploads may fail", "bucket", o.Bucket, "err", err)
		}
	}
	pc := c
	pubHost, pubSSL := publicEndpoint(o.PublicEndpoint, o.UseSSL)
	if pubHost != "" && (pubHost != o.Endpoint || pubSSL != o.UseSSL) {
		// Signing is local: with Region set, minio-go doesn't call the public host to look the region up.
		if pc, err = minio.New(pubHost, &minio.Options{
			Creds:  credentials.NewStaticV4(o.AccessKey, o.SecretKey, ""),
			Secure: pubSSL,
			Region: o.Region,
		}); err != nil {
			return nil, err
		}
	}
	return &s3Store{c: c, pc: pc, bucket: o.Bucket}, nil
}

// publicEndpoint splits "https://host[:port]" into the host and whether to use HTTPS; a bare host[:port]
// keeps useSSL.
func publicEndpoint(v string, useSSL bool) (host string, ssl bool) {
	v = strings.TrimRight(strings.TrimSpace(v), "/")
	switch {
	case strings.HasPrefix(v, "https://"):
		return strings.TrimPrefix(v, "https://"), true
	case strings.HasPrefix(v, "http://"):
		return strings.TrimPrefix(v, "http://"), false
	}
	return v, useSSL
}

func (s *s3Store) Put(ctx context.Context, key string, content io.Reader, size int64, contentType string) error {
	_, err := s.c.PutObject(ctx, s.bucket, key, content, size, minio.PutObjectOptions{
		ContentType: contentType, DisableMultipart: true, DisableContentSha256: true, SendContentMd5: true,
	})
	return err
}

func (s *s3Store) PutWithMeta(ctx context.Context, key string, content io.Reader, size int64, contentType string, meta map[string]string) error {
	small := size >= 0 && size <= 5<<20
	// minio-go prepends X-Amz-Meta- to UserMetadata keys; keep multipart enabled above 5 MiB to avoid buffering.
	_, err := s.c.PutObject(ctx, s.bucket, key, content, size, minio.PutObjectOptions{
		ContentType: contentType, UserMetadata: meta, DisableMultipart: small, DisableContentSha256: true, SendContentMd5: small,
	})
	return err
}

func (s *s3Store) PresignPut(ctx context.Context, key string, ttl time.Duration) (string, error) {
	u, err := s.pc.PresignedPutObject(ctx, s.bucket, key, ttl)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

func (s *s3Store) PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error) {
	return s.PresignGetWithType(ctx, key, ttl, "")
}

func (s *s3Store) PresignGetWithType(ctx context.Context, key string, ttl time.Duration, contentType string) (string, error) {
	params := url.Values{}
	if contentType != "" {
		params.Set("response-content-type", contentType)
		params.Set("response-content-disposition", "inline")
	}
	u, err := s.pc.PresignedGetObject(ctx, s.bucket, key, ttl, params)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

func (s *s3Store) Get(ctx context.Context, key string, max int64) ([]byte, error) {
	obj, err := s.c.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	defer obj.Close()
	b, err := readMax(obj, max) // GetObject is lazy: a missing object shows here
	if minio.ToErrorResponse(err).Code == "NoSuchKey" {
		return nil, fmt.Errorf("%w: %q", ErrNotFound, key)
	}
	return b, err
}

func (s *s3Store) Open(ctx context.Context, key string) (io.ReadSeekCloser, ObjectInfo, error) {
	obj, err := s.c.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, ObjectInfo{}, err
	}
	// GetObject is lazy; Stat surfaces NoSuchKey before callers start writing HTTP headers.
	info, err := obj.Stat()
	if err != nil {
		_ = obj.Close()
		resp := minio.ToErrorResponse(err)
		if resp.Code == "NoSuchKey" || resp.StatusCode == http.StatusNotFound {
			return nil, ObjectInfo{}, ErrNotFound
		}
		return nil, ObjectInfo{}, err
	}
	return obj, ObjectInfo{Size: info.Size, ModTime: info.LastModified, ContentType: info.ContentType}, nil
}

func readMax(r io.Reader, max int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, fmt.Errorf("storage: object over %d bytes", max)
	}
	return b, nil
}

func (s *s3Store) Delete(ctx context.Context, key string) error {
	return s.c.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
}

func (s *s3Store) Size(ctx context.Context, key string) (int64, error) {
	info, err := s.c.StatObject(ctx, s.bucket, key, minio.StatObjectOptions{})
	if err != nil {
		return 0, err
	}
	return info.Size, nil
}

type disabled struct{}

func (disabled) Put(context.Context, string, io.Reader, int64, string) error {
	return fmt.Errorf("storage not configured (S3_ENDPOINT)")
}
func (disabled) PutWithMeta(context.Context, string, io.Reader, int64, string, map[string]string) error {
	return fmt.Errorf("storage not configured (S3_ENDPOINT)")
}
func (disabled) PresignPut(context.Context, string, time.Duration) (string, error) {
	return "", fmt.Errorf("storage not configured (S3_ENDPOINT)")
}
func (disabled) PresignGet(context.Context, string, time.Duration) (string, error) {
	return "", fmt.Errorf("storage not configured (S3_ENDPOINT)")
}
func (disabled) PresignGetWithType(context.Context, string, time.Duration, string) (string, error) {
	return "", fmt.Errorf("storage not configured (S3_ENDPOINT)")
}
func (disabled) Get(context.Context, string, int64) ([]byte, error) {
	return nil, fmt.Errorf("storage not configured (S3_ENDPOINT)")
}
func (disabled) Open(context.Context, string) (io.ReadSeekCloser, ObjectInfo, error) {
	return nil, ObjectInfo{}, fmt.Errorf("storage not configured (S3_ENDPOINT)")
}
func (disabled) Delete(context.Context, string) error { return nil }
func (disabled) Size(context.Context, string) (int64, error) {
	return 0, fmt.Errorf("storage not configured (S3_ENDPOINT)")
}

// Configured: false while S3_ENDPOINT is empty (every call fails). Background work that only stores files skips
// itself then, instead of failing and retrying.
func Configured(s Store) bool {
	_, off := s.(disabled)
	return !off
}

// Key builds an object key scoped to an owner: "<scope>/<ownerID>/<uuid>.<ext>".
// Scopes: "students" (private docs), "chat", "schools", "posts" (public-ish media).
func Key(scope, ownerID, filename string) string {
	ext := strings.ToLower(path.Ext(filename))
	if len(ext) > 10 {
		ext = ""
	}
	return fmt.Sprintf("%s/%s/%s%s", scope, ownerID, uuid.NewString(), ext)
}
