// Package sms defines the SMS provider interface for sending verification codes.
package sms

import "context"

// Provider sends SMS verification codes.
type Provider interface {
	SendCode(ctx context.Context, phone, code string) error
}
