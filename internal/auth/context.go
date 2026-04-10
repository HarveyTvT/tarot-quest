package auth

import "context"

type contextKey struct{}

// UserContext is the authenticated (or anonymous) identity attached to each request
// by the JWT middleware.
type UserContext struct {
	UserID        int64
	Role          string // "user" or "admin"
	Tier          string // "free" or "paid"
	IsAnonymous   bool
	AnonSessionID string // from X-Anon-Session header when anonymous
}

// NewContext returns a new context with the given UserContext.
func NewContext(ctx context.Context, uc *UserContext) context.Context {
	return context.WithValue(ctx, contextKey{}, uc)
}

// FromContext extracts the UserContext. Returns nil if not present.
func FromContext(ctx context.Context) *UserContext {
	uc, _ := ctx.Value(contextKey{}).(*UserContext)
	return uc
}
