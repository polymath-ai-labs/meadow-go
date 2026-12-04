package meadow

import (
	"context"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// NetworksService makes, lists and deletes private networks for the
// sandboxes of the key's project. A sandbox joins one at create, with
// PrivateNetworkID in [SandboxCreate]. Get it from [Client].
//
// Every method is behind the sandbox-private-network feature flag, which
// is off by default, so it may be off for the account: then the call
// returns a [*FeatureDisabledError].
type NetworksService struct{ c *Client }

// Create makes a network on one provider and one of the project's provider
// keys (createSandboxNetwork). On Modal every sandbox of the same workspace
// and region can reach the others, so a Modal network needs
// body.AcceptProviderWideMesh. It is sent once.
func (s *NetworksService) Create(ctx context.Context, body SandboxNetworkCreate, opts ...RequestOption) (*SandboxNetwork, error) {
	return callJSON[SandboxNetwork](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateSandboxNetworkRequest(server, body)
	}})
}

// List returns the project's networks that are not deleted, newest first,
// each with its live members (listSandboxNetworks).
func (s *NetworksService) List(ctx context.Context, opts ...RequestOption) ([]SandboxNetwork, error) {
	return callList[SandboxNetwork](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewListSandboxNetworksRequest})
}

// Get reads a network with its live members (getSandboxNetwork).
func (s *NetworksService) Get(ctx context.Context, networkID string, opts ...RequestOption) (*SandboxNetwork, error) {
	if err := pathIDs("networkID", networkID); err != nil {
		return nil, err
	}
	return callJSON[SandboxNetwork](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetSandboxNetworkRequest(server, networkID)
	}})
}

// Delete deletes a network (deleteSandboxNetwork). A network with a live
// member returns 409: delete its sandboxes first. It is safe to send again.
func (s *NetworksService) Delete(ctx context.Context, networkID string, opts ...RequestOption) error {
	if err := pathIDs("networkID", networkID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteSandboxNetworkRequest(server, networkID)
	}}, nil)
}
