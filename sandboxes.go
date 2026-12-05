package meadow

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

const (
	defaultExecTimeout         = 600
	defaultWaitTimeout         = 300
	defaultSnapshotWaitTimeout = 600
	waitMargin                 = 30 * time.Second
	pollInterval               = time.Second
)

// SandboxesService holds the sandbox operations. Get it from [Client].
type SandboxesService struct{ c *Client }

// Create creates a sandbox (createSandbox). Pass params with Wait set to hold
// the call until the sandbox is running or failed. With no image, image ID
// or snapshot ID, each provider starts its default image. The call carries
// one Idempotency-Key across its retries, so a retry cannot start a second
// sandbox. A client with a session token sends no Idempotency-Key unless you
// set one, and without one its create is sent once on a 5xx or a lost
// connection.
//
// When the answer holds a sandbox that failed, Create returns a
// [*SandboxFailedError] with the sandbox's id, its failure reason, the
// request id and the attempts. Body.Count above 1 returns an error that wraps
// [ErrInvalidParam] before any request: use [SandboxesService.CreateBatch].
func (s *SandboxesService) Create(ctx context.Context, body SandboxCreate, params *CreateSandboxParams, opts ...RequestOption) (*Sandbox, error) {
	if body.Count != nil && *body.Count > 1 {
		return nil, invalidParam("body.Count", "must be 1 or unset; CreateBatch starts several sandboxes")
	}
	raw, header, err := s.create(ctx, body, params, opts)
	if err != nil {
		return nil, err
	}
	var obj SandboxObject
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, errors.New("meadow: the response is not the JSON the API describes")
	}
	sent := s.sentValues(body)
	if obj.Status == SandboxStatusFailed {
		return nil, newSandboxFailedError(obj, header.Get("X-Request-Id"), s.c.secrets(sent))
	}
	h := s.handle(obj)
	h.sent = &sent
	return h, nil
}

// CreateBatch starts count copies of one sandbox from one request
// (createSandbox with count), from 1 to 20, and returns them in order. It
// takes the same body and params as [SandboxesService.Create], and its
// count replaces body.Count. One Idempotency-Key covers the whole batch.
//
// Each copy is its own sandbox, so some can fail while others start. When any
// copy failed, or could not be created, CreateBatch returns a
// [*SandboxFailedError] for the first one, with Failed set to how many
// failed, and with StartedIDs listing the copies that were created and did
// not fail. Those copies keep running and cost money: delete each with
// [SandboxesService.Delete] when you do not want them.
func (s *SandboxesService) CreateBatch(ctx context.Context, count int, body SandboxCreate, params *CreateSandboxParams, opts ...RequestOption) ([]*Sandbox, error) {
	body.Count = &count
	raw, header, err := s.create(ctx, body, params, opts)
	if err != nil {
		return nil, err
	}
	var shape struct {
		Object string `json:"object"`
	}
	if err := json.Unmarshal(raw, &shape); err != nil {
		return nil, errors.New("meadow: the response is not the JSON the API describes")
	}
	var batch SandboxBatch
	if shape.Object == string(SandboxBatchObjectList) {
		if err := json.Unmarshal(raw, &batch); err != nil {
			return nil, errors.New("meadow: the response is not the JSON the API describes")
		}
	} else {
		// A count of 1 answers one sandbox, not a batch.
		var obj SandboxObject
		if err := json.Unmarshal(raw, &obj); err != nil {
			return nil, errors.New("meadow: the response is not the JSON the API describes")
		}
		batch.Data = []SandboxBatchItem{{Sandbox: &obj}}
	}
	return s.batchHandles(batch.Data, header.Get("X-Request-Id"), s.sentValues(body))
}

