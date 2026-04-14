package domain

import "context"

// AuthorizationResult is the authorization decision from client-admin.
type AuthorizationResult struct {
	Allowed bool
	Reason  string
}

// AuthorizationChecker abstracts the client-admin's authorize endpoint.
type AuthorizationChecker interface {
	CheckAuthorization(ctx context.Context, clientID string, path string) (*AuthorizationResult, error)
}
