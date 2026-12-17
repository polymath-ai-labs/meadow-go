package meadow

import (
	"bufio"
	"bytes"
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
	defaultCodeTimeout         = 60
	defaultWaitTimeout         = 300
	defaultSnapshotWaitTimeout = 600
	waitMargin                 = 30 * time.Second
	pollInterval               = time.Second
)

// MachinesService holds the machine operations. Get it from [Client].
type MachinesService struct{ c *Client }

// Create creates a machine (createMachine). Pass params with Wait set to hold
// the call until the machine is running or failed. With no image, image ID
// or snapshot ID, each provider starts its default image. The call carries
// one Idempotency-Key across its retries, so a retry cannot start a second
// machine. A client with a session token sends no Idempotency-Key unless you
// set one, and without one its create is sent once on a 5xx or a lost
// connection.
//
// When the answer holds a machine that failed, Create returns a
// [*MachineFailedError] with the machine's id, its failure reason, the
// request id and the attempts. For owned BYOC hosts only, set Isolation to
// [MachineCreateIsolationHost] and Provider.Only to ["byoc"] (host isolation
// alone can still route to paid providers). Body.Count above 1 returns an
// error that wraps [ErrInvalidParam] before any request: use
// [MachinesService.CreateBatch].
func (s *MachinesService) Create(ctx context.Context, body MachineCreate, params *CreateMachineParams, opts ...RequestOption) (*Machine, error) {
	if body.Count != nil && *body.Count > 1 {
		return nil, invalidParam("body.Count", "must be 1 or unset; CreateBatch starts several machines")
	}
	raw, header, err := s.create(ctx, body, params, opts)
	if err != nil {
		return nil, err
	}
	var obj MachineObject
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, errors.New("meadow: the response is not the JSON the API describes")
	}
	sent := s.sentValues(body)
	if obj.Status == MachineStatusFailed {
		return nil, newMachineFailedError(obj, header.Get("X-Request-Id"), s.c.secrets(sent))
	}
	h := s.handle(obj)
	h.sent = &sent
	return h, nil
}

// CreateBatch starts count copies of one machine from one request
// (createMachine with count), from 1 to 20, and returns them in order. It
// takes the same body and params as [MachinesService.Create], and its
// count replaces body.Count. One Idempotency-Key covers the whole batch.
//
// Each copy is its own machine, so some can fail while others start. When any
// copy failed, or could not be created, CreateBatch returns a
// [*MachineFailedError] for the first one, with Failed set to how many
// failed, and with StartedIDs listing the copies that were created and did
// not fail. Those copies keep running and cost money: delete each with
// [MachinesService.Delete] when you do not want them.
func (s *MachinesService) CreateBatch(ctx context.Context, count int, body MachineCreate, params *CreateMachineParams, opts ...RequestOption) ([]*Machine, error) {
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
	var batch MachineBatch
	if shape.Object == string(MachineBatchObjectList) {
		if err := json.Unmarshal(raw, &batch); err != nil {
			return nil, errors.New("meadow: the response is not the JSON the API describes")
		}
	} else {
		// A count of 1 answers one machine, not a batch.
		var obj MachineObject
		if err := json.Unmarshal(raw, &obj); err != nil {
			return nil, errors.New("meadow: the response is not the JSON the API describes")
		}
		batch.Data = []MachineBatchItem{{Machine: &obj}}
	}
	return s.batchHandles(batch.Data, header.Get("X-Request-Id"), s.sentValues(body))
}

// Fork copies a running machine into body.Count new machines, 1 by default
// and at most 20 (forkMachine). The source keeps running. It returns the
// forks in order, and fails as [MachinesService.CreateBatch] does: when any
// fork failed it returns a [*MachineFailedError] for the first one, with
// StartedIDs listing the forks that started. Pass params with Wait set to
// hold the call until every fork is running or failed. The call carries one
// Idempotency-Key across its retries, so a retry cannot fork twice.
func (s *MachinesService) Fork(ctx context.Context, machineID string, body MachineForkCreate, params *ForkMachineParams, opts ...RequestOption) ([]*Machine, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	var p ForkMachineParams
	if params != nil {
		p = *params
	}
	p.IdempotencyKey = s.c.idempotencyKey(p.IdempotencyKey, opts)
	timeout := waitTimeout(p.Wait, p.WaitTimeoutSeconds, defaultWaitTimeout)
	fork, header, err := callJSONHeader[MachineFork](ctx, s.c, call{opts: opts, safe: p.IdempotencyKey != nil, timeout: timeout, build: func(server string) (*http.Request, error) {
		return apigen.NewForkMachineRequest(server, machineID, &p, body)
	}})
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(body)
	return s.batchHandles(fork.Data, header.Get("X-Request-Id"), s.c.jsonValues(raw))
}