// batchHandles turns the entries of a batch answer, from CreateBatch or
// Fork, into handles. When any entry failed, or has no sandbox, it returns
// a [*SandboxFailedError] for the first one, with Failed and StartedIDs set.
// sent are the values the request sent, hidden in that error.
func (s *SandboxesService) batchHandles(items []SandboxBatchItem, requestID string, sent requestValues) ([]*Sandbox, error) {
	secrets := s.c.secrets(sent)
	var failed *SandboxFailedError
	var started []string
	out := make([]*Sandbox, 0, len(items))
	failures := 0
	for _, item := range items {
		var itemErr *SandboxFailedError
		switch {
		case item.Sandbox != nil && item.Sandbox.Status == SandboxStatusFailed:
			itemErr = newSandboxFailedError(*item.Sandbox, requestID, secrets)
		case item.Sandbox != nil:
			h := s.handle(*item.Sandbox)
			h.sent = &sent
			out = append(out, h)
			started = append(started, sanitize(item.Sandbox.ID, secrets, maxFieldRune))
			continue
		case item.Error != nil:
			itemErr = newBatchItemError(*item.Error, requestID, secrets)
		default:
			itemErr = newBatchItemError(SandboxBatchError{Code: "missing", Message: "the batch entry has no sandbox and no error"}, requestID, secrets)
		}
		failures++
		if failed == nil {
			failed = itemErr
		}
	}
	if failed != nil {
		failed.Failed = failures
		failed.StartedIDs = started
		return nil, failed
	}
	return out, nil
}

// create sends createSandbox and returns the raw answer and its headers.
func (s *SandboxesService) create(ctx context.Context, body SandboxCreate, params *CreateSandboxParams, opts []RequestOption) (json.RawMessage, http.Header, error) {
	var p CreateSandboxParams
	if params != nil {
		p = *params
	}
	p.IdempotencyKey = s.c.idempotencyKey(p.IdempotencyKey, opts)
	timeout := waitTimeout(p.Wait, p.WaitTimeoutSeconds, defaultWaitTimeout)
	// The Idempotency-Key makes a retry safe. On a session token there is
	// none unless the caller set one, and then the create is sent once.
	raw, header, err := callJSONHeader[json.RawMessage](ctx, s.c, call{opts: opts, safe: p.IdempotencyKey != nil, timeout: timeout, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateSandboxRequest(server, &p, body)
	}})
	if err != nil {
		return nil, nil, err
	}
	return *raw, header, nil
}

// sentValues are the strings a create body sends, which sanitize hides in
// an error built from the answer, as it does in an API error: env values,
// the registry password and every other string of the body.
func (s *SandboxesService) sentValues(body SandboxCreate) requestValues {
	raw, _ := json.Marshal(body)
	return s.c.jsonValues(raw)
}

// Get reads a sandbox (getSandbox).
func (s *SandboxesService) Get(ctx context.Context, sandboxID string, opts ...RequestOption) (*Sandbox, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	sb, _, err := s.get(ctx, sandboxID, opts)
	return sb, err
}

// get reads a sandbox and returns the headers of the answer too.
func (s *SandboxesService) get(ctx context.Context, sandboxID string, opts []RequestOption) (*Sandbox, http.Header, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, nil, err
	}
	obj, header, err := callJSONHeader[SandboxObject](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetSandboxRequest(server, sandboxID)
	}})
	if err != nil {
		return nil, nil, err
	}
	return s.handle(*obj), header, nil
}

// List returns the first page of sandboxes, newest first (listSandboxes).
// Each item is a [Sandbox] handle, as [SandboxesService.Get] returns, and so
// is each item of [Page.NextPage] and [Page.All]. Range over [Page.All] to
// read every sandbox.
func (s *SandboxesService) List(ctx context.Context, params *ListSandboxesParams, opts ...RequestOption) (*Page[*Sandbox], error) {
	raw, err := getPage[SandboxObject](ctx, s.c, params, opts, apigen.NewListSandboxesRequest,
		func(p *ListSandboxesParams, cursor *string) { p.Cursor = cursor })
	if err != nil {
		return nil, err
	}
	return s.handles(raw), nil
}

