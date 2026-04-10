// Package wechat defines the WeChat OAuth provider interface for QR-code login.
package wechat

import "context"

// UserInfo holds the user profile returned after a successful WeChat scan.
type UserInfo struct {
	OpenID   string
	UnionID  string
	Nickname string
	Avatar   string
}

// Provider handles WeChat QR-code login flow.
type Provider interface {
	// CreateQRScene generates a new login QR scene. Returns the scene ID and
	// a URL the frontend renders as a QR code.
	CreateQRScene(ctx context.Context) (sceneID, qrURL string, err error)

	// CheckScanResult checks whether the given scene has been scanned.
	// Returns (nil, false, nil) if not yet scanned.
	CheckScanResult(ctx context.Context, sceneID string) (info *UserInfo, scanned bool, err error)

	// HandleCallback processes the WeChat server callback when a user scans.
	HandleCallback(ctx context.Context, sceneID, openID string) error
}
