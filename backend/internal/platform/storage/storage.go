// Package storage hands out short-lived presigned URLs for an S3-compatible bucket.
// The app uploads/downloads directly; the API only decides who may touch which key.
// Works with Cloudflare R2, AWS S3, MinIO or any S3-compatible store. Off while S3_ENDPOINT is empty.
package storage

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type Store interface {
	PresignPut(ctx context.Context, key string, ttl time.Duration) (string, error)
	PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
	Delete(ctx context.Context, key string) error
}

type Options struct {
	Endpoint, Region, Bucket, AccessKey, SecretKey string
	UseSSL                                         bool
}

type s3Store struct {
	c      *minio.Client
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
	return &s3Store{c: c, bucket: o.Bucket}, nil
}

func (s *s3Store) PresignPut(ctx context.Context, key string, ttl time.Duration) (string, error) {
	u, err := s.c.PresignedPutObject(ctx, s.bucket, key, ttl)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

func (s *s3Store) PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error) {
	u, err := s.c.PresignedGetObject(ctx, s.bucket, key, ttl, url.Values{})
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

func (s *s3Store) Delete(ctx context.Context, key string) error {
	return s.c.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
}

type disabled struct{}

func (disabled) PresignPut(context.Context, string, time.Duration) (string, error) {
	return "", fmt.Errorf("storage not configured (S3_ENDPOINT)")
}
func (disabled) PresignGet(context.Context, string, time.Duration) (string, error) {
	return "", fmt.Errorf("storage not configured (S3_ENDPOINT)")
}
func (disabled) Delete(context.Context, string) error { return nil }

// Key builds an object key scoped to an owner: "<scope>/<ownerID>/<uuid>.<ext>".
// Scopes: "students" (private docs), "chat", "schools", "posts" (public-ish media).
func Key(scope, ownerID, filename string) string {
	ext := strings.ToLower(path.Ext(filename))
	if len(ext) > 10 {
		ext = ""
	}
	return fmt.Sprintf("%s/%s/%s%s", scope, ownerID, uuid.NewString(), ext)
}
