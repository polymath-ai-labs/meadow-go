package meadow

import (
	"context"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// EgressSecretsService stores the project's egress secrets: header values
// the provider adds to a machine's HTTPS requests to named hosts, so the
// machine never holds the secret. A create names them with EgressSecrets in
// [MachineCreate]. Meadow never returns a value. The methods need the admin
// scope. Get it from [Client].
type EgressSecretsService struct{ c *Client }

// List returns the project's egress secrets, sorted by name, without their
// values (listEgressSecrets).
func (s *EgressSecretsService) List(ctx context.Context, opts ...RequestOption) ([]EgressSecret, error) {
	return callList[EgressSecret](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewListEgressSecretsRequest})
}

// Put stores the secret under name, in place of any earlier one
// (putEgressSecret). body.Value is the whole header value, such as
// "Bearer <token>". Machines that already started keep the copy they have.
func (s *EgressSecretsService) Put(ctx context.Context, name string, body EgressSecretPut, opts ...RequestOption) (*EgressSecret, error) {
	if err := pathIDs("name", name); err != nil {
		return nil, err
	}
	return callJSON[EgressSecret](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewPutEgressSecretRequest(server, name, body)
	}})
}

// Delete deletes the secret (deleteEgressSecret). A machine that already
// started keeps its copy until it ends.
func (s *EgressSecretsService) Delete(ctx context.Context, name string, opts ...RequestOption) error {
	if err := pathIDs("name", name); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteEgressSecretRequest(server, name)
	}}, nil)
}
