package storage_test

import (
	"bytes"
	"context"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/storage"
)

func TestMemoryStorage_PutAndGet(t *testing.T) {
	s := storage.NewMemoryStorage()
	ctx := context.Background()

	body := []byte("hello world")
	require.NoError(t, s.Put(ctx, "tarot/test/x.txt", bytes.NewReader(body), "text/plain", int64(len(body))))

	got, err := s.GetForTest("tarot/test/x.txt")
	require.NoError(t, err)
	require.Equal(t, body, got)
}

func TestMemoryStorage_PresignReturnsRetrievableURL(t *testing.T) {
	s := storage.NewMemoryStorage()
	ctx := context.Background()

	body := []byte("audio bytes")
	require.NoError(t, s.Put(ctx, "tarot/readings/1/messages/2.mp3", bytes.NewReader(body), "audio/mpeg", int64(len(body))))

	url, err := s.PresignGetURL(ctx, "tarot/readings/1/messages/2.mp3", 1*time.Hour)
	require.NoError(t, err)
	require.NotEmpty(t, url)

	// MemoryStorage's URLs encode the key directly so the test can
	// verify retrieval without spinning up an HTTP server.
	require.Contains(t, url, "tarot/readings/1/messages/2.mp3")
}

func TestMemoryStorage_PresignMissingKey(t *testing.T) {
	s := storage.NewMemoryStorage()
	_, err := s.PresignGetURL(context.Background(), "missing", 1*time.Hour)
	require.Error(t, err)
}

func TestMemoryStorage_PutOverwrites(t *testing.T) {
	s := storage.NewMemoryStorage()
	ctx := context.Background()

	require.NoError(t, s.Put(ctx, "k", bytes.NewReader([]byte("v1")), "text/plain", 2))
	require.NoError(t, s.Put(ctx, "k", bytes.NewReader([]byte("v2")), "text/plain", 2))

	got, err := s.GetForTest("k")
	require.NoError(t, err)
	require.Equal(t, []byte("v2"), got)
}

func TestMemoryStorage_PutReadsFromReader(t *testing.T) {
	s := storage.NewMemoryStorage()
	ctx := context.Background()

	src := io.MultiReader(
		bytes.NewReader([]byte("part1")),
		bytes.NewReader([]byte("part2")),
	)
	require.NoError(t, s.Put(ctx, "k", src, "application/octet-stream", 10))

	got, err := s.GetForTest("k")
	require.NoError(t, err)
	require.Equal(t, []byte("part1part2"), got)
}
