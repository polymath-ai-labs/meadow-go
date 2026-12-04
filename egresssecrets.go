package meadow

import (
	"context"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// EgressSecretsService stores egress secrets: a header value the provider
// adds to a sandbox's outbound HTTPS requests to the secret's hosts,
// outside the sandbox, so the value never enters it. A sandbox create
// names them in EgressSecrets of [SandboxCreate]. Meadow keeps each value
// encrypted and never returns it. Get it from [Client]. The methods need
// the admin scope.
type EgressSecretsService struct{ c *Client }

// List returns the project's egress secrets, sorted by name, without their
// values (listEgressSecrets).
func (s *EgressSecretsService) List(ctx context.Context, opts ...RequestOption) ([]EgressSecret, error) {
	return callList[EgressSecret](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewListEgressSecretsRequest})
}

// Put stores the secret called name, in place of any earlier one
// (putEgressSecret). body.Value is the whole header value, such as
// "Bearer <token>", and body.Hosts the exact host names it may go to. fmt
// prints body with Value hidden, and an error never repeats it. A sandbox
// that already started keeps its copy. It is safe to send again.
// body.JSONField is behind the blaxel-egress-json feature flag, which may
// be off for the account: then the call returns a [*FeatureDisabledError].
func (s *EgressSecretsService) Put(ctx context.Context, name string, body EgressSecretPut, opts ...RequestOption) (*EgressSecret, error) {
	if err := pathIDs("name", name); err != nil {
		return nil, err
	}
	return callJSON[EgressSecret](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewPutEgressSecretRequest(server, name, body)
	}})
}

// Delete deletes the secret called name (deleteEgressSecret). A sandbox
// that already started keeps its copy until it ends: revoke the value at
// the service that issued it to stop it working everywhere. It is safe to
// send again.
func (s *EgressSecretsService) Delete(ctx context.Context, name string, opts ...RequestOption) error {
	if err := pathIDs("name", name); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteEgressSecretRequest(server, name)
	}}, nil)
}

// MCPSecretsService stores the keys of third-party MCP servers that an E2B
// sandbox's MCP gateway calls. Each is bound to one E2B provider key, one
// MCP server and one configuration field. Meadow keeps each value
// encrypted and never returns it. Get it from [Client]. The methods need
// the admin scope.
//
// Put and Delete are behind the e2b-mcp-gateway feature flag, which is off
// by default, so it may be off for the account: then they return a
// [*FeatureDisabledError].
type MCPSecretsService struct{ c *Client }

// List returns the project's MCP secrets, sorted by name, without their
// values (listMCPSecrets).
func (s *MCPSecretsService) List(ctx context.Context, opts ...RequestOption) ([]MCPSecret, error) {
	return callList[MCPSecret](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewListMCPSecretsRequest})
}

// Put stores the secret called name, in place of any earlier one
// (putMCPSecret). fmt prints body with Value hidden, and an error never
// repeats it. It is safe to send again. It is behind the e2b-mcp-gateway
// feature flag, which may be off for the account.
func (s *MCPSecretsService) Put(ctx context.Context, name string, body MCPSecretPut, opts ...RequestOption) (*MCPSecret, error) {
	if err := pathIDs("name", name); err != nil {
		return nil, err
	}
	return callJSON[MCPSecret](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewPutMCPSecretRequest(server, name, body)
	}})
}

// Delete deletes the secret called name (deleteMCPSecret). A sandbox that
// already started keeps its gateway's copy until it ends. It is safe to
// send again. It is behind the e2b-mcp-gateway feature flag, which may be
// off for the account.
func (s *MCPSecretsService) Delete(ctx context.Context, name string, opts ...RequestOption) error {
	if err := pathIDs("name", name); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteMCPSecretRequest(server, name)
	}}, nil)
}
