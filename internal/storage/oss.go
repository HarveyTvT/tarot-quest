package storage

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"
)

// OSSStorage implements Storage against Aliyun OSS. It expects a
// private bucket; PresignGetURL produces a temporary signed URL using
// the bucket's credentials.
type OSSStorage struct {
	client *oss.Client
	bucket *oss.Bucket
}

// NewOSSStorage constructs an OSSStorage for production use. endpoint
// is the OSS region endpoint (e.g. "oss-cn-hangzhou.aliyuncs.com");
// bucketName is the target bucket; accessKeyID and accessKeySecret are
// the credentials.
func NewOSSStorage(endpoint, bucketName, accessKeyID, accessKeySecret string) (*OSSStorage, error) {
	return newOSSStorageWithOptions(endpoint, bucketName, accessKeyID, accessKeySecret)
}

// newOSSStorageWithOptions is the underlying constructor used by both
// NewOSSStorage (production, no extra options) and tests in this
// package (with oss.UseCname so an httptest server can stand in for
// the real OSS endpoint without virtual-host bucket prefixing).
func newOSSStorageWithOptions(endpoint, bucketName, accessKeyID, accessKeySecret string, opts ...oss.ClientOption) (*OSSStorage, error) {
	client, err := oss.New(endpoint, accessKeyID, accessKeySecret, opts...)
	if err != nil {
		return nil, fmt.Errorf("oss new client: %w", err)
	}
	bucket, err := client.Bucket(bucketName)
	if err != nil {
		return nil, fmt.Errorf("oss open bucket: %w", err)
	}
	return &OSSStorage{client: client, bucket: bucket}, nil
}

func (s *OSSStorage) Put(ctx context.Context, key string, body io.Reader, contentType string, contentLength int64) error {
	options := []oss.Option{}
	if contentType != "" {
		options = append(options, oss.ContentType(contentType))
	}
	if contentLength >= 0 {
		options = append(options, oss.ContentLength(contentLength))
	}
	if err := s.bucket.PutObject(key, body, options...); err != nil {
		return fmt.Errorf("oss put %s: %w", key, err)
	}
	_ = ctx // The OSS SDK does not yet take a context; future bumps may.
	return nil
}

func (s *OSSStorage) PresignGetURL(ctx context.Context, key string, ttl time.Duration) (string, error) {
	url, err := s.bucket.SignURL(key, oss.HTTPGet, int64(ttl.Seconds()))
	if err != nil {
		return "", fmt.Errorf("oss sign %s: %w", key, err)
	}
	_ = ctx
	return url, nil
}
