package meadow

import (
	"context"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// ProviderKeysService holds the vendor credential operations. Get it from
// [Client].
//
// A provider key belongs to one project, and a project holds up to 10 keys
// of each provider. Every method but [ProviderKeysService.List] and
// [ProviderKeysService.Copy] acts on the keys of the project in context: the
// API key's own project, or for a session token ([WithSessionToken]) the
// project named in the x-meadow-project header. A session token must send
// that header on those methods, with [WithHeader] on the call or
// [WithDefaultHeader] on the client; without it the call returns 400
// parameter_missing.
type ProviderKeysService struct{ c *Client }

// List returns the stored vendor credentials, one entry per key, sorted by
// provider and then by Position, without their secrets (listProviderKeys).
// An API key sees the keys of its own project. A session token that sends
// x-meadow-project sees that project's keys, and one that sends none sees
// every key of the projects the person may see, each with its ProjectID.
// A provider can hold several named keys; see [ProviderKeysService.SetKey].
func (s *ProviderKeysService) List(ctx context.Context, opts ...RequestOption) ([]ProviderKey, error) {
	return callList[ProviderKey](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewListProviderKeysRequest})
}

// Set stores the credential of a vendor, replacing any stored one
// (putProviderKey). Meadow checks it with the vendor before it saves it. With
// several named keys, it acts on the key at position 1. A new key belongs to
// the project in context. ProjectID may name that same project, and must
// when there is none; any other project returns 400.
func (s *ProviderKeysService) Set(ctx context.Context, provider ProviderSlug, body ProviderKeyWrite, opts ...RequestOption) (*ProviderKey, error) {
	if err := pathIDs("provider", string(provider)); err != nil {
		return nil, err
	}
	return callJSON[ProviderKey](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewPutProviderKeyRequest(server, provider, body)
	}})
}

// Delete removes the key at position 1 of a vendor (deleteProviderKey). The
// provider's other keys move up. A daytona or modal key that still has
// sandboxes starting, running or stopping on it is not deleted: the call
// returns 409 provider_key_in_use. Disable it with
// [ProviderKeysService.UpdateKey] instead, and delete it once they end.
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

// SetKey stores or replaces the key called name of a provider in the
// project in context (putNamedProviderKey). A new name adds a key, last in
// the order unless Position says otherwise; an existing name replaces that
// key's credential and the settings body sends. Meadow checks the
// credential with the vendor first, as [ProviderKeysService.Set] does. A
// project holds up to 10 keys of each provider, daytona and modal included
// (an 11th returns 400 provider_key_limit_reached). Name a key in project
// routing as "provider:name".
func (s *ProviderKeysService) SetKey(ctx context.Context, provider ProviderSlug, name string, body NamedProviderKeyWrite, opts ...RequestOption) (*ProviderKey, error) {
	if err := pathIDs("provider", string(provider), "name", name); err != nil {
		return nil, err
	}
	return callJSON[ProviderKey](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewPutNamedProviderKeyRequest(server, provider, name, body)
	}})
}

// UpdateKey changes the settings of the key called name, such as its name,
// position, models or Disabled, and keeps its credential
// (updateNamedProviderKey). It sends only the fields body sets. A key cannot
// move between projects: use [ProviderKeysService.Copy].
func (s *ProviderKeysService) UpdateKey(ctx context.Context, provider ProviderSlug, name string, body ProviderKeyUpdate, opts ...RequestOption) (*ProviderKey, error) {
	if err := pathIDs("provider", string(provider), "name", name); err != nil {
		return nil, err
	}
	return callJSON[ProviderKey](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewUpdateNamedProviderKeyRequest(server, provider, name, body)
	}})
}

// DeleteKey removes the key called name of a provider
// (deleteNamedProviderKey). The keys after it move up. A daytona or modal
// key with sandboxes still on it returns 409 provider_key_in_use, as
// [ProviderKeysService.Delete] does.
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

// Copy copies provider keys of other projects into the project projectID,
// as new keys that belong to it alone (copyProviderKeys). keyIDs are the ID
// of each key, from [ProviderKeysService.List]. Each copy gets a new ID and
// the same credential and settings, and goes last among the project's keys
// of its provider. It returns the copies in the order asked.
//
// All or nothing: an unknown key is 404 provider_key_not_found, a key the
// project already has is 400 parameter_invalid, and a provider past 10 keys
// is 400 provider_key_limit_reached. It is sent once on a 5xx or a lost
// connection: list the keys before you copy again. Needs a session token
// ([WithSessionToken]) of an owner or admin.
func (s *ProviderKeysService) Copy(ctx context.Context, projectID string, keyIDs []string, opts ...RequestOption) ([]ProviderKey, error) {
	if err := pathIDs("projectID", projectID); err != nil {
		return nil, err
	}
	body := apigen.ProviderKeyCopy{KeyIds: keyIDs}
	return callList[ProviderKey](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewCopyProviderKeysRequest(server, projectID, body)
	}})
}
