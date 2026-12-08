package auth

import "context"

// RejectSessions always fails session lookup.
// Tests that only exercise API key auth can pass it to Tenant.
type RejectSessions struct{}

// GetSessionUser implements sessionLookup.
func (RejectSessions) GetSessionUser(context.Context, string) (SessionUser, error) {
	return SessionUser{}, ErrNotFound
}
