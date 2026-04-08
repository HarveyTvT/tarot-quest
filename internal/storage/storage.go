// Package storage defines the object storage interface used by Tarot
// Quest. The production implementation wraps Aliyun OSS; an in-memory
// implementation is provided for tests and local development without
// real cloud credentials.
//
// Object keys follow the convention "tarot/<resource>/<id>/<file>".
// For example, a TTS audio file for reading 42, message 117 lives at:
//
//	tarot/readings/42/messages/117.mp3
package storage

import (
	"context"
	"errors"
	"io"
	"time"
)

// ErrObjectNotFound is returned when an operation references an
// object key that does not exist.
var ErrObjectNotFound = errors.New("object not found")

// Storage is the abstraction over an object store. All implementations
// must be safe for concurrent use.
type Storage interface {
	// Put writes body to the given key. contentType is propagated to
	// the underlying store; contentLength is required by some
	// implementations (notably OSS) to avoid buffering the full body
	// in memory. Pass -1 if unknown.
	Put(ctx context.Context, key string, body io.Reader, contentType string, contentLength int64) error

	// PresignGetURL returns a time-limited signed URL that allows a
	// browser or other client to fetch the object via plain HTTP GET.
	// Returns ErrObjectNotFound if the key does not exist (memory
	// implementation only — OSS does not check existence to avoid an
	// extra round trip).
	PresignGetURL(ctx context.Context, key string, ttl time.Duration) (string, error)
}
