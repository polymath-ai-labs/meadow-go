package meadow

import (
	"context"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// MeService holds the operations on the signed-in person. Get it from
// [Client]. Every method needs a session token ([WithSessionToken]): an API
// key gets 403 scope_missing.
type MeService struct{ c *Client }

// Get returns the signed-in person, their memberships and the invites they
// can accept (getMe). It answers a person who belongs to no account yet too.
// Needs a session token ([WithSessionToken]): an API key gets 403
// scope_missing.
func (s *MeService) Get(ctx context.Context, opts ...RequestOption) (*Me, error) {
	return callJSON[Me](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewGetMeRequest})
}

// GetPreferences returns the signed-in person's saved dashboard layout
// (getMyPreferences). Needs a session token ([WithSessionToken]): an API key
// gets 403 scope_missing.
func (s *MeService) GetPreferences(ctx context.Context, opts ...RequestOption) (*UserPreferences, error) {
	return callJSON[UserPreferences](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewGetMyPreferencesRequest})
}

// PutPreferences replaces the signed-in person's whole preferences document
// (putMyPreferences). Needs a session token ([WithSessionToken]): an API key
// gets 403 scope_missing.
func (s *MeService) PutPreferences(ctx context.Context, body UserPreferencesWrite, opts ...RequestOption) (*UserPreferences, error) {
	return callJSON[UserPreferences](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewPutMyPreferencesRequest(server, body)
	}})
}