// handles turns a page of sandbox objects into a page of [Sandbox] handles,
// whose NextPage returns handles too.
func (s *SandboxesService) handles(raw *Page[SandboxObject]) *Page[*Sandbox] {
	page := &Page[*Sandbox]{Data: make([]*Sandbox, 0, len(raw.Data)), HasMore: raw.HasMore, NextCursor: raw.NextCursor}
	for _, obj := range raw.Data {
		page.Data = append(page.Data, s.handle(obj))
	}
	page.fetch = func(ctx context.Context, cursor string) (*Page[*Sandbox], error) {
		next, err := raw.fetch(ctx, cursor)
		if err != nil {
			return nil, err
		}
		return s.handles(next), nil
	}
	return page
}

// PreviewRoute shows where a create with body would go now (routeSandbox):
// the providers it would try, in order, and the ones it would leave out,
// with the reason. It creates and reserves nothing, and no provider is
// called. A body
// that the create would refuse gets the same error here. It is safe to send
// again, so a 5xx is retried.
func (s *SandboxesService) PreviewRoute(ctx context.Context, body SandboxCreate, opts ...RequestOption) (*SandboxRoute, error) {
	return callJSON[SandboxRoute](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewRouteSandboxRequest(server, body)
	}})
}

// Update changes a running sandbox (updateSandbox). Set exactly one of
// Network, TimeoutSeconds, Labels, Env, Resources or ProviderSecrets. An
// empty [NetworkRules] in Network opens outbound traffic. Resources and
// Labels are behind feature flags, which may be off for the account.
func (s *SandboxesService) Update(ctx context.Context, sandboxID string, body SandboxUpdate, opts ...RequestOption) (*Sandbox, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	obj, err := callJSON[SandboxObject](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewUpdateSandboxRequest(server, sandboxID, body)
	}})
	if err != nil {
		return nil, err
	}
	return s.handle(*obj), nil
}

// Delete deletes a sandbox (deleteSandbox). It returns nil when the sandbox
// is gone, and the sandbox in "terminating" when the provider is slow:
// Meadow then finishes the teardown in the background.
func (s *SandboxesService) Delete(ctx context.Context, sandboxID string, opts ...RequestOption) (*Sandbox, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	obj, err := callMaybeJSON[SandboxObject](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteSandboxRequest(server, sandboxID)
	}})
	if err != nil || obj == nil {
		return nil, err
	}
	return s.handle(*obj), nil
}

// Exec runs a command and waits for it to end (execInSandbox, foreground).
// The call waits the command's TimeoutSeconds (600 by default) plus 30
// seconds. It is sent once: a command is never run twice by a retry. With
// [WithCheck], an exit code other than 0 returns the result and an
// [*ExitError] with the exit code, stdout and stderr.
func (s *SandboxesService) Exec(ctx context.Context, sandboxID string, req ExecRequest, opts ...RequestOption) (*ExecResult, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	req.Stream, req.Background = nil, nil
	res, err := callJSON[ExecResult](ctx, s.c, call{opts: opts, exec: true, timeout: execTimeout(req), build: func(server string) (*http.Request, error) {
		return apigen.NewExecInSandboxRequest(server, sandboxID, &apigen.ExecInSandboxParams{}, req)
	}})
	if err != nil {
		return nil, err
	}
	if resolveOptions(opts).check && res.ExitCode != 0 {
		return res, &ExitError{
			ExitCode: res.ExitCode, Stdout: res.Stdout, Stderr: res.Stderr,
			TimedOut: res.TimedOut != nil && *res.TimedOut,
		}
	}
	return res, nil
}

