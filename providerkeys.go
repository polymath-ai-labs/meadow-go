package meadow

import (
	"context"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// ProviderKeysService holds the vendor credential operations. Get it from
// [Client].
type ProviderKeysService struct{ c *Client }

// List returns the stored vendor credentials, without their secrets
// (listProviderKeys).
func (s *ProviderKeysService) List(ctx context.Context, opts ...RequestOption) ([]ProviderKey, error) {
	return callList[ProviderKey](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewListProviderKeysRequest})
}

// Set stores the credential of a vendor, replacing any stored one
// (putProviderKey). Meadow checks it with the vendor before it saves it.
func (s *ProviderKeysService) Set(ctx context.Context, provider ProviderSlug, body ProviderKeyWrite, opts ...RequestOption) (*ProviderKey, error) {
	if err := pathIDs("provider", string(provider)); err != nil {
		return nil, err
	}
	return callJSON[ProviderKey](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewPutProviderKeyRequest(server, provider, body)
	}})
}

// Delete removes the stored credential of a vendor (deleteProviderKey).
func (s *ProviderKeysService) Delete(ctx context.Context, provider ProviderSlug, opts ...RequestOption) error {
	if err := pathIDs("provider", string(provider)); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteProviderKeyRequest(server, provider)
	}}, nil)
}

// Verify checks the stored credential of a vendor again, as Set does, so you
// need not send it again (verifyProviderKey). When the vendor accepts it,
// VerifiedAt is set to now. When it refuses it, the call returns 400
// provider_credentials_rejected and the stored credential is left as it was.
// A provider with no stored credential gets 404. Needs the admin scope, or an
// owner or admin.
func (s *ProviderKeysService) Verify(ctx context.Context, provider ProviderSlug, opts ...RequestOption) (*ProviderKey, error) {
	if err := pathIDs("provider", string(provider)); err != nil {
		return nil, err
	}
	return callJSON[ProviderKey](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewVerifyProviderKeyRequest(server, provider)
	}})
}
