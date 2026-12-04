package meadow

import (
	"context"
	"fmt"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// PublishPort makes a port of the sandbox reachable from the internet
// (publishPort) and returns how to reach it. With body.Public true anyone
// with the URL can reach it; otherwise a request needs the returned
// headers. The URL and headers grant access: fmt prints them hidden. It is
// safe to send again. It is behind the sandbox-public-ports feature flag,
// which may be off for the account: then it returns a
// [*FeatureDisabledError].
func (s *SandboxesService) PublishPort(ctx context.Context, sandboxID string, port int, body PortPublishRequest, opts ...RequestOption) (*PortAccess, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	if err := pathPort(port); err != nil {
		return nil, err
	}
	return callJSON[PortAccess](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewPublishPortRequest(server, sandboxID, port, body)
	}})
}

// UnpublishPort makes a published port private again (unpublishPort). No
// feature flag turns it off, so a port published while the flag was on
// can always be closed.
func (s *SandboxesService) UnpublishPort(ctx context.Context, sandboxID string, port int, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return err
	}
	if err := pathPort(port); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewUnpublishPortRequest(server, sandboxID, port)
	}}, nil)
}

// ListExecPorts lists the ports a background command listens on
// (listExecPorts). Only some providers can tell, and only for a command
// started with process options; others return 400 unsupported. It is
// behind the blaxel-process-options feature flag, which may be off for the
// account: then it returns a [*FeatureDisabledError].
func (s *SandboxesService) ListExecPorts(ctx context.Context, sandboxID, execID string, opts ...RequestOption) (*ExecPortList, error) {
	if err := pathIDs("sandboxID", sandboxID, "execID", execID); err != nil {
		return nil, err
	}
	return callJSON[ExecPortList](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewListExecPortsRequest(server, sandboxID, execID)
	}})
}

// SandboxPorts is the port operations of one sandbox. Read it from
// [Sandbox.Ports].
type SandboxPorts struct {
	service   *SandboxesService
	sandboxID string
}

// Format prints the sandbox id, never the client.
func (p SandboxPorts) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprintf(f, "meadow.SandboxPorts{SandboxID: %q}", p.sandboxID)
}

// Get returns the address and headers that reach port. See
// [SandboxesService.GetPortAccess].
func (p *SandboxPorts) Get(ctx context.Context, port int, opts ...RequestOption) (*PortAccess, error) {
	return p.service.GetPortAccess(ctx, p.sandboxID, port, opts...)
}

// Publish makes port reachable from the internet. See
// [SandboxesService.PublishPort].
func (p *SandboxPorts) Publish(ctx context.Context, port int, body PortPublishRequest, opts ...RequestOption) (*PortAccess, error) {
	return p.service.PublishPort(ctx, p.sandboxID, port, body, opts...)
}

// Unpublish makes a published port private again. See
// [SandboxesService.UnpublishPort].
func (p *SandboxPorts) Unpublish(ctx context.Context, port int, opts ...RequestOption) error {
	return p.service.UnpublishPort(ctx, p.sandboxID, port, opts...)
}

// ListForExec lists the ports a background command listens on. See
// [SandboxesService.ListExecPorts].
func (p *SandboxPorts) ListForExec(ctx context.Context, execID string, opts ...RequestOption) (*ExecPortList, error) {
	return p.service.ListExecPorts(ctx, p.sandboxID, execID, opts...)
}