// ExecStream runs a command and returns its output as it is written
// (execInSandbox with stream). The stream has no deadline of the SDK's own:
// the command's TimeoutSeconds ends it, and ctx or Close ends it sooner. It
// is sent once. [WithStdout] and [WithStderr] call a function with each
// chunk as it is read, and [WithCheck] makes a nonzero exit an
// [*ExitError]. [ExecStream.Wait] reads the stream to its end.
func (s *SandboxesService) ExecStream(ctx context.Context, sandboxID string, req ExecRequest, opts ...RequestOption) (*ExecStream, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	req.Stream, req.Background = Ptr(true), nil
	resp, err := s.c.send(ctx, call{opts: opts, exec: true, stream: true, timeout: noTimeout, accept: "text/event-stream", build: func(server string) (*http.Request, error) { //nolint:bodyclose // the returned ExecStream owns the body and closes it
		return apigen.NewExecInSandboxRequest(server, sandboxID, &apigen.ExecInSandboxParams{}, req)
	}})
	if err != nil {
		return nil, err
	}
	sent, _ := json.Marshal(req)
	cfg := resolveOptions(opts)
	return &ExecStream{
		body: resp.Body, sse: sseReader{reader: bufio.NewReaderSize(resp.Body, 64<<10)}, client: s.c, sent: s.c.jsonValues(sent), header: resp.Header,
		check: cfg.check, onStdout: cfg.onStdout, onStderr: cfg.onStderr,
	}, nil
}

// ExecBackground starts a command and returns at once (execInSandbox with
// background). Read its output with [SandboxesService.GetExec]. The call
// carries an Idempotency-Key, so the server can tell a repeat apart, and it
// is still sent once on a 5xx or a lost connection.
func (s *SandboxesService) ExecBackground(ctx context.Context, sandboxID string, req ExecRequest, opts ...RequestOption) (*Exec, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	req.Stream, req.Background = nil, Ptr(true)
	params := &apigen.ExecInSandboxParams{IdempotencyKey: s.c.idempotencyKey(nil, opts)}
	return callJSON[Exec](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewExecInSandboxRequest(server, sandboxID, params, req)
	}})
}

// GetExec reads a background command and its output from the given offsets
// (getExec). Set WaitSeconds to hold the call until there is new output.
func (s *SandboxesService) GetExec(ctx context.Context, sandboxID, execID string, params *GetExecParams, opts ...RequestOption) (*Exec, error) {
	if err := pathIDs("sandboxID", sandboxID, "execID", execID); err != nil {
		return nil, err
	}
	var p GetExecParams
	if params != nil {
		p = *params
	}
	timeout := time.Duration(0)
	if p.WaitSeconds != nil {
		timeout = time.Duration(*p.WaitSeconds)*time.Second + waitMargin
	}
	return callJSON[Exec](ctx, s.c, call{opts: opts, safe: true, timeout: timeout, build: func(server string) (*http.Request, error) {
		return apigen.NewGetExecRequest(server, sandboxID, execID, &p)
	}})
}

// KillExec kills a background command (killExec).
func (s *SandboxesService) KillExec(ctx context.Context, sandboxID, execID string, opts ...RequestOption) (*Exec, error) {
	if err := pathIDs("sandboxID", sandboxID, "execID", execID); err != nil {
		return nil, err
	}
	return callJSON[Exec](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewKillExecRequest(server, sandboxID, execID)
	}})
}

// WriteStdin sends data to the stdin of a background command started with
// Stdin set, and closes stdin when closeStdin is true (writeExecStdin). It is
// sent once.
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

// GetPortAccess returns the address and headers that reach a port the sandbox
// exposes (getPort).
func (s *SandboxesService) GetPortAccess(ctx context.Context, sandboxID string, port int, opts ...RequestOption) (*PortAccess, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	if err := pathPort(port); err != nil {
		return nil, err
	}
	return callJSON[PortAccess](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetPortRequest(server, sandboxID, port)
	}})
}

