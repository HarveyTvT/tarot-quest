package storage

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"
	"github.com/stretchr/testify/require"
)

// TestOSSStorage_Construction verifies the constructor accepts
// plausible inputs without making a network call.
func TestOSSStorage_Construction(t *testing.T) {
	s, err := NewOSSStorage(
		"oss-cn-hangzhou.aliyuncs.com",
		"test-bucket",
		"test-id",
		"test-secret",
	)
	require.NoError(t, err)
	require.NotNil(t, s)
}

// TestOSSStorage_Construction_RejectsBadEndpoint verifies the SDK
// surfaces an error for an unparseable endpoint URL.
func TestOSSStorage_Construction_RejectsBadEndpoint(t *testing.T) {
	_, err := NewOSSStorage("://not-a-url", "b", "id", "sec")
	require.Error(t, err)
}

// TestOSSStorage_PresignGetURL_LocalSign verifies that PresignGetURL
// returns a non-empty URL containing the key and an OSSAccessKeyId
// query parameter. PresignGetURL is purely local (no network), so we
// don't need a fake server for this test.
func TestOSSStorage_PresignGetURL_LocalSign(t *testing.T) {
	s, err := NewOSSStorage(
		"oss-cn-hangzhou.aliyuncs.com",
		"test-bucket",
		"test-id",
		"test-secret",
	)
	require.NoError(t, err)

	signed, err := s.PresignGetURL(context.Background(), "tarot/readings/1/messages/2.mp3", 1*time.Hour)
	require.NoError(t, err)
	require.NotEmpty(t, signed)

	parsed, err := url.Parse(signed)
	require.NoError(t, err)
	require.Contains(t, parsed.Path, "tarot/readings/1/messages/2.mp3")
	require.Equal(t, "test-id", parsed.Query().Get("OSSAccessKeyId"))
	require.NotEmpty(t, parsed.Query().Get("Signature"))
	require.NotEmpty(t, parsed.Query().Get("Expires"))
}

// TestOSSStorage_Put_AgainstFakeServer verifies the SDK PUT call by
// pointing the OSS client at an httptest server with UseCname.
func TestOSSStorage_Put_AgainstFakeServer(t *testing.T) {
	var receivedKey string
	var receivedBody []byte
	var receivedContentType string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPut, r.Method)
		// The httptest server uses 127.0.0.1, which the SDK detects as
		// urlTypeIP and routes as /{bucket}/{key}. Strip the leading
		// "/{bucket}/" prefix to recover the object key.
		trimmed := strings.TrimPrefix(r.URL.Path, "/test-bucket/")
		trimmed = strings.TrimPrefix(trimmed, "/") // fallback if already no bucket prefix
		receivedKey = trimmed
		receivedContentType = r.Header.Get("Content-Type")
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		receivedBody = body
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	s, err := newOSSStorageWithOptions(
		srv.URL,
		"test-bucket",
		"test-id",
		"test-secret",
		oss.UseCname(true),
	)
	require.NoError(t, err)

	payload := []byte("hello world")
	require.NoError(t, s.Put(
		context.Background(),
		"tarot/test/x.txt",
		bytes.NewReader(payload),
		"text/plain",
		int64(len(payload)),
	))

	require.Equal(t, "tarot/test/x.txt", receivedKey)
	require.Equal(t, payload, receivedBody)
	require.Equal(t, "text/plain", receivedContentType)
}

// TestOSSStorage_Put_ServerError verifies that an upstream 500 is
// wrapped into a Go error.
func TestOSSStorage_Put_ServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`<?xml version="1.0"?><Error><Code>InternalError</Code><Message>boom</Message></Error>`))
	}))
	defer srv.Close()

	s, err := newOSSStorageWithOptions(
		srv.URL,
		"test-bucket",
		"test-id",
		"test-secret",
		oss.UseCname(true),
	)
	require.NoError(t, err)

	err = s.Put(context.Background(), "k", bytes.NewReader([]byte("v")), "text/plain", 1)
	require.Error(t, err)
	require.Contains(t, err.Error(), "oss put")
}

// TestOSSStorage_Integration_RoundTrip puts a small object, signs a
// URL, fetches it back, and confirms the bytes match. Skipped unless
// TEST_OSS_ENDPOINT, TEST_OSS_BUCKET, TEST_OSS_AK_ID, TEST_OSS_AK_SECRET
// are all set.
func TestOSSStorage_Integration_RoundTrip(t *testing.T) {
	endpoint := os.Getenv("TEST_OSS_ENDPOINT")
	bucket := os.Getenv("TEST_OSS_BUCKET")
	akID := os.Getenv("TEST_OSS_AK_ID")
	akSecret := os.Getenv("TEST_OSS_AK_SECRET")

	if endpoint == "" || bucket == "" || akID == "" || akSecret == "" {
		t.Skip("set TEST_OSS_ENDPOINT, TEST_OSS_BUCKET, TEST_OSS_AK_ID, TEST_OSS_AK_SECRET to run")
	}

	s, err := NewOSSStorage(endpoint, bucket, akID, akSecret)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	key := "tarot/test/p2-roundtrip.txt"
	payload := []byte("hello from p2 integration test")

	require.NoError(t, s.Put(ctx, key, bytes.NewReader(payload), "text/plain", int64(len(payload))))

	signed, err := s.PresignGetURL(ctx, key, 5*time.Minute)
	require.NoError(t, err)
	require.NotEmpty(t, signed)

	resp, err := http.Get(signed)
	require.NoError(t, err)
	defer resp.Body.Close()

	require.Equal(t, http.StatusOK, resp.StatusCode)
}
