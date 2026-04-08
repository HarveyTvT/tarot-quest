package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"sync"
	"time"
)

// MemoryStorage is an in-process implementation of Storage. It is
// intended for tests and local development. URLs returned by
// PresignGetURL are not real HTTP URLs — they are deterministic
// strings of the form "memory://<key>" used to verify wiring.
type MemoryStorage struct {
	mu    sync.RWMutex
	items map[string]memoryObject
}

type memoryObject struct {
	data        []byte
	contentType string
}

// NewMemoryStorage returns an empty MemoryStorage.
func NewMemoryStorage() *MemoryStorage {
	return &MemoryStorage{items: make(map[string]memoryObject)}
}

func (m *MemoryStorage) Put(_ context.Context, key string, body io.Reader, contentType string, _ int64) error {
	buf := &bytes.Buffer{}
	if _, err := io.Copy(buf, body); err != nil {
		return fmt.Errorf("read body: %w", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.items[key] = memoryObject{data: buf.Bytes(), contentType: contentType}
	return nil
}

func (m *MemoryStorage) PresignGetURL(_ context.Context, key string, _ time.Duration) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if _, ok := m.items[key]; !ok {
		return "", fmt.Errorf("%w: %s", ErrObjectNotFound, key)
	}
	return "memory://" + key, nil
}

// GetForTest returns the stored bytes for a key. Only intended for
// tests; production code goes through PresignGetURL.
func (m *MemoryStorage) GetForTest(key string) ([]byte, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	o, ok := m.items[key]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrObjectNotFound, key)
	}
	return o.data, nil
}