// CreateSSHAccess returns SSH access to a sandbox created with SSH set
// (createSshAccess). Each call returns a new credential, which fmt prints
// hidden. nil req asks for the provider's default lifetime. req.TTLSeconds,
// from 60 to 86400, sets how long the credential works: it is behind the
// sandbox-ssh-providers feature flag, which may be off for the account,
// and then the call returns a [*FeatureDisabledError].
func (s *SandboxesService) CreateSSHAccess(ctx context.Context, sandboxID string, req *SSHAccessRequest, opts ...RequestOption) (*SSHAccess, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	var body SSHAccessRequest
	if req != nil {
		body = *req
	}
	return callJSON[SSHAccess](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateSSHAccessRequest(server, sandboxID, body)
	}})
}

// RevokeSSHAccess revokes every SSH credential the provider issued for the
// sandbox (revokeSshAccess). Daytona macOS and Modal cannot revoke, and
// return 400. It is safe to send again. It is behind the
// sandbox-ssh-providers feature flag, which may be off for the account:
// then it returns a [*FeatureDisabledError].
func (s *SandboxesService) RevokeSSHAccess(ctx context.Context, sandboxID string, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewRevokeSSHAccessRequest(server, sandboxID)
	}}, nil)
}

// UploadFile writes content to path in the sandbox, replacing any file there
// (uploadFile). It is the same as [FilesService.Write]. With
// [WithArchive]("tar"), content is an uncompressed tar, and the sandbox
// unpacks it into the directory at path, creating it. A body that is not a
// valid tar returns a 400 and writes nothing.
func (s *SandboxesService) UploadFile(ctx context.Context, sandboxID, path string, content []byte, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return err
	}
	return s.c.Files.Write(ctx, sandboxID, path, content, opts...)
}

// DownloadFile reads the file at path in the sandbox (downloadFile). With
// [WithArchive]("tar"), it reads the directory at path as an uncompressed
// tar; a directory without it returns a 400. It streams: nothing is held in
// memory ([SandboxesService.DownloadFileBytes] reads it all instead). The
// caller closes the reader. Reading past the client's download limit (2 GiB
// by default, [WithMaxDownloadBytes]) returns an error and closes the
// connection. The client's timeout bounds
// the wait for the answer and then each wait inside a Read, so a large file
// takes as long as it keeps arriving and time between reads does not count;
// a stall longer than the timeout returns a [*TimeoutError] from Read. Bound
// the whole download with ctx.
func (s *SandboxesService) DownloadFile(ctx context.Context, sandboxID, path string, opts ...RequestOption) (io.ReadCloser, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	return s.c.Files.Download(ctx, sandboxID, path, opts...)
}

// DownloadFileBytes reads the file at path in the sandbox into memory, as
// the Python and Node SDKs' downloadFile does, and as [FilesService.Read]
// does. It reads at most the client's
// download limit (2 GiB by default, [WithMaxDownloadBytes]): a larger file
// returns an error that wraps [ErrResponseTooLarge]. It takes the same
// options as [SandboxesService.DownloadFile], [WithArchive] included. For a
// large file, use DownloadFile and copy the stream where it goes.
func (s *SandboxesService) DownloadFileBytes(ctx context.Context, sandboxID, path string, opts ...RequestOption) ([]byte, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	return s.c.Files.Read(ctx, sandboxID, path, opts...)
}

// WaitRunningParams sets how long [SandboxesService.WaitRunning] and
// [Sandbox.WaitRunning] wait. The zero value, or nil, waits 5 minutes and
// polls every second, as the Python and Node SDKs do.
type WaitRunningParams struct {
	// Timeout is the most time the whole wait takes, 5 minutes when 0. No
	// poll or pause runs past it. A deadline on ctx ends the wait sooner.
	Timeout time.Duration
	// Interval is the pause between two reads of the sandbox, 1 second when 0.
	Interval time.Duration
}

// WaitRunning polls the sandbox until it runs, and returns it. It returns a
// [*SandboxFailedError] when the sandbox fails, with the request id of the
// read that showed it, and an error when the sandbox ends as paused,
// terminating or terminated, or when params.Timeout passes first. A status
// this SDK does not know counts as not running yet, so the wait goes on. The
// sandbox is returned with the error when the API sent one.
func (s *SandboxesService) WaitRunning(ctx context.Context, sandboxID string, params *WaitRunningParams, opts ...RequestOption) (*Sandbox, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	return s.waitRunning(ctx, sandboxID, params, nil, opts)
}

