package wechat

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"sync"
)

type sceneState struct {
	scanned bool
	openID  string
}

// MockProvider is a test/dev WeChat provider with in-memory scene tracking.
type MockProvider struct {
	mu     sync.Mutex
	scenes map[string]*sceneState
}

func NewMockProvider() *MockProvider {
	return &MockProvider{scenes: make(map[string]*sceneState)}
}

func (m *MockProvider) CreateQRScene(_ context.Context) (string, string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	scene := hex.EncodeToString(b)

	m.mu.Lock()
	m.scenes[scene] = &sceneState{}
	m.mu.Unlock()

	url := fmt.Sprintf("https://mock-wechat.example.com/qr/%s", scene)
	slog.Info("mock wechat: QR scene created", slog.String("scene", scene))
	return scene, url, nil
}

func (m *MockProvider) CheckScanResult(_ context.Context, sceneID string) (*UserInfo, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	s, ok := m.scenes[sceneID]
	if !ok {
		return nil, false, fmt.Errorf("unknown scene %s", sceneID)
	}
	if !s.scanned {
		return nil, false, nil
	}
	return &UserInfo{
		OpenID:   s.openID,
		Nickname: "MockUser",
		Avatar:   "https://mock-wechat.example.com/avatar.png",
	}, true, nil
}

func (m *MockProvider) HandleCallback(_ context.Context, sceneID, openID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	s, ok := m.scenes[sceneID]
	if !ok {
		return fmt.Errorf("unknown scene %s", sceneID)
	}
	s.scanned = true
	s.openID = openID
	slog.Info("mock wechat: callback processed", slog.String("scene", sceneID), slog.String("openid", openID))
	return nil
}

// SimulateScan is a test helper that marks a scene as scanned by the given openID.
func (m *MockProvider) SimulateScan(sceneID, openID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.scenes[sceneID]; ok {
		s.scanned = true
		s.openID = openID
	}
}
