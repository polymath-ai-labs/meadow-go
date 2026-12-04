package meadow

import (
	"context"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// ProvidersService reads the sandbox providers and what each can do. Get it
// from [Client].
type ProvidersService struct{ c *Client }

// List returns each sandbox provider with the ways it can run a sandbox
// (Configurations), and the meaning of each capability name
// (listProviders). Send capability names as Capabilities in
// [SandboxCreate] to keep only the providers that have them. Access is
// "direct" when the project stores a usable key for the provider.
func (s *ProvidersService) List(ctx context.Context, opts ...RequestOption) (*ProviderList, error) {
	return callJSON[ProviderList](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewListProvidersRequest})
}

// Get returns one sandbox provider, such as "daytona" (getProvider).
func (s *ProvidersService) Get(ctx context.Context, provider string, opts ...RequestOption) (*Provider, error) {
	if err := pathIDs("provider", provider); err != nil {
		return nil, err
	}
	return callJSON[Provider](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetProviderRequest(server, provider)
	}})
}

// GetAccountFacts calls the provider with the project's stored key and
// returns read-only facts about the account, such as its balance, enabled
// features, regions or team metrics, without creating a sandbox
// (getProviderAccountFacts). What it holds depends on the provider.
// params.Region filters Blaxel's public IP ranges; params.Start and End set
// the window of E2B's team metrics. A provider with no facts reader returns
// 400 unsupported. It is behind the provider-account-facts feature flag,
// which may be off for the account: then it returns a
// [*FeatureDisabledError].
func (s *ProvidersService) GetAccountFacts(ctx context.Context, provider string, params *GetProviderAccountFactsParams, opts ...RequestOption) (*ProviderAccountFacts, error) {
	if err := pathIDs("provider", provider); err != nil {
		return nil, err
	}
	var p GetProviderAccountFactsParams
	if params != nil {
		p = *params
	}
	return callJSON[ProviderAccountFacts](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetProviderAccountFactsRequest(server, provider, &p)
	}})
}