// batchHandles turns the entries of a batch into handles. When any entry
// failed, it returns a [*MachineFailedError] for the first one, with Failed
// and StartedIDs set. sent are the values the request sent, hidden in the
// error.
func (s *MachinesService) batchHandles(items []MachineBatchItem, requestID string, sent requestValues) ([]*Machine, error) {
	secrets := s.c.secrets(sent)
	var failed *MachineFailedError
	var started []string
	out := make([]*Machine, 0, len(items))
	failures := 0
	for _, item := range items {
		var itemErr *MachineFailedError
		switch {
		case item.Machine != nil && item.Machine.Status == MachineStatusFailed:
			itemErr = newMachineFailedError(*item.Machine, requestID, secrets)
		case item.Machine != nil:
			h := s.handle(*item.Machine)
			h.sent = &sent
			out = append(out, h)
			started = append(started, sanitize(item.Machine.ID, secrets, maxFieldRune))
			continue
		case item.Error != nil:
			itemErr = newBatchItemError(*item.Error, requestID, secrets)
		default:
			itemErr = newBatchItemError(MachineBatchError{Code: "missing", Message: "the batch entry has no machine and no error"}, requestID, secrets)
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

// create sends createMachine and returns the raw answer and its headers.
func (s *MachinesService) create(ctx context.Context, body MachineCreate, params *CreateMachineParams, opts []RequestOption) (json.RawMessage, http.Header, error) {
	var p CreateMachineParams
	if params != nil {
		p = *params
	}
	p.IdempotencyKey = s.c.idempotencyKey(p.IdempotencyKey, opts)
	timeout := waitTimeout(p.Wait, p.WaitTimeoutSeconds, defaultWaitTimeout)
	// The Idempotency-Key makes a retry safe. On a session token there is
	// none unless the caller set one, and then the create is sent once.
	raw, header, err := callJSONHeader[json.RawMessage](ctx, s.c, call{opts: opts, safe: p.IdempotencyKey != nil, timeout: timeout, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateMachineRequest(server, &p, body)
	}})
	if err != nil {
		return nil, nil, err
	}
	return *raw, header, nil
}

// sentValues are the strings a create body sends, which sanitize hides in
// an error built from the answer, as it does in an API error: env values,
// the registry password and every other string of the body.
func (s *MachinesService) sentValues(body MachineCreate) requestValues {
	raw, _ := json.Marshal(body)
	return s.c.jsonValues(raw)
}

// Get reads a machine (getMachine).
func (s *MachinesService) Get(ctx context.Context, machineID string, opts ...RequestOption) (*Machine, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	sb, _, err := s.get(ctx, machineID, opts)
	return sb, err
}

// Status reads a machine's stored status passively without updating idle
// activity, acquiring a lease, or calling the provider (getMachineStatus).
func (s *MachinesService) Status(ctx context.Context, machineID string, opts ...RequestOption) (*MachineStatusSnapshot, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	return callJSON[MachineStatusSnapshot](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetMachineStatusRequest(server, machineID)
	}})
}

// get reads a machine and returns the headers of the answer too.
func (s *MachinesService) get(ctx context.Context, machineID string, opts []RequestOption) (*Machine, http.Header, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, nil, err
	}
	obj, header, err := callJSONHeader[MachineObject](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetMachineRequest(server, machineID)
	}})
	if err != nil {
		return nil, nil, err
	}
	return s.handle(*obj), header, nil
}

// List returns the first page of machines, newest first (listMachines).
// Each item is a [Machine] handle, as [MachinesService.Get] returns, and so
// is each item of [Page.NextPage] and [Page.All]. Range over [Page.All] to
// read every machine.
func (s *MachinesService) List(ctx context.Context, params *ListMachinesParams, opts ...RequestOption) (*Page[*Machine], error) {
	raw, err := getPage[MachineObject](ctx, s.c, params, opts, apigen.NewListMachinesRequest,
		func(p *ListMachinesParams, cursor *string) { p.Cursor = cursor })
	if err != nil {
		return nil, err
	}
	return s.handles(raw), nil
}

// handles turns a page of machine objects into a page of [Machine] handles,
// whose NextPage returns handles too.
func (s *MachinesService) handles(raw *Page[MachineObject]) *Page[*Machine] {
	page := &Page[*Machine]{Data: make([]*Machine, 0, len(raw.Data)), HasMore: raw.HasMore, NextCursor: raw.NextCursor}
	for _, obj := range raw.Data {
		page.Data = append(page.Data, s.handle(obj))
	}
	page.fetch = func(ctx context.Context, cursor string) (*Page[*Machine], error) {
		next, err := raw.fetch(ctx, cursor)
		if err != nil {
			return nil, err
		}
		return s.handles(next), nil
	}
	return page
}

