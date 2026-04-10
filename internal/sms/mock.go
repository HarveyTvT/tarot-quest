package sms

import (
	"context"
	"log/slog"
	"sync"
)

// MockProvider is a test/dev SMS provider that logs codes instead of sending them.
type MockProvider struct {
	mu        sync.Mutex
	lastPhone string
	lastCode  string
}

func NewMockProvider() *MockProvider {
	return &MockProvider{}
}

func (m *MockProvider) SendCode(_ context.Context, phone, code string) error {
	slog.Info("mock sms: code sent", slog.String("phone", phone), slog.String("code", code))
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastPhone = phone
	m.lastCode = code
	return nil
}

// LastCode returns the most recently sent phone+code pair. Useful in tests.
func (m *MockProvider) LastCode() (phone, code string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastPhone, m.lastCode
}
