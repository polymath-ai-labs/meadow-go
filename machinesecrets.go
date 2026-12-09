package meadow

import (
	"context"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// MachineSecretsService stores the project's machine secrets: values Meadow
// writes into a machine as environment variables or mode 0600 files under
// $HOME. A create names them with MachineSecrets in [MachineCreate], or
// [MachinesService.AttachMachineSecret] writes one into a running machine.
// Meadow never returns a value. The methods need the admin scope. Get it
// from [Client].
type MachineSecretsService struct{ c *Client }

// List returns the project's machine secrets, sorted by name, without their
// values (listMachineSecrets).
func (s *MachineSecretsService) List(ctx context.Context, opts ...RequestOption) ([]MachineSecret, error) {
	return callList[MachineSecret](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewListMachineSecretsRequest})
}

// Put stores the secret under name, in place of any earlier one
// (putMachineSecret). Set body.Kind to [MachineSecretKindEnv] or
// [MachineSecretKindFile], body.Target to the variable name or path relative
// to $HOME, and body.Value to the secret value. Machines that already
// started keep the copy they hold.
func (s *MachineSecretsService) Put(ctx context.Context, name string, body MachineSecretPut, opts ...RequestOption) (*MachineSecret, error) {
	if err := pathIDs("name", name); err != nil {
		return nil, err
	}
	return callJSON[MachineSecret](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewPutMachineSecretRequest(server, name, body)
	}})
}

// Delete deletes the secret (deleteMachineSecret). A machine that already
// holds it keeps its copy until it ends.
func (s *MachineSecretsService) Delete(ctx context.Context, name string, opts ...RequestOption) error {
	if err := pathIDs("name", name); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteMachineSecretRequest(server, name)
	}}, nil)
}