// PreviewRoute shows where a create with body would go now (routeMachine):
// the providers it would try, in order, and the ones it would leave out,
// with the reason. It creates and reserves nothing, and no provider is
// called. A body
// that the create would refuse gets the same error here. It is safe to send
// again, so a 5xx is retried.
func (s *MachinesService) PreviewRoute(ctx context.Context, body MachineCreate, opts ...RequestOption) (*MachineRoute, error) {
	return callJSON[MachineRoute](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewRouteMachineRequest(server, body)
	}})
}

// Update changes a machine (updateMachine): its network rules, the env of
// future commands, its labels, its size, its lifetime, its idle timeout or
// its provider secrets. Send one field per call. A field left unset keeps
// its value; set IdleTimeoutSeconds to [Null] to turn the idle timeout off.
// An empty [NetworkRules] opens outbound traffic. A retry with ExtendBySeconds
// adds time again, so the SDK sends it once after a connection failure.
func (s *MachinesService) Update(ctx context.Context, machineID string, body MachineUpdate, opts ...RequestOption) (*Machine, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	obj, err := callJSON[MachineObject](ctx, s.c, call{opts: opts, safe: body.ExtendBySeconds == nil, build: func(server string) (*http.Request, error) {
		return apigen.NewUpdateMachineRequest(server, machineID, body)
	}})
	if err != nil {
		return nil, err
	}
	return s.handle(*obj), nil
}

// Delete deletes a machine (deleteMachine). It returns nil when the machine
// is gone, and the machine in "terminating" when the provider is slow:
// Meadow then finishes the teardown in the background.
func (s *MachinesService) Delete(ctx context.Context, machineID string, opts ...RequestOption) (*Machine, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	obj, err := callMaybeJSON[MachineObject](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteMachineRequest(server, machineID)
	}})
	if err != nil || obj == nil {
		return nil, err
	}
	return s.handle(*obj), nil
}

// Exec runs a command and waits for it to end (execInMachine, foreground).
// The call waits the command's TimeoutSeconds (600 by default) plus 30
// seconds. It is sent once: a command is never run twice by a retry.
func (s *MachinesService) Exec(ctx context.Context, machineID string, req ExecRequest, opts ...RequestOption) (*ExecResult, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	req.Stream, req.Background = nil, nil
	return callJSON[ExecResult](ctx, s.c, call{opts: opts, timeout: execTimeout(req), build: func(server string) (*http.Request, error) {
		return apigen.NewExecInMachineRequest(server, machineID, &apigen.ExecInMachineParams{}, req)
	}})
}

// ExecStream runs a command and returns its output as it is written
// (execInMachine with stream). The stream has no deadline of the SDK's own:
// the command's TimeoutSeconds ends it, and ctx or Close ends it sooner. It
// is sent once.
func (s *MachinesService) ExecStream(ctx context.Context, machineID string, req ExecRequest, opts ...RequestOption) (*ExecStream, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	req.Stream, req.Background = Ptr(true), nil
	resp, err := s.c.send(ctx, call{opts: opts, timeout: noTimeout, accept: "text/event-stream", build: func(server string) (*http.Request, error) { //nolint:bodyclose // the returned ExecStream owns the body and closes it
		return apigen.NewExecInMachineRequest(server, machineID, &apigen.ExecInMachineParams{}, req)
	}})
	if err != nil {
		return nil, err
	}
	sent, _ := json.Marshal(req)
	return &ExecStream{
		body: resp.Body, reader: bufio.NewReaderSize(resp.Body, 64<<10), client: s.c, sent: s.c.jsonValues(sent), header: resp.Header,
	}, nil
}

// ExecBackground starts a command and returns at once (execInMachine with
// background). Read its output with [MachinesService.GetExec]. The call
// carries an Idempotency-Key, so the server can tell a repeat apart, and it
// is still sent once on a 5xx or a lost connection.
func (s *MachinesService) ExecBackground(ctx context.Context, machineID string, req ExecRequest, opts ...RequestOption) (*Exec, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	req.Stream, req.Background = nil, Ptr(true)
	params := &apigen.ExecInMachineParams{IdempotencyKey: s.c.idempotencyKey(nil, opts)}
	return callJSON[Exec](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewExecInMachineRequest(server, machineID, params, req)
	}})
}

// GetExec reads a background command and its output from the given offsets
// (getExec). Set WaitSeconds to hold the call until there is new output.
func (s *MachinesService) GetExec(ctx context.Context, machineID, execID string, params *GetExecParams, opts ...RequestOption) (*Exec, error) {
	if err := pathIDs("machineID", machineID, "execID", execID); err != nil {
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
		return apigen.NewGetExecRequest(server, machineID, execID, &p)
	}})
}

// KillExec kills a background command (killExec).
func (s *MachinesService) KillExec(ctx context.Context, machineID, execID string, opts ...RequestOption) (*Exec, error) {
	if err := pathIDs("machineID", machineID, "execID", execID); err != nil {
		return nil, err
	}
	return callJSON[Exec](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewKillExecRequest(server, machineID, execID)
	}})
}

