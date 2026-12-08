package meadow

import (
	"context"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// NetworksService creates, lists, reads and deletes private networks, which
// let machines of one project on one provider reach each other. A machine
// joins one at create, with PrivateNetworkID in [MachineCreate]. Get it from
// [Client].
type NetworksService struct{ c *Client }

// Create makes a private network on one provider and one of the project's
// provider keys (createMachineNetwork). A Modal network needs
// body.AcceptProviderWideMesh. It is sent once.
func (s *NetworksService) Create(ctx context.Context, body MachineNetworkCreate, opts ...RequestOption) (*MachineNetwork, error) {
	return callJSON[MachineNetwork](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateMachineNetworkRequest(server, body)
	}})
}

// List returns the project's networks that are not deleted, newest first,
// each with its live members (listMachineNetworks).
func (s *NetworksService) List(ctx context.Context, opts ...RequestOption) ([]MachineNetwork, error) {
	return callList[MachineNetwork](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewListMachineNetworksRequest})
}

// Get reads a network (getMachineNetwork).
func (s *NetworksService) Get(ctx context.Context, networkID string, opts ...RequestOption) (*MachineNetwork, error) {
	if err := pathIDs("networkID", networkID); err != nil {
		return nil, err
	}
	return callJSON[MachineNetwork](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetMachineNetworkRequest(server, networkID)
	}})
}

// Delete deletes a network (deleteMachineNetwork). A network with a live
// member returns 409: delete its machines first.
func (s *NetworksService) Delete(ctx context.Context, networkID string, opts ...RequestOption) error {
	if err := pathIDs("networkID", networkID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteMachineNetworkRequest(server, networkID)
	}}, nil)
}
