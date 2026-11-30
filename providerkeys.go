package meadow

import (
	"context"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// ProviderKeysService holds the vendor credential operations. Get it from
// [Client].
type ProviderKeysService struct{ c *Client }

// List returns every stored vendor credential, one entry per key, sorted by
// provider and then by Position, without their secrets (listProviderKeys).
// A model provider can hold several named keys; see
// [ProviderKeysService.SetKey].
func (s *ProviderKeysService) List(ctx context.Context, opts ...RequestOption) ([]ProviderKey, error) {
	return callList[ProviderKey](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewListProviderKeysRequest})
}

// Set stores the credential of a vendor, replacing any stored one
// (putProviderKey). Meadow checks it with the vendor before it saves it. With
// several named keys, it acts on the key at position 1.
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

// SetKey stores or replaces the key called name of a provider
// (putNamedProviderKey). A new name adds a key, last in the order unless
// Position says otherwise; an existing name replaces that key's credential
// and project_ids, and the settings body sends. Meadow checks the credential
// with the vendor first, as [ProviderKeysService.Set] does. A model provider
// holds up to 10 keys (an 11th returns 400 provider_key_limit_reached);
// daytona and modal hold one. Name a key in project routing as
// "provider:name".
func (s *ProviderKeysService) SetKey(ctx context.Context, provider ProviderSlug, name string, body NamedProviderKeyWrite, opts ...RequestOption) (*ProviderKey, error) {
	if err := pathIDs("provider", string(provider), "name", name); err != nil {
		return nil, err
	}
	return callJSON[ProviderKey](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewPutNamedProviderKeyRequest(server, provider, name, body)
	}})
}

// UpdateKey changes the settings of the key called name, such as its name,
// position, models or projects, and keeps its credential
// (updateNamedProviderKey). It sends only the fields body sets.
func (s *ProviderKeysService) UpdateKey(ctx context.Context, provider ProviderSlug, name string, body ProviderKeyUpdate, opts ...RequestOption) (*ProviderKey, error) {
	if err := pathIDs("provider", string(provider), "name", name); err != nil {
		return nil, err
	}
	return callJSON[ProviderKey](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewUpdateNamedProviderKeyRequest(server, provider, name, body)
	}})
}

// DeleteKey removes the key called name of a provider
// (deleteNamedProviderKey).
func (s *ProviderKeysService) DeleteKey(ctx context.Context, provider ProviderSlug, name string, opts ...RequestOption) error {
	if err := pathIDs("provider", string(provider), "name", name); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteNamedProviderKeyRequest(server, provider, name)
	}}, nil)
}

// VerifyKey checks the stored credential of the key called name with the
// vendor again, as [ProviderKeysService.Verify] does for the provider's
// first key (verifyNamedProviderKey).
func (s *ProviderKeysService) VerifyKey(ctx context.Context, provider ProviderSlug, name string, opts ...RequestOption) (*ProviderKey, error) {
	if err := pathIDs("provider", string(provider), "name", name); err != nil {
		return nil, err
	}
	return callJSON[ProviderKey](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewVerifyNamedProviderKeyRequest(server, provider, name)
	}})
}

// Reorder sets the order a provider's keys are tried in
// (reorderProviderKeys). names lists every key name of the provider once,
// first to last; the first is the key the provider-level methods act on. It
// returns the provider's keys in their new order.
func (s *ProviderKeysService) Reorder(ctx context.Context, provider ProviderSlug, names []string, opts ...RequestOption) ([]ProviderKey, error) {
	if err := pathIDs("provider", string(provider)); err != nil {
		return nil, err
	}
	body := apigen.ProviderKeyOrder{Order: names}
	return callList[ProviderKey](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewReorderProviderKeysRequest(server, provider, body)
	}})
}
