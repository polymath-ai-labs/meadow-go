package meadow

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"time"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

const (
	defaultExecTimeout = 60
	defaultWaitTimeout = 300
	waitMargin         = 30 * time.Second
	pollInterval       = time.Second
)

// SandboxesService holds the sandbox operations. Get it from [Client].
type SandboxesService struct{ c *Client }

// Create creates a sandbox (createSandbox). Pass params with Wait set to hold
// the call until the sandbox is running or failed. The call carries one
// Idempotency-Key across its retries, so a retry cannot start a second
// sandbox. Read Status: a sandbox that failed to start is returned, not an
// error.
func (s *SandboxesService) Create(ctx context.Context, body SandboxCreate, params *CreateSandboxParams, opts ...RequestOption) (*Sandbox, error) {
	p := CreateSandboxParams{}
	if params != nil {
		p = *params
	}
	p.IdempotencyKey = idempotencyKey(p.IdempotencyKey, opts)
	timeout := time.Duration(0)
	if p.Wait != nil && *p.Wait {
		wait := defaultWaitTimeout
		if p.WaitTimeoutSeconds != nil {
			wait = *p.WaitTimeoutSeconds
		}
		timeout = time.Duration(wait)*time.Second + waitMargin
	}
	var out SandboxObject
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, timeout: timeout, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateSandboxRequest(server, &p, body)
	}}, &out)
	if err != nil {
		return nil, err
	}
	return s.handle(out), nil
}

// Get reads a sandbox (getSandbox).
func (s *SandboxesService) Get(ctx context.Context, sandboxID string, opts ...RequestOption) (*Sandbox, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	var out SandboxObject
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetSandboxRequest(server, sandboxID)
	}}, &out)
	if err != nil {
		return nil, err
	}
	return s.handle(out), nil
}

// List returns the first page of sandboxes, newest first (listSandboxes).
// Range over [Page.All] to read every sandbox.
func (s *SandboxesService) List(ctx context.Context, params *ListSandboxesParams, opts ...RequestOption) (*Page[SandboxObject], error) {
	p := ListSandboxesParams{}
	if params != nil {
		p = *params
	}
	page := &Page[SandboxObject]{}
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewListSandboxesRequest(server, &p)
	}}, page)
	if err != nil {
		return nil, err
	}
	page.fetch = func(ctx context.Context, cursor string) (*Page[SandboxObject], error) {
		next := p
		next.Cursor = &cursor
		return s.List(ctx, &next, opts...)
	}
	return page, nil
}

// Update replaces the network rules of a running sandbox (updateSandbox).
// body.Network is required: an empty [NetworkRules] opens outbound traffic.
func (s *SandboxesService) Update(ctx context.Context, sandboxID string, body SandboxUpdate, opts ...RequestOption) (*Sandbox, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	var out SandboxObject
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewUpdateSandboxRequest(server, sandboxID, body)
	}}, &out)
	if err != nil {
		return nil, err
	}
	return s.handle(out), nil
}

// Delete deletes a sandbox (deleteSandbox). It returns nil when the sandbox
// is gone, and the sandbox in "terminating" when the vendor is slow: Meadow
// then finishes the teardown in the background.
func (s *SandboxesService) Delete(ctx context.Context, sandboxID string, opts ...RequestOption) (*Sandbox, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	resp, err := s.c.send(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) { //nolint:bodyclose // readJSON closes the body
		return apigen.NewDeleteSandboxRequest(server, sandboxID)
	}})
	if err != nil {
		return nil, err
	}
	var out SandboxObject
	decoded, err := s.c.readJSON(resp, &out)
	if err != nil || !decoded {
		return nil, err
	}
	return s.handle(out), nil
}