// waitRunning is WaitRunning. sent are the values the create sent, when the
// caller has them, which the error of a failed sandbox hides with the key.
func (s *SandboxesService) waitRunning(ctx context.Context, sandboxID string, params *WaitRunningParams, sent requestValues, opts []RequestOption) (*Sandbox, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	timeout, interval := defaultWaitTimeout*time.Second, pollInterval
	if params != nil {
		if params.Timeout > 0 {
			timeout = params.Timeout
		}
		if params.Interval > 0 {
			interval = params.Interval
		}
	}
	var last *Sandbox
	var statusErr error
	err := poll(ctx, timeout, interval, sandboxWaitEnded, func(wctx context.Context) (bool, error) {
		sb, header, err := s.get(wctx, sandboxID, opts)
		if err != nil {
			return false, err
		}
		sb.sent = &sent
		last = sb
		switch sb.Status {
		case SandboxStatusRunning:
			return true, nil
		case SandboxStatusFailed:
			statusErr = newSandboxFailedError(sb.SandboxObject, header.Get("X-Request-Id"), s.c.secrets(sent))
			return false, statusErr
		case SandboxStatusPaused, SandboxStatusTerminating, SandboxStatusTerminated:
			statusErr = sandboxEnded(sb.Status, sb.FailureReason, s.c.secrets(sent))
			return false, statusErr
		default:
			// creating, or a status added after this SDK: not running yet.
			return false, nil
		}
	})
	if err != nil {
		if statusErr != nil && errors.Is(err, statusErr) {
			return last, err
		}
		return nil, err
	}
	return last, nil
}

// poll calls check until it reports done or returns an error, pausing
// interval between calls, for at most timeout. When the time runs out it
// returns waitEnded(). A deadline on ctx ends it sooner, with ctx's error.
// Both pauses run under the wait's deadline, so neither outlasts it.
func poll(ctx context.Context, timeout, interval time.Duration, waitEnded func() error, check func(context.Context) (bool, error)) error {
	end := time.Now().Add(timeout)
	wctx, cancel := context.WithDeadline(ctx, end)
	defer cancel()
	for {
		done, err := check(wctx)
		if err != nil {
			if ctx.Err() == nil && !time.Now().Before(end) {
				return waitEnded()
			}
			return err
		}
		if done {
			return nil
		}
		rest := time.Until(end)
		if rest <= 0 {
			return waitEnded()
		}
		if interval >= rest {
			// The pause runs to the end of the wait: no poll after it.
			if err := sleep(wctx, rest); err != nil && ctx.Err() != nil {
				return err
			}
			return waitEnded()
		}
		if err := sleep(wctx, interval); err != nil {
			if ctx.Err() != nil {
				return err
			}
			return waitEnded()
		}
	}
}

// Pause stops a running sandbox and keeps its files (pauseSandbox). Its
// processes end, and it returns the sandbox, paused, with PausedAt set.
// Pausing a paused sandbox changes nothing. Only a sandbox created with
// Capabilities ["pause"] on a provider that can pause it can be paused; any
// other returns 400 unsupported. While it is paused, Exec, the file calls,
// ports, SSH and the desktop return 409. A paused sandbox still ends at its
// ExpiresAt. It is safe to send again, so a 5xx is retried.
//
// nil req pauses as usual. req.Force stops a sandbox whose provider cannot
// save its disk now (Boat), and loses what was written since the last
// save. Force is behind the sandbox-force-pause feature flag, which may be
// off for the account: then the call returns a [*FeatureDisabledError].
func (s *SandboxesService) Pause(ctx context.Context, sandboxID string, req *SandboxPauseRequest, opts ...RequestOption) (*Sandbox, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	var body SandboxPauseRequest
	if req != nil {
		body = *req
	}
	obj, err := callJSON[SandboxObject](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewPauseSandboxRequest(server, sandboxID, body)
	}})
	if err != nil {
		return nil, err
	}
	return s.handle(*obj), nil
}