// WriteStdin sends data to the stdin of a background command started with
// Stdin set, and closes stdin when closeStdin is true (writeExecStdin). It is
// sent once.
func (s *MachinesService) WriteStdin(ctx context.Context, machineID, execID, data string, closeStdin bool, opts ...RequestOption) error {
	if err := pathIDs("machineID", machineID, "execID", execID); err != nil {
		return err
	}
	body := apigen.WriteExecStdinJSONRequestBody{Data: &data}
	if closeStdin {
		body.Close = Ptr(true)
	}
	return s.c.doJSON(ctx, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewWriteExecStdinRequest(server, machineID, execID, body)
	}}, nil)
}

// GetPortAccess returns the address and headers that reach a port the machine
// exposes (getPort).
func (s *MachinesService) GetPortAccess(ctx context.Context, machineID string, port int, opts ...RequestOption) (*PortAccess, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	if err := pathPort(port); err != nil {
		return nil, err
	}
	return callJSON[PortAccess](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetPortRequest(server, machineID, port)
	}})
}

// CreateSSHAccess returns SSH access to a machine created with SSH set
// (createSshAccess).
func (s *MachinesService) CreateSSHAccess(ctx context.Context, machineID string, opts ...RequestOption) (*SSHAccess, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	return callJSON[SSHAccess](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateSSHAccessRequest(server, machineID, apigen.SSHAccessRequest{})
	}})
}

// UploadFile writes content to path in the machine, replacing any file there
// (uploadFile). With [WithArchive]("tar"), content is an uncompressed tar,
// and the machine unpacks it into the directory at path, creating it. A body
// that is not a valid tar returns a 400 and writes nothing.
func (s *MachinesService) UploadFile(ctx context.Context, machineID, path string, content []byte, opts ...RequestOption) error {
	if err := pathIDs("machineID", machineID); err != nil {
		return err
	}
	params := &apigen.UploadFileParams{Path: path, Archive: archive[apigen.UploadFileParamsArchive](opts)}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, files: true, build: func(server string) (*http.Request, error) {
		return apigen.NewUploadFileRequestWithBody(server, machineID, params, "application/octet-stream", bytes.NewReader(content))
	}}, nil)
}

// DownloadFile reads the file at path in the machine (downloadFile). With
// [WithArchive]("tar"), it reads the directory at path as an uncompressed
// tar; a directory without it returns a 400. It streams: nothing is held in
// memory ([MachinesService.DownloadFileBytes] reads it all instead). The
// caller closes the reader. Reading past the client's download limit (2 GiB
// by default, [WithMaxDownloadBytes]) returns an error and closes the
// connection. The client's timeout bounds
// the wait for the answer and then each wait inside a Read, so a large file
// takes as long as it keeps arriving and time between reads does not count;
// a stall longer than the timeout returns a [*TimeoutError] from Read. Bound
// the whole download with ctx.
func (s *MachinesService) DownloadFile(ctx context.Context, machineID, path string, opts ...RequestOption) (io.ReadCloser, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	params := &apigen.DownloadFileParams{Path: path, Archive: archive[apigen.DownloadFileParamsArchive](opts)}
	resp, err := s.c.send(ctx, call{opts: opts, safe: true, idle: true, files: true, accept: "application/octet-stream", build: func(server string) (*http.Request, error) { //nolint:bodyclose // the caller closes the returned reader
		return apigen.NewDownloadFileRequest(server, machineID, params)
	}})
	if err != nil {
		return nil, err
	}
	return newLimitedBody(resp.Body, s.c.maxDownloadBytes, "download"), nil
}

// DownloadFileBytes reads the file at path in the machine into memory, as
// the Python and Node SDKs' downloadFile does. It reads at most the client's
// download limit (2 GiB by default, [WithMaxDownloadBytes]): a larger file
// returns an error that wraps [ErrResponseTooLarge]. It takes the same
// options as [MachinesService.DownloadFile], [WithArchive] included. For a
// large file, use DownloadFile and copy the stream where it goes.
func (s *MachinesService) DownloadFileBytes(ctx context.Context, machineID, path string, opts ...RequestOption) ([]byte, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	body, err := s.DownloadFile(ctx, machineID, path, opts...)
	if err != nil {
		return nil, err
	}
	data, err := readBounded(body, s.c.maxDownloadBytes)
	if closeErr := body.Close(); err == nil && closeErr != nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}
	return data, nil
}

// WaitRunningParams sets how long [MachinesService.WaitRunning] and
// [Machine.WaitRunning] wait. The zero value, or nil, waits 5 minutes and
// polls every second, as the Python and Node SDKs do.
type WaitRunningParams struct {
	// Timeout is the most time the whole wait takes, 5 minutes when 0. No
	// poll or pause runs past it. A deadline on ctx ends the wait sooner.
	Timeout time.Duration
	// Interval is the pause between two reads of the machine, 1 second when 0.
	Interval time.Duration
}