// Exec runs a command and waits for it to end (execInSandbox, foreground).
// The call waits the command's TimeoutSeconds (60 by default) plus 30
// seconds. It is sent once: a command is never run twice by a retry.
func (s *SandboxesService) Exec(ctx context.Context, sandboxID string, req ExecRequest, opts ...RequestOption) (*ExecResult, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	req.Stream, req.Background = nil, nil
	var out ExecResult
	err := s.c.doJSON(ctx, call{opts: opts, timeout: execTimeout(req), build: func(server string) (*http.Request, error) {
		return apigen.NewExecInSandboxRequest(server, sandboxID, &ExecInSandboxParams{}, req)
	}}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// ExecBackground starts a command and returns at once (execInSandbox with
// background). Read its output with [SandboxesService.GetExec]. The call
// carries an Idempotency-Key, so the server can tell a repeat apart.
func (s *SandboxesService) ExecBackground(ctx context.Context, sandboxID string, req ExecRequest, opts ...RequestOption) (*Exec, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	req.Stream, req.Background = nil, Ptr(true)
	params := &ExecInSandboxParams{IdempotencyKey: idempotencyKey(nil, opts)}
	var out Exec
	err := s.c.doJSON(ctx, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewExecInSandboxRequest(server, sandboxID, params, req)
	}}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// GetExec reads a background command and its output from the given offsets
// (getExec). Set WaitSeconds to hold the call until there is new output.
func (s *SandboxesService) GetExec(ctx context.Context, sandboxID, execID string, params *GetExecParams, opts ...RequestOption) (*Exec, error) {
	if err := pathIDs("sandboxID", sandboxID, "execID", execID); err != nil {
		return nil, err
	}
	p := GetExecParams{}
	if params != nil {
		p = *params
	}
	timeout := time.Duration(0)
	if p.WaitSeconds != nil {
		timeout = time.Duration(*p.WaitSeconds)*time.Second + waitMargin
	}
	var out Exec
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, timeout: timeout, build: func(server string) (*http.Request, error) {
		return apigen.NewGetExecRequest(server, sandboxID, execID, &p)
	}}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// KillExec kills a background command (killExec).
func (s *SandboxesService) KillExec(ctx context.Context, sandboxID, execID string, opts ...RequestOption) (*Exec, error) {
	if err := pathIDs("sandboxID", sandboxID, "execID", execID); err != nil {
		return nil, err
	}
	var out Exec
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewKillExecRequest(server, sandboxID, execID)
	}}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// WriteStdin sends data to the stdin of a background command started with
// Stdin set, and closes it when close is true (writeExecStdin). It is sent
// once.
func (s *SandboxesService) WriteStdin(ctx context.Context, sandboxID, execID, data string, closeStdin bool, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID, "execID", execID); err != nil {
		return err
	}
	body := apigen.WriteExecStdinJSONRequestBody{Data: &data}
	if closeStdin {
		body.Close = Ptr(true)
	}
	return s.c.doJSON(ctx, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewWriteExecStdinRequest(server, sandboxID, execID, body)
	}}, nil)
}

// GetPort returns the address and headers that reach a port the sandbox
// exposes (getPort).
func (s *SandboxesService) GetPort(ctx context.Context, sandboxID string, port int, opts ...RequestOption) (*PortAccess, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	if err := pathPort(port); err != nil {
		return nil, err
	}
	var out PortAccess
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetPortRequest(server, sandboxID, port)
	}}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateSSHAccess returns SSH access to a sandbox created with SSH set
// (createSshAccess).
func (s *SandboxesService) CreateSSHAccess(ctx context.Context, sandboxID string, opts ...RequestOption) (*SSHAccess, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	var out SSHAccess
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateSSHAccessRequest(server, sandboxID)
	}}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// UploadFile writes content to path in the sandbox, replacing any file there
// (uploadFile).
func (s *SandboxesService) UploadFile(ctx context.Context, sandboxID, path string, content []byte, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewUploadFileRequestWithBody(server, sandboxID, &UploadFileParams{Path: path}, "application/octet-stream", bytes.NewReader(content))
	}}, nil)
}

// DownloadFile reads the file at path in the sandbox (downloadFile). It
// streams: nothing is held in memory. The caller closes the reader. Reading
// past the client's download limit (2 GiB by default, [WithMaxDownloadBytes])
// returns an error and closes the connection. The client's timeout bounds
// the wait for the answer and then each wait inside a Read, so a large file
// takes as long as it keeps arriving and time between reads does not count;
// a stall longer than the timeout returns a [*TimeoutError] from Read. Bound the whole download
// with ctx.
func (s *SandboxesService) DownloadFile(ctx context.Context, sandboxID, path string, opts ...RequestOption) (io.ReadCloser, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	resp, err := s.c.send(ctx, call{opts: opts, safe: true, idle: true, accept: "application/octet-stream", build: func(server string) (*http.Request, error) { //nolint:bodyclose // the caller closes the returned reader
		return apigen.NewDownloadFileRequest(server, sandboxID, &DownloadFileParams{Path: path})
	}})
	if err != nil {
		return nil, err
	}
	return newLimitedBody(resp.Body, s.c.maxDownloadBytes, "download"), nil
}

// WaitRunning polls the sandbox until it leaves "creating". It returns the
// sandbox when it runs, and an error when it ends as failed, terminating or
// terminated.
func (s *SandboxesService) WaitRunning(ctx context.Context, sandboxID string, opts ...RequestOption) (*Sandbox, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	for {
		sb, err := s.Get(ctx, sandboxID, opts...)
		if err != nil {
			return nil, err
		}
		switch sb.Status {
		case SandboxStatusRunning:
			return sb, nil
		case SandboxStatusCreating:
		default:
			return sb, sandboxEnded(sb.Status, sb.FailureReason, s.c.secrets(nil))
		}
		if err := sleep(ctx, pollInterval); err != nil {
			return nil, err
		}
	}
}

func (s *SandboxesService) handle(obj SandboxObject) *Sandbox {
	return &Sandbox{SandboxObject: obj, service: s}
}

func execTimeout(req ExecRequest) time.Duration {
	secs := defaultExecTimeout
	if req.TimeoutSeconds != nil {
		secs = *req.TimeoutSeconds
	}
	return time.Duration(secs)*time.Second + waitMargin
}

// Shell returns a command that runs through sh -c.
func Shell(script string) Command {
	var c Command
	_ = c.FromExecRequestCommand0(script)
	return c
}

// Argv returns a command that runs as given, with no shell. The first entry
// must not be empty.
func Argv(args ...string) Command {
	var c Command
	_ = c.FromExecRequestCommand1(args)
	return c
}
