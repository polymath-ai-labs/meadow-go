package meadow

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// reloadTimeout is the default deadline of ReloadVolumes: the provider's
// 55 second reload plus waitMargin.
const reloadTimeout = 55*time.Second + waitMargin

// Fork copies a running sandbox into new sandboxes, from 1 to 20 set by
// body.Count, and returns a handle for each, in order (forkSandbox). The
// source keeps running. Only providers that list the fork capability fork;
// others return 400 unsupported. Pass params with Wait set to hold the call
// until every fork is running or failed. The call carries one
// Idempotency-Key across its retries, as [SandboxesService.Create] does.
//
// Each fork is its own sandbox, so some can fail while others start. Then
// Fork returns a [*SandboxFailedError] for the first one, as
// [SandboxesService.CreateBatch] does, with StartedIDs listing the forks that
// started and keep running. It is behind the sandbox-fork feature flag,
// which may be off for the account: then it returns a
// [*FeatureDisabledError].
func (s *SandboxesService) Fork(ctx context.Context, sandboxID string, body SandboxForkCreate, params *ForkSandboxParams, opts ...RequestOption) ([]*Sandbox, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	var p ForkSandboxParams
	if params != nil {
		p = *params
	}
	p.IdempotencyKey = s.c.idempotencyKey(p.IdempotencyKey, opts)
	timeout := waitTimeout(p.Wait, p.WaitTimeoutSeconds, defaultWaitTimeout)
	fork, header, err := callJSONHeader[SandboxFork](ctx, s.c, call{opts: opts, safe: p.IdempotencyKey != nil, timeout: timeout, build: func(server string) (*http.Request, error) {
		return apigen.NewForkSandboxRequest(server, sandboxID, &p, body)
	}})
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(body)
	return s.batchHandles(fork.Data, header.Get("X-Request-Id"), s.c.jsonValues(raw))
}

// Recover asks the provider to recover a running sandbox from an error state
// it can recover from, and returns the sandbox (recoverSandbox). A healthy
// sandbox comes back unchanged. A provider that cannot recover, or a
// sandbox it cannot recover, returns 400 unsupported. It is safe to send
// again. It is behind the sandbox-recover feature flag, which may be off
// for the account: then it returns a [*FeatureDisabledError].
func (s *SandboxesService) Recover(ctx context.Context, sandboxID string, opts ...RequestOption) (*Sandbox, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	obj, err := callJSON[SandboxObject](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewRecoverSandboxRequest(server, sandboxID)
	}})
	if err != nil {
		return nil, err
	}
	return s.handle(*obj), nil
}

// ListLogs returns the first page of the provider's log of the sandbox,
// oldest first (getSandboxLogs). Range over [Page.All] to read on. Meadow
// stores none of it. A line can hold anything the sandbox printed, secrets
// included, so fmt prints each message as its length. It is behind the
// sandbox-logs feature flag, which may be off for the account: then it
// returns a [*FeatureDisabledError].
func (s *SandboxesService) ListLogs(ctx context.Context, sandboxID string, params *GetSandboxLogsParams, opts ...RequestOption) (*Page[SandboxLogEntry], error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	return getPage[SandboxLogEntry](ctx, s.c, params, opts,
		func(server string, p *GetSandboxLogsParams) (*http.Request, error) {
			return apigen.NewGetSandboxLogsRequest(server, sandboxID, p)
		},
		func(p *GetSandboxLogsParams, cursor *string) { p.Cursor = cursor })
}

// GetMetrics returns one sample of the sandbox's CPU, memory and disk use
// (getSandboxMetrics). Source says whether the provider or the sandbox
// itself reported it; a figure Meadow cannot work out is nil. nil params
// read the current sample. params.Start and End ask for samples over a
// window. The route is behind the sandbox-metrics feature flag, which may
// be off for the account: then it returns a [*FeatureDisabledError].
func (s *SandboxesService) GetMetrics(ctx context.Context, sandboxID string, params *GetSandboxMetricsParams, opts ...RequestOption) (*SandboxMetrics, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	var p GetSandboxMetricsParams
	if params != nil {
		p = *params
	}
	return callJSON[SandboxMetrics](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetSandboxMetricsRequest(server, sandboxID, &p)
	}})
}

// ReloadVolumes reloads every volume mounted in a running sandbox, so
// writes other sandboxes committed show up (reloadSandboxVolumes). It
// waits for the reload, up to 55 seconds on Modal, so its default deadline
// is 85 seconds. Only Modal reloads; others return 400 unsupported. It is
// safe to send again. It is behind the volume-reload feature flag, which
// may be off for the account: then it returns a [*FeatureDisabledError].
func (s *SandboxesService) ReloadVolumes(ctx context.Context, sandboxID string, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, ownDefault: reloadTimeout, build: func(server string) (*http.Request, error) {
		return apigen.NewReloadSandboxVolumesRequest(server, sandboxID)
	}}, nil)
}

// Mount mounts a directory snapshot at body.Path in a running sandbox, or
// an empty folder when body.SnapshotID is nil (mountSandboxSnapshot).
// Writes under it stay in this sandbox. Only Modal mounts into a running
// sandbox. It is sent once. It is behind the modal-runtime-mount feature
// flag, which may be off for the account: then it returns a
// [*FeatureDisabledError].
func (s *SandboxesService) Mount(ctx context.Context, sandboxID string, body SandboxMountCreate, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewMountSandboxSnapshotRequest(server, sandboxID, body)
	}}, nil)
}