// WaitRunning polls the machine until it runs, and returns it. It returns a
// [*MachineFailedError] when the machine fails, with the request id of the
// read that showed it, and an error when the machine ends as paused,
// terminating or terminated, or when params.Timeout passes first. A status
// this SDK does not know counts as not running yet, so the wait goes on. The
// machine is returned with the error when the API sent one.
func (s *MachinesService) WaitRunning(ctx context.Context, machineID string, params *WaitRunningParams, opts ...RequestOption) (*Machine, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	return s.waitRunning(ctx, machineID, params, nil, opts)
}

// waitRunning is WaitRunning. sent are the values the create sent, when the
// caller has them, which the error of a failed machine hides with the key.
func (s *MachinesService) waitRunning(ctx context.Context, machineID string, params *WaitRunningParams, sent requestValues, opts []RequestOption) (*Machine, error) {
	if err := pathIDs("machineID", machineID); err != nil {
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
	var last *Machine
	var statusErr error
	err := poll(ctx, timeout, interval, machineWaitEnded, func(wctx context.Context) (bool, error) {
		sb, header, err := s.get(wctx, machineID, opts)
		if err != nil {
			return false, err
		}
		sb.sent = &sent
		last = sb
		switch sb.Status {
		case MachineStatusRunning:
			return true, nil
		case MachineStatusFailed:
			statusErr = newMachineFailedError(sb.MachineObject, header.Get("X-Request-Id"), s.c.secrets(sent))
			return false, statusErr
		case MachineStatusPaused, MachineStatusTerminating, MachineStatusTerminated:
			statusErr = machineEnded(sb.Status, sb.FailureReason, s.c.secrets(sent))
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

// Pause stops a running machine and keeps its files (pauseMachine). Its
// processes end, and it returns the machine, paused, with PausedAt set.
// Pausing a paused machine changes nothing. Only a machine created with
// Capabilities ["pause"] on a provider that can pause it can be paused; any
// other returns 400 unsupported. While it is paused, Exec, the file calls,
// ports, SSH and the desktop return 409. A paused machine still ends at its
// ExpiresAt. It is safe to send again, so a 5xx is retried.
func (s *MachinesService) Pause(ctx context.Context, machineID string, opts ...RequestOption) (*Machine, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	obj, err := callJSON[MachineObject](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewPauseMachineRequest(server, machineID, apigen.MachinePauseRequest{})
	}})
	if err != nil {
		return nil, err
	}
	return s.handle(*obj), nil
}

// Resume starts a paused machine again on the same provider
// (resumeMachine), and returns it running with PausedAt cleared and ResumedAt
// set to the UTC resume timestamp. Its files are as they were, and its
// processes start again from the image. Resuming a running machine changes
// nothing. It is safe to send again, so a 5xx is retried.
func (s *MachinesService) Resume(ctx context.Context, machineID string, opts ...RequestOption) (*Machine, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	obj, err := callJSON[MachineObject](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewResumeMachineRequest(server, machineID, apigen.MachineResumeRequest{})
	}})
	if err != nil {
		return nil, err
	}
	return s.handle(*obj), nil
}

// Snapshot saves the files of a running machine, and its memory when
// body.Memory is true (createSnapshot). Start machines from it with
// SnapshotID in [MachineCreate]. It returns the snapshot, "ready" or still
// "creating": wait for it with [SnapshotsService.WaitReady], or pass params
// with Wait set. On Modal a memory snapshot ends the source machine, and
// needs body.EndMachine. The call carries one Idempotency-Key across its
// retries, as [MachinesService.Create] does.
func (s *MachinesService) Snapshot(ctx context.Context, machineID string, body SnapshotCreate, params *CreateSnapshotParams, opts ...RequestOption) (*Snapshot, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	var p CreateSnapshotParams
	if params != nil {
		p = *params
	}
	p.IdempotencyKey = s.c.idempotencyKey(p.IdempotencyKey, opts)
	timeout := waitTimeout(p.Wait, p.WaitTimeoutSeconds, defaultSnapshotWaitTimeout)
	return callJSON[Snapshot](ctx, s.c, call{opts: opts, safe: p.IdempotencyKey != nil, timeout: timeout, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateSnapshotRequest(server, machineID, &p, body)
	}})
}

// GetDesktopScreen returns a PNG of the machine's screen
// (getDesktopScreen). Meadow starts the display first when it is not
// running, which takes about 4 seconds the first time. A machine on a
// provider without a desktop, or whose image lacks the desktop packages,
// returns 400 unsupported. The PNG is read into memory, up to the client's
// response limit ([WithMaxResponseBytes]).
func (s *MachinesService) GetDesktopScreen(ctx context.Context, machineID string, opts ...RequestOption) ([]byte, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	return callBytes(ctx, s.c, call{opts: opts, safe: true, accept: "image/png", build: func(server string) (*http.Request, error) {
		return apigen.NewGetDesktopScreenRequest(server, machineID, &apigen.GetDesktopScreenParams{})
	}})
}

