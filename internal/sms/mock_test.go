package sms_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/sms"
)

func TestMockProvider_SendCode(t *testing.T) {
	p := sms.NewMockProvider()

	err := p.SendCode(context.Background(), "13800138000", "123456")
	require.NoError(t, err)
}

func TestMockProvider_LastCode(t *testing.T) {
	p := sms.NewMockProvider()

	_ = p.SendCode(context.Background(), "13800138000", "654321")

	phone, code := p.LastCode()
	require.Equal(t, "13800138000", phone)
	require.Equal(t, "654321", code)
}