// Resume starts a paused sandbox again on the same provider
// (resumeSandbox), and returns it running. Its files are as they were, and
// its processes start again from the image. Resuming a running sandbox
// changes nothing. It is safe to send again, so a 5xx is retried.
//
// nil req resumes as usual. req.Reboot boots from disk and drops the saved
// memory (E2B), req.Resources resumes at a new size (Boat), and
// req.Reservation lets a persistent macOS start buy a Mac. Reboot and
// Resources are behind the e2b-resume-reboot and sandbox-resize feature
// flags, which may be off for the account: then the call returns a
// [*FeatureDisabledError].
func (s *SandboxesService) Resume(ctx context.Context, sandboxID string, req *SandboxResumeRequest, opts ...RequestOption) (*Sandbox, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	var body SandboxResumeRequest
	if req != nil {
		body = *req
	}
	obj, err := callJSON[SandboxObject](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewResumeSandboxRequest(server, sandboxID, body)
	}})
	if err != nil {
		return nil, err
	}
	return s.handle(*obj), nil
}

// Snapshot saves the files of a running sandbox, and its memory when
// body.Memory is true (createSnapshot). Start sandboxes from it with
// SnapshotID in [SandboxCreate]. It returns the snapshot, "ready" or still
// "creating": wait for it with [SnapshotsService.WaitReady], or pass params
// with Wait set. On Modal a memory snapshot ends the source sandbox, and
// needs body.EndSandbox. The call carries one Idempotency-Key across its
// retries, as [SandboxesService.Create] does.
func (s *SandboxesService) Snapshot(ctx context.Context, sandboxID string, body SnapshotCreate, params *CreateSnapshotParams, opts ...RequestOption) (*Snapshot, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	var p CreateSnapshotParams
	if params != nil {
		p = *params
	}
	p.IdempotencyKey = s.c.idempotencyKey(p.IdempotencyKey, opts)
	timeout := waitTimeout(p.Wait, p.WaitTimeoutSeconds, defaultSnapshotWaitTimeout)
	return callJSON[Snapshot](ctx, s.c, call{opts: opts, safe: p.IdempotencyKey != nil, timeout: timeout, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateSnapshotRequest(server, sandboxID, &p, body)
	}})
}

// GetDesktopScreen returns a PNG of the sandbox's screen
// (getDesktopScreen). Meadow starts the display first when it is not
// running, which takes about 4 seconds the first time. A sandbox on a
// provider without a desktop, or whose image lacks the desktop packages,
// returns 400 unsupported. The PNG is read into memory, up to the client's
// response limit ([WithMaxResponseBytes]).
func (s *SandboxesService) GetDesktopScreen(ctx context.Context, sandboxID string, opts ...RequestOption) ([]byte, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	return callBytes(ctx, s.c, call{opts: opts, safe: true, accept: "image/png", build: func(server string) (*http.Request, error) {
		return apigen.NewGetDesktopScreenRequest(server, sandboxID, &apigen.GetDesktopScreenParams{})
	}})
}

// GetDesktopScreenRegion returns a PNG of one region of the sandbox's
// screen, set by params.X, Y, Width and Height (getDesktopScreen). The
// region needs the desktop-extras feature flag, which may be off for the
// account: then it returns a [*FeatureDisabledError]. Otherwise it is
// [SandboxesService.GetDesktopScreen].
func (s *SandboxesService) GetDesktopScreenRegion(ctx context.Context, sandboxID string, params GetDesktopScreenParams, opts ...RequestOption) ([]byte, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	return callBytes(ctx, s.c, call{opts: opts, safe: true, accept: "image/png", build: func(server string) (*http.Request, error) {
		return apigen.NewGetDesktopScreenRequest(server, sandboxID, &params)
	}})
}