// GetDesktopStream returns a short-lived link to the machine's live
// desktop, which a person or an agent can watch and drive in a browser or
// a VNC client (getDesktopStream). Kind says how: "meadow_proxy" gives a
// viewer URL for a browser, plus WebsocketURL and single-use Ticket for a
// custom VNC client; "novnc_page" gives a direct URL; "vnc_websocket" gives
// WebsocketURL only. Set params.TTLSeconds for how long the link works (60
// to 14400 seconds, 900 by default) and params.ViewOnly for a link that
// sends no input.
//
// The link and Ticket are bearer credentials: anyone who holds URL, Ticket,
// or a non-proxy WebsocketURL can use the desktop until ExpiresAt, with no
// Meadow key. fmt prints URL, WebsocketURL and Ticket hidden; do not log
// them. While the desktop-stream feature is off for the account, the call
// returns a [*FeatureDisabledError].
func (s *MachinesService) GetDesktopStream(ctx context.Context, machineID string, params *GetDesktopStreamParams, opts ...RequestOption) (*DesktopStream, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	var p GetDesktopStreamParams
	if params != nil {
		p = *params
	}
	return callJSON[DesktopStream](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetDesktopStreamRequest(server, machineID, &p)
	}})
}

// SendDesktopInput sends one click, drag, scroll, text or key press to the
// machine's desktop (sendDesktopInput). Set Type and the fields that type
// needs: X and Y for a click; ToX and ToY too for a drag; X, Y and Direction
// for a scroll; Text for text; Keys for a key press. It is sent once, so a
// retry never clicks twice.
func (s *MachinesService) SendDesktopInput(ctx context.Context, machineID string, input DesktopInput, opts ...RequestOption) error {
	if err := pathIDs("machineID", machineID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewSendDesktopInputRequest(server, machineID, input)
	}}, nil)
}

// DesktopActions sends up to 20 inputs to the machine's desktop in order
// (runDesktopActions), and with body.ScreenshotAfter set returns a picture
// of the screen in the same answer. When an input fails, none after it is
// sent. It is sent once, so a retry never clicks twice.
func (s *MachinesService) DesktopActions(ctx context.Context, machineID string, body DesktopActionsRequest, opts ...RequestOption) (*DesktopActionsResult, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	return callJSON[DesktopActionsResult](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewRunDesktopActionsRequest(server, machineID, body)
	}})
}

// RunCode runs code in the machine's code interpreter and waits for it to
// end (runMachineCode). The machine needs the code_interpreter capability.
// Code that raises still returns a result, with Error set. The call waits
// body.TimeoutSeconds (60 by default) plus 30 seconds. It is sent once.
func (s *MachinesService) RunCode(ctx context.Context, machineID string, body CodeRunRequest, opts ...RequestOption) (*CodeRunResult, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	body.Stream = nil
	secs := defaultCodeTimeout
	if body.TimeoutSeconds != nil {
		secs = *body.TimeoutSeconds
	}
	timeout := time.Duration(secs)*time.Second + waitMargin
	return callJSON[CodeRunResult](ctx, s.c, call{opts: opts, timeout: timeout, build: func(server string) (*http.Request, error) {
		return apigen.NewRunMachineCodeRequest(server, machineID, body)
	}})
}

// AttachAgentSignIn writes a stored coding agent sign-in into a running
// machine without recreating it (attachMachineAgentSignIn), and returns the
// machine. An agent that is already attached returns 409 unless
// body.Replace is true. It is sent once.
func (s *MachinesService) AttachAgentSignIn(ctx context.Context, machineID string, body AttachMachineAgentSignInRequest, opts ...RequestOption) (*Machine, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	obj, err := callJSON[MachineObject](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewAttachMachineAgentSignInRequest(server, machineID, body)
	}})
	if err != nil {
		return nil, err
	}
	return s.handle(*obj), nil
}

// AttachMachineSecret writes a stored project machine secret into a running
// machine without recreating it (attachMachineSecret), and returns the
// machine. A secret that is already attached returns 409. The machine can
// no longer be snapshotted or forked. It is sent once.
func (s *MachinesService) AttachMachineSecret(ctx context.Context, machineID string, body AttachMachineSecretRequest, opts ...RequestOption) (*Machine, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	obj, err := callJSON[MachineObject](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewAttachMachineSecretRequest(server, machineID, body)
	}})
	if err != nil {
		return nil, err
	}
	return s.handle(*obj), nil
}

// Recover asks the provider to bring a running machine back from an error
// state it can recover from (recoverMachine), and returns the machine. A
// healthy machine is returned unchanged. It is safe to send again.
func (s *MachinesService) Recover(ctx context.Context, machineID string, opts ...RequestOption) (*Machine, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	obj, err := callJSON[MachineObject](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewRecoverMachineRequest(server, machineID)
	}})
	if err != nil {
		return nil, err
	}
	return s.handle(*obj), nil
}

