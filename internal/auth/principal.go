package auth

import (
	"context"

	"github.com/google/uuid"
)

// Kind is how the request was authenticated.
type Kind string

const (
	// KindAPIKey means Authorization: Bearer with a tenant API key.
	KindAPIKey Kind = "api_key"
	// KindSession means the eventrail_session cookie.
	KindSession Kind = "session"
)

// Principal is the authenticated caller stored on the request context.
type Principal struct {
	TenantID uuid.UUID
	UserID   *uuid.UUID
	Kind     Kind
}

type principalKey struct{}

// PrincipalFrom returns the principal set by the Tenant middleware.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}

func withPrincipal(ctx context.Context, p Principal) context.Context {
	ctx = context.WithValue(ctx, principalKey{}, p)
	ctx = context.WithValue(ctx, tenantIDKey{}, p.TenantID)
	return ctx
}
