package wechat_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/wechat"
)

func TestMockProvider_CreateQR(t *testing.T) {
	p := wechat.NewMockProvider()

	scene, url, err := p.CreateQRScene(context.Background())
	require.NoError(t, err)
	require.NotEmpty(t, scene)
	require.NotEmpty(t, url)
}

func TestMockProvider_ScanFlow(t *testing.T) {
	p := wechat.NewMockProvider()

	scene, _, err := p.CreateQRScene(context.Background())
	require.NoError(t, err)

	// Before scan: not scanned.
	info, scanned, err := p.CheckScanResult(context.Background(), scene)
	require.NoError(t, err)
	require.False(t, scanned)
	require.Nil(t, info)

	// Simulate a scan.
	p.SimulateScan(scene, "test-openid-123")

	// After scan: returns user info.
	info, scanned, err = p.CheckScanResult(context.Background(), scene)
	require.NoError(t, err)
	require.True(t, scanned)
	require.Equal(t, "test-openid-123", info.OpenID)
	require.NotEmpty(t, info.Nickname)
}

func TestMockProvider_HandleCallback(t *testing.T) {
	p := wechat.NewMockProvider()

	scene, _, _ := p.CreateQRScene(context.Background())

	err := p.HandleCallback(context.Background(), scene, "cb-openid")
	require.NoError(t, err)

	info, scanned, err := p.CheckScanResult(context.Background(), scene)
	require.NoError(t, err)
	require.True(t, scanned)
	require.Equal(t, "cb-openid", info.OpenID)
}