// Logs reads one page of the provider's log of the machine, oldest first
// (getMachineLogs). Pass NextCursor as params.Cursor to read on. A log line
// can hold anything the machine printed, secrets included: fmt prints each
// Message as its length.
func (s *MachinesService) Logs(ctx context.Context, machineID string, params *GetMachineLogsParams, opts ...RequestOption) (*MachineLogPage, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	var p GetMachineLogsParams
	if params != nil {
		p = *params
	}
	return callJSON[MachineLogPage](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetMachineLogsRequest(server, machineID, &p)
	}})
}

// Metrics reads the machine's current CPU, memory and disk use
// (getMachineMetrics). A figure Meadow cannot work out is nil.
func (s *MachinesService) Metrics(ctx context.Context, machineID string, params *GetMachineMetricsParams, opts ...RequestOption) (*MachineMetrics, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	var p GetMachineMetricsParams
	if params != nil {
		p = *params
	}
	return callJSON[MachineMetrics](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetMachineMetricsRequest(server, machineID, &p)
	}})
}

// ReloadVolumes makes the machine see the current files of its mounted
// volumes (reloadMachineVolumes). It is safe to send again.
func (s *MachinesService) ReloadVolumes(ctx context.Context, machineID string, opts ...RequestOption) error {
	if err := pathIDs("machineID", machineID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewReloadMachineVolumesRequest(server, machineID)
	}}, nil)
}

// PublishPort makes a port of a running machine reachable by anyone who has
// its URL (publishPort). The port must be in the create's Ports, and the
// project must allow public ports. It returns the port's address. It is safe
// to send again.
func (s *MachinesService) PublishPort(ctx context.Context, machineID string, port int, body PortPublishRequest, opts ...RequestOption) (*PortAccess, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	if err := pathPort(port); err != nil {
		return nil, err
	}
	return callJSON[PortAccess](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewPublishPortRequest(server, machineID, port, body)
	}})
}

// UnpublishPort makes a public port private again (unpublishPort). A port
// that is not public is not an error.
func (s *MachinesService) UnpublishPort(ctx context.Context, machineID string, port int, opts ...RequestOption) error {
	if err := pathIDs("machineID", machineID); err != nil {
		return err
	}
	if err := pathPort(port); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewUnpublishPortRequest(server, machineID, port)
	}}, nil)
}

// RevokeSSHAccess revokes every SSH credential the provider issued for the
// machine (revokeSshAccess). Some providers cannot revoke and return 400.
func (s *MachinesService) RevokeSSHAccess(ctx context.Context, machineID string, opts ...RequestOption) error {
	if err := pathIDs("machineID", machineID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewRevokeSSHAccessRequest(server, machineID)
	}}, nil)
}

// ListFiles returns the first page of the entries of the directory at
// params.Path, hidden ones included (listFiles). Range over [Page.All] to
// read every entry.
func (s *MachinesService) ListFiles(ctx context.Context, machineID string, params ListFilesParams, opts ...RequestOption) (*Page[FileEntry], error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	return getPage[FileEntry](ctx, s.c, &params, opts,
		func(server string, p *ListFilesParams) (*http.Request, error) {
			return apigen.NewListFilesRequest(server, machineID, p)
		},
		func(p *ListFilesParams, cursor *string) { p.Cursor = cursor })
}

// StatFile reads the type, size, mode and times of what is at path, without
// following a symbolic link (statFile).
func (s *MachinesService) StatFile(ctx context.Context, machineID, path string, opts ...RequestOption) (*FileEntry, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	return callJSON[FileEntry](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewStatFileRequest(server, machineID, &apigen.StatFileParams{Path: path})
	}})
}

// DeleteFile deletes the file, link or directory at path (deleteFile). A
// directory needs recursive.
func (s *MachinesService) DeleteFile(ctx context.Context, machineID, path string, recursive bool, opts ...RequestOption) error {
	if err := pathIDs("machineID", machineID); err != nil {
		return err
	}
	params := &apigen.DeleteFileParams{Path: path}
	if recursive {
		params.Recursive = Ptr(true)
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteFileRequest(server, machineID, params)
	}}, nil)
}

// MoveFile moves or renames what is at path to to (moveFile). It replaces
// what is at to only when overwrite is true. It is sent once.
func (s *MachinesService) MoveFile(ctx context.Context, machineID, path, to string, overwrite bool, opts ...RequestOption) error {
	if err := pathIDs("machineID", machineID); err != nil {
		return err
	}
	params := &apigen.MoveFileParams{Path: path, To: to}
	if overwrite {
		params.Overwrite = Ptr(true)
	}
	return s.c.doJSON(ctx, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewMoveFileRequest(server, machineID, params)
	}}, nil)
}