// Unmount removes the mount at path in a running sandbox, and what was
// written under it (unmountSandboxSnapshot). It is safe to send again. It
// is behind the modal-runtime-mount feature flag, which may be off for the
// account: then it returns a [*FeatureDisabledError].
func (s *SandboxesService) Unmount(ctx context.Context, sandboxID, path string, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return err
	}
	params := &apigen.UnmountSandboxSnapshotParams{Path: path}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewUnmountSandboxSnapshotRequest(server, sandboxID, params)
	}}, nil)
}

// AttachExec returns a single-use ticket and the WebSocket address that
// attach to the terminal of a command started with Tty set (attachExec).
// Open WebsocketURL and send Ticket as the first message within 5 seconds.
// params.Mode "read" only receives output. The ticket is a credential:
// fmt prints it and the address hidden. It is behind the sandbox-pty
// feature flag, which may be off for the account: then it returns a
// [*FeatureDisabledError].
func (s *SandboxesService) AttachExec(ctx context.Context, sandboxID, execID string, params *AttachExecParams, opts ...RequestOption) (*ExecAttach, error) {
	if err := pathIDs("sandboxID", sandboxID, "execID", execID); err != nil {
		return nil, err
	}
	var p AttachExecParams
	if params != nil {
		p = *params
	}
	return callJSON[ExecAttach](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewAttachExecRequest(server, sandboxID, execID, &p)
	}})
}

// CreateMCPToken returns the URL of the sandbox's MCP gateway and the
// bearer token it checks (createMCPToken), for a sandbox created with the
// E2B MCP option. Anyone with both can call the sandbox's MCP servers
// until it ends: fmt prints them hidden. It is safe to send again. It is
// behind the e2b-mcp-gateway feature flag, which may be off for the
// account: then it returns a [*FeatureDisabledError].
func (s *SandboxesService) CreateMCPToken(ctx context.Context, sandboxID string, opts ...RequestOption) (*MCPGatewayToken, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	return callJSON[MCPGatewayToken](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateMCPTokenRequest(server, sandboxID)
	}})
}

// GetDesktopInfo returns the displays of the sandbox's desktop and where
// the cursor is (getDesktopInfo). It is behind the desktop-extras feature
// flag, which may be off for the account: then it returns a
// [*FeatureDisabledError].
func (s *SandboxesService) GetDesktopInfo(ctx context.Context, sandboxID string, opts ...RequestOption) (*DesktopInfo, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	return callJSON[DesktopInfo](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetDesktopInfoRequest(server, sandboxID)
	}})
}

// ListDesktopWindows lists the open windows of the sandbox's desktop
// (listDesktopWindows). params.Application filters them by application
// class on E2B, or by a part of the title on Daytona. It is behind the
// desktop-extras feature flag, which may be off for the account: then it
// returns a [*FeatureDisabledError].
func (s *SandboxesService) ListDesktopWindows(ctx context.Context, sandboxID string, params *ListDesktopWindowsParams, opts ...RequestOption) (*DesktopWindowList, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	var p ListDesktopWindowsParams
	if params != nil {
		p = *params
	}
	return callJSON[DesktopWindowList](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewListDesktopWindowsRequest(server, sandboxID, &p)
	}})
}

// SandboxMounts is the snapshot mounts of one running sandbox. Read it
// from [Sandbox.Mounts].
type SandboxMounts struct {
	service   *SandboxesService
	sandboxID string
}

// Format prints the sandbox id, never the client.
func (m SandboxMounts) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprintf(f, "meadow.SandboxMounts{SandboxID: %q}", m.sandboxID)
}

// Add mounts a directory snapshot, or an empty folder, at body.Path. See
// [SandboxesService.Mount].
func (m *SandboxMounts) Add(ctx context.Context, body SandboxMountCreate, opts ...RequestOption) error {
	return m.service.Mount(ctx, m.sandboxID, body, opts...)
}

// Remove removes the mount at path. See [SandboxesService.Unmount].
func (m *SandboxMounts) Remove(ctx context.Context, path string, opts ...RequestOption) error {
	return m.service.Unmount(ctx, m.sandboxID, path, opts...)
}

// SandboxSSH is the SSH access of one sandbox. Read it from [Sandbox.SSH].
type SandboxSSH struct {
	service   *SandboxesService
	sandboxID string
}

// Format prints the sandbox id, never the client.
func (a SandboxSSH) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprintf(f, "meadow.SandboxSSH{SandboxID: %q}", a.sandboxID)
}

// Create returns a new SSH credential. nil req asks for the provider's
// default lifetime. See [SandboxesService.CreateSSHAccess].
func (a *SandboxSSH) Create(ctx context.Context, req *SSHAccessRequest, opts ...RequestOption) (*SSHAccess, error) {
	return a.service.CreateSSHAccess(ctx, a.sandboxID, req, opts...)
}

// Revoke revokes every SSH credential of the sandbox. See
// [SandboxesService.RevokeSSHAccess].
func (a *SandboxSSH) Revoke(ctx context.Context, opts ...RequestOption) error {
	return a.service.RevokeSSHAccess(ctx, a.sandboxID, opts...)
}