// GetDesktopStream returns a short-lived link to the sandbox's live
// desktop, which a person or an agent can watch and drive in a browser or
// a VNC client (getDesktopStream). Kind says how: "novnc_page" with URL, or
// "vnc_websocket" with only WebsocketURL. Set params.TTLSeconds for how long
// the link works (60 to 14400 seconds, 900 by default) and params.ViewOnly
// for a link that sends no input.
//
// The link is a bearer credential: anyone who holds URL or WebsocketURL can
// use the desktop until ExpiresAt, with no Meadow key. fmt prints both
// hidden; do not log them. While the desktop-stream feature is off for the
// account, the call returns a [*FeatureDisabledError].
func (s *SandboxesService) GetDesktopStream(ctx context.Context, sandboxID string, params *GetDesktopStreamParams, opts ...RequestOption) (*DesktopStream, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	var p GetDesktopStreamParams
	if params != nil {
		p = *params
	}
	return callJSON[DesktopStream](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetDesktopStreamRequest(server, sandboxID, &p)
	}})
}

// SendDesktopInput sends one click, drag, scroll, text or key press to the
// sandbox's desktop (sendDesktopInput). Set Type and the fields that type
// needs: X and Y for a click; ToX and ToY too for a drag; X, Y and Direction
// for a scroll; Text for text; Keys for a key press. It is sent once, so a
// retry never clicks twice.
func (s *SandboxesService) SendDesktopInput(ctx context.Context, sandboxID string, input DesktopInput, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewSendDesktopInputRequest(server, sandboxID, input)
	}}, nil)
}

func (s *SandboxesService) handle(obj SandboxObject) *Sandbox {
	return &Sandbox{
		SandboxObject: obj, service: s,
		Files:         &SandboxFiles{service: s.c.Files, sandboxID: obj.ID},
		Ports:         &SandboxPorts{service: s, sandboxID: obj.ID},
		Sidecars:      &SandboxSidecarOps{service: s.c.Sidecars, sandboxID: obj.ID},
		Code:          &SandboxCode{service: s.c.Code, sandboxID: obj.ID},
		Recordings:    &SandboxRecordings{service: s.c.Recordings, sandboxID: obj.ID},
		Accessibility: &SandboxAccessibility{service: s.c.Accessibility, sandboxID: obj.ID},
		Mounts:        &SandboxMounts{service: s, sandboxID: obj.ID},
		SSH:           &SandboxSSH{service: s, sandboxID: obj.ID},
	}
}

// waitTimeout is the deadline of a create that can wait for its result: the
// wait, or defaultSeconds when seconds is nil, plus waitMargin. It is 0, the
// client's timeout, when the create does not wait.
func waitTimeout(wait *bool, seconds *int, defaultSeconds int) time.Duration {
	if wait == nil || !*wait {
		return 0
	}
	if seconds != nil {
		defaultSeconds = *seconds
	}
	return time.Duration(defaultSeconds)*time.Second + waitMargin
}

// execTimeout is the deadline of a blocking command: its timeout, 600
// seconds by default, plus waitMargin.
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
	_ = c.FromShellCommand(script)
	return c
}

// Argv returns a command that runs as given, with no shell. The first entry
// must not be empty.
func Argv(args ...string) Command {
	var c Command
	_ = c.FromArgvCommand(args)
	return c
}

// GPU returns the Gpu of a [SandboxCreate] that asks for one GPU of
// gpuType, such as "H100".
func GPU(gpuType string) *SandboxCreateGPU {
	var g SandboxCreateGPU
	_ = g.FromGPUType(gpuType)
	return &g
}

// GPUs returns the Gpu of a [SandboxCreate] that asks for count GPUs of the
// first of types a provider can serve, in order of preference.
func GPUs(count int, types ...string) *SandboxCreateGPU {
	var g SandboxCreateGPU
	_ = g.FromSandboxGpu(SandboxGpu{Count: &count, Type: &types})
	return &g
}