// CopyFile copies what is at path to to (copyFile). It replaces what is at
// to only when overwrite is true. It is sent once.
func (s *MachinesService) CopyFile(ctx context.Context, machineID, path, to string, overwrite bool, opts ...RequestOption) error {
	if err := pathIDs("machineID", machineID); err != nil {
		return err
	}
	body := FileCopyRequest{Path: path, To: to}
	if overwrite {
		body.Overwrite = Ptr(true)
	}
	return s.c.doJSON(ctx, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewCopyFileRequest(server, machineID, body)
	}}, nil)
}

// MakeDirectory creates the directory at path and its parents (makeDirectory).
// A directory that is already there is not an error.
func (s *MachinesService) MakeDirectory(ctx context.Context, machineID, path string, opts ...RequestOption) error {
	if err := pathIDs("machineID", machineID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewMakeDirectoryRequest(server, machineID, &apigen.MakeDirectoryParams{Path: path})
	}}, nil)
}

func (s *MachinesService) handle(obj MachineObject) *Machine {
	return &Machine{MachineObject: obj, service: s}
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

// GPU returns the Gpu of a [MachineCreate] that asks for one GPU of
// gpuType, such as "H100".
func GPU(gpuType string) *MachineCreateGPU {
	var g MachineCreateGPU
	_ = g.FromGPUType(gpuType)
	return &g
}

// GPUs returns the Gpu of a [MachineCreate] that asks for count GPUs of the
// first of types a provider can serve, in order of preference.
func GPUs(count int, types ...string) *MachineCreateGPU {
	var g MachineCreateGPU
	_ = g.FromMachineGpu(MachineGpu{Count: &count, Type: &types})
	return &g
}

// SendInboxMessage sends a JSON payload to a machine (sendMachineInboxMessage).
func (s *MachinesService) SendInboxMessage(ctx context.Context, machineID string, body SendMachineInboxMessageRequest, params *SendMachineInboxMessageParams, opts ...RequestOption) (*MachineInboxMessage, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	var p SendMachineInboxMessageParams
	if params != nil {
		p = *params
	}
	if p.IdempotencyKey == nil {
		p.IdempotencyKey = body.IdempotencyKey
	}
	p.IdempotencyKey = s.c.idempotencyKey(p.IdempotencyKey, opts)
	return callJSON[MachineInboxMessage](ctx, s.c, call{opts: opts, safe: p.IdempotencyKey != nil, build: func(server string) (*http.Request, error) {
		return apigen.NewSendMachineInboxMessageRequest(server, machineID, &p, body)
	}})
}

// ListInboxMessages lists inbox messages (listMachineInboxMessages).
func (s *MachinesService) ListInboxMessages(ctx context.Context, machineID string, params *ListMachineInboxMessagesParams, opts ...RequestOption) ([]MachineInboxMessage, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	return callList[MachineInboxMessage](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewListMachineInboxMessagesRequest(server, machineID, params)
	}})
}

// AckInboxMessage acknowledges a message (ackMachineInboxMessage).
func (s *MachinesService) AckInboxMessage(ctx context.Context, machineID string, messageID string, opts ...RequestOption) (*MachineInboxMessageMetadata, error) {
	if err := pathIDs("machineID", machineID, "messageID", messageID); err != nil {
		return nil, err
	}
	return callJSON[MachineInboxMessageMetadata](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewAckMachineInboxMessageRequest(server, machineID, messageID)
	}})
}

// DetachAgentSignIn removes an agent sign-in (detachMachineAgentSignIn).
func (s *MachinesService) DetachAgentSignIn(ctx context.Context, machineID string, agent Agent, opts ...RequestOption) (*Machine, error) {
	if err := pathIDs("machineID", machineID, "agent", string(agent)); err != nil {
		return nil, err
	}
	obj, err := callJSON[MachineObject](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewDetachMachineAgentSignInRequest(server, machineID, agent)
	}})
	if err != nil {
		return nil, err
	}
	return s.handle(*obj), nil
}

// RotateAgentSignIn rotates the active sign-in (rotateMachineAgentSignIn).
func (s *MachinesService) RotateAgentSignIn(ctx context.Context, machineID string, body RotateMachineAgentSignInRequest, params *RotateMachineAgentSignInParams, opts ...RequestOption) (*MachineAgentSignInRotation, error) {
	if err := pathIDs("machineID", machineID); err != nil {
		return nil, err
	}
	var p RotateMachineAgentSignInParams
	if params != nil {
		p = *params
	}
	p.IdempotencyKey = s.c.idempotencyKey(p.IdempotencyKey, opts)
	return callJSON[MachineAgentSignInRotation](ctx, s.c, call{opts: opts, safe: p.IdempotencyKey != nil, build: func(server string) (*http.Request, error) {
		return apigen.NewRotateMachineAgentSignInRequest(server, machineID, &p, body)
	}})
}
