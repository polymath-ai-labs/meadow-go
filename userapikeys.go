package meadow

import (
	"context"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// UserAPIKeysService manages your personal model provider API keys. Meadow
// keeps each key encrypted and never returns it. Get it from [Client].
type UserAPIKeysService struct{ c *Client }

// List returns your stored personal model provider API keys without their
// secrets (listUserAPIKeys).
func (s *UserAPIKeysService) List(ctx context.Context, opts ...RequestOption) ([]UserAPIKey, error) {
	return callList[UserAPIKey](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewListUserAPIKeysRequest})
}

// Put stores or replaces a personal API key for provider. An empty name
// acts on the default key (putUserAPIKey); any other name acts on that
// named key (putNamedUserAPIKey). Calls with CreateOnly or
// ExpectedUpdatedAt set are sent once on a 5xx or a lost connection.
func (s *UserAPIKeysService) Put(ctx context.Context, provider PersonalAPIKeyProvider, name string, body UserAPIKeyPut, opts ...RequestOption) (*UserAPIKey, error) {
	if err := pathIDs(userAPIKeyPath(provider, name)...); err != nil {
		return nil, err
	}
	safe := (body.CreateOnly == nil || !*body.CreateOnly) && body.ExpectedUpdatedAt == nil
	return callJSON[UserAPIKey](ctx, s.c, call{opts: opts, safe: safe, build: func(server string) (*http.Request, error) {
		if name == "" {
			return apigen.NewPutUserAPIKeyRequest(server, provider, body)
		}
		return apigen.NewPutNamedUserAPIKeyRequest(server, provider, name, body)
	}})
}

// Delete removes a stored personal API key for provider. An empty name acts
// on the default key (deleteUserAPIKey); any other name removes that named
// key (deleteNamedUserAPIKey).
func (s *UserAPIKeysService) Delete(ctx context.Context, provider PersonalAPIKeyProvider, name string, opts ...RequestOption) error {
	if err := pathIDs(userAPIKeyPath(provider, name)...); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		if name == "" {
			return apigen.NewDeleteUserAPIKeyRequest(server, provider)
		}
		return apigen.NewDeleteNamedUserAPIKeyRequest(server, provider, name)
	}}, nil)
}

// userAPIKeyPath is the pairs pathIDs checks for a personal API key: the
// provider, and the name when there is one.
func userAPIKeyPath(provider PersonalAPIKeyProvider, name string) []string {
	pairs := []string{"provider", string(provider)}
	if name != "" {
		pairs = append(pairs, "name", name)
	}
	return pairs
}
