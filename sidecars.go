package meadow

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// defaultSidecarExecTimeout is the timeout_seconds the API applies to a
// sidecar command that sets none.
const defaultSidecarExecTimeout = 60

// SidecarsService holds the operations on the sidecars of a sandbox: the
// extra containers a Modal sandbox declared in Sidecars at create. Get it
// from [Client], or use [Sandbox.Sidecars], which takes no sandbox id. A
// sidecar is named by the name it was declared with.
//
// Every method is behind the modal-sidecars feature flag, which is off by
// default, so it may be off for the account: then the call returns a
// [*FeatureDisabledError].
type SidecarsService struct{ c *Client }

// List returns the sidecars the sandbox declared, in order, with the state
// Modal reports for each, and the relay of outbound traffic when there is
// one (listSandboxSidecars). A sandbox with no sidecars returns 404.
func (s *SidecarsService) List(ctx context.Context, sandboxID string, opts ...RequestOption) (*SandboxSidecarList, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	return callJSON[SandboxSidecarList](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewListSandboxSidecarsRequest(server, sandboxID)
	}})
}

// Start starts a declared sidecar again after it ended or was terminated
// (startSandboxSidecar). body may ask for no more than the declaration. A
// sidecar of that name that is running returns 409. It is sent once.
func (s *SidecarsService) Start(ctx context.Context, sandboxID string, body SandboxSidecarCreate, opts ...RequestOption) (*SandboxSidecar, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	return callJSON[SandboxSidecar](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewStartSandboxSidecarRequest(server, sandboxID, body)
	}})
}

// Get reads one declared sidecar and its state (getSandboxSidecar).
func (s *SidecarsService) Get(ctx context.Context, sandboxID, name string, opts ...RequestOption) (*SandboxSidecar, error) {
	if err := pathIDs("sandboxID", sandboxID, "name", name); err != nil {
		return nil, err
	}
	return callJSON[SandboxSidecar](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetSandboxSidecarRequest(server, sandboxID, name)
	}})
}

// Terminate stops one declared sidecar (terminateSandboxSidecar). Start
// starts it again. A sidecar that is not running returns 409. It is safe
// to send again.
func (s *SidecarsService) Terminate(ctx context.Context, sandboxID, name string, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID, "name", name); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewTerminateSandboxSidecarRequest(server, sandboxID, name)
	}}, nil)
}

// Exec runs a command in one declared sidecar and waits for it to end
// (execInSandboxSidecar). It returns the exit code and at most 1 MiB of
// each output, which fmt prints as its length; a command stopped at its
// timeout exits 124. The call waits the command's TimeoutSeconds (60 by
// default) plus 30 seconds. It is sent once, so a retry never runs the
// command twice.
func (s *SidecarsService) Exec(ctx context.Context, sandboxID, name string, body SandboxSidecarExec, opts ...RequestOption) (*SandboxSidecarExecResult, error) {
	if err := pathIDs("sandboxID", sandboxID, "name", name); err != nil {
		return nil, err
	}
	secs := defaultSidecarExecTimeout
	if body.TimeoutSeconds != nil {
		secs = *body.TimeoutSeconds
	}
	timeout := time.Duration(secs)*time.Second + waitMargin
	return callJSON[SandboxSidecarExecResult](ctx, s.c, call{opts: opts, timeout: timeout, build: func(server string) (*http.Request, error) {
		return apigen.NewExecInSandboxSidecarRequest(server, sandboxID, name, body)
	}})
}

// ReadFile returns the bytes of the file at path in one declared sidecar
// (downloadSandboxSidecarFile). A file over 16 MiB returns 400.
func (s *SidecarsService) ReadFile(ctx context.Context, sandboxID, name, path string, opts ...RequestOption) ([]byte, error) {
	if err := pathIDs("sandboxID", sandboxID, "name", name); err != nil {
		return nil, err
	}
	params := &apigen.DownloadSandboxSidecarFileParams{Path: path}
	return callBytes(ctx, s.c, call{opts: opts, safe: true, accept: "application/octet-stream", build: func(server string) (*http.Request, error) {
		return apigen.NewDownloadSandboxSidecarFileRequest(server, sandboxID, name, params)
	}})
}

// WriteFile writes content to the file at path in one declared sidecar,
// replacing what is there (uploadSandboxSidecarFile). content is at most
// 16 MiB; a larger one returns 413. It is safe to send again.
func (s *SidecarsService) WriteFile(ctx context.Context, sandboxID, name, path string, content []byte, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID, "name", name); err != nil {
		return err
	}
	params := &apigen.UploadSandboxSidecarFileParams{Path: path}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewUploadSandboxSidecarFileRequestWithBody(server, sandboxID, name, params, "application/octet-stream", bytes.NewReader(content))
	}}, nil)
}

// SandboxSidecarOps is the sidecar operations of one sandbox. Read it from
// [Sandbox.Sidecars].
type SandboxSidecarOps struct {
	service   *SidecarsService
	sandboxID string
}

// Format prints the sandbox id, never the client.
func (sc SandboxSidecarOps) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprintf(f, "meadow.SandboxSidecarOps{SandboxID: %q}", sc.sandboxID)
}

// List returns the sidecars and their states. See [SidecarsService.List].
func (sc *SandboxSidecarOps) List(ctx context.Context, opts ...RequestOption) (*SandboxSidecarList, error) {
	return sc.service.List(ctx, sc.sandboxID, opts...)
}

// Start starts a declared sidecar again. See [SidecarsService.Start].
func (sc *SandboxSidecarOps) Start(ctx context.Context, body SandboxSidecarCreate, opts ...RequestOption) (*SandboxSidecar, error) {
	return sc.service.Start(ctx, sc.sandboxID, body, opts...)
}

// Get reads one sidecar. See [SidecarsService.Get].
func (sc *SandboxSidecarOps) Get(ctx context.Context, name string, opts ...RequestOption) (*SandboxSidecar, error) {
	return sc.service.Get(ctx, sc.sandboxID, name, opts...)
}

// Terminate stops one sidecar. See [SidecarsService.Terminate].
func (sc *SandboxSidecarOps) Terminate(ctx context.Context, name string, opts ...RequestOption) error {
	return sc.service.Terminate(ctx, sc.sandboxID, name, opts...)
}

// Exec runs a command in one sidecar. See [SidecarsService.Exec].
func (sc *SandboxSidecarOps) Exec(ctx context.Context, name string, body SandboxSidecarExec, opts ...RequestOption) (*SandboxSidecarExecResult, error) {
	return sc.service.Exec(ctx, sc.sandboxID, name, body, opts...)
}

// ReadFile returns a file of one sidecar. See [SidecarsService.ReadFile].
func (sc *SandboxSidecarOps) ReadFile(ctx context.Context, name, path string, opts ...RequestOption) ([]byte, error) {
	return sc.service.ReadFile(ctx, sc.sandboxID, name, path, opts...)
}

// WriteFile writes a file of one sidecar. See [SidecarsService.WriteFile].
func (sc *SandboxSidecarOps) WriteFile(ctx context.Context, name, path string, content []byte, opts ...RequestOption) error {
	return sc.service.WriteFile(ctx, sc.sandboxID, name, path, content, opts...)
}
