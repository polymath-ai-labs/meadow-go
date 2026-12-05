package meadow

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// defaultCodeTimeout is the timeout_seconds the API applies to a code run
// that sets none.
const defaultCodeTimeout = 60

// CodeService runs code in the kept interpreter of a sandbox created with
// Capabilities ["code_interpreter"] (E2B and Daytona), and manages its
// contexts. Get it from [Client], or use [Sandbox.Code], which takes no
// sandbox id.
//
// Run is behind the sandbox-code-interpreter feature flag. RunStream and
// the context methods are behind the sandbox-code-extras feature flag too.
// Both are off by default, so they may be off for the account: then the
// call returns a [*FeatureDisabledError].
type CodeService struct{ c *Client }

// Run runs req.Code and waits for it to end (runSandboxCode). Variables
// and imports stay for the next run in the same context. Code that raises
// still returns a result, with Error set. fmt prints the output as its
// length. The call waits req.TimeoutSeconds (60 by default) plus 30
// seconds. It is sent once, so a retry never runs the code twice.
func (s *CodeService) Run(ctx context.Context, sandboxID string, req CodeRunRequest, opts ...RequestOption) (*CodeRunResult, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	req.Stream = nil
	return callJSON[CodeRunResult](ctx, s.c, call{opts: opts, timeout: codeTimeout(req), build: func(server string) (*http.Request, error) {
		return apigen.NewRunSandboxCodeRequest(server, sandboxID, req)
	}})
}

// RunStream runs req.Code and returns its output as it is written
// (runSandboxCode with stream). Read it with [CodeRunStream.Next], or
// [CodeRunStream.Wait] for the whole result. The stream has no deadline of
// the SDK's own: the code's timeout ends it, and ctx or Close ends it
// sooner. It is sent once. It needs the sandbox-code-extras feature flag,
// which may be off for the account: then it returns a
// [*FeatureDisabledError].
func (s *CodeService) RunStream(ctx context.Context, sandboxID string, req CodeRunRequest, opts ...RequestOption) (*CodeRunStream, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	req.Stream = Ptr(true)
	resp, err := s.c.send(ctx, call{opts: opts, timeout: noTimeout, accept: "text/event-stream", build: func(server string) (*http.Request, error) { //nolint:bodyclose // the returned CodeRunStream owns the body and closes it
		return apigen.NewRunSandboxCodeRequest(server, sandboxID, req)
	}})
	if err != nil {
		return nil, err
	}
	sent, _ := json.Marshal(req)
	return &CodeRunStream{
		body: resp.Body, sse: sseReader{reader: bufio.NewReaderSize(resp.Body, 64<<10)},
		client: s.c, sent: s.c.jsonValues(sent), header: resp.Header,
	}, nil
}

// ListContexts lists the live contexts of the sandbox's interpreter
// (listSandboxCodeContexts). It needs the sandbox-code-extras feature
// flag, which may be off for the account.
func (s *CodeService) ListContexts(ctx context.Context, sandboxID string, opts ...RequestOption) ([]CodeContext, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	list, err := callJSON[CodeContextList](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewListSandboxCodeContextsRequest(server, sandboxID)
	}})
	if err != nil {
		return nil, err
	}
	return list.Contexts, nil
}

// DeleteContext deletes a context and stops its kernel
// (deleteSandboxCodeContext). It is safe to send again. It needs the
// sandbox-code-extras feature flag, which may be off for the account.
func (s *CodeService) DeleteContext(ctx context.Context, sandboxID, contextID string, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID, "contextID", contextID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteSandboxCodeContextRequest(server, sandboxID, contextID)
	}}, nil)
}

// RestartContext clears a context's state and starts a fresh kernel under
// the same id (restartSandboxCodeContext). E2B and Blaxel restart; Daytona
// returns 400 unsupported. It is safe to send again. It needs the
// sandbox-code-extras feature flag, which may be off for the account.
func (s *CodeService) RestartContext(ctx context.Context, sandboxID, contextID string, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID, "contextID", contextID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewRestartSandboxCodeContextRequest(server, sandboxID, contextID)
	}}, nil)
}

// codeTimeout is the deadline of a code run: its timeout, 60 seconds by
// default, plus waitMargin.
func codeTimeout(req CodeRunRequest) time.Duration {
	secs := defaultCodeTimeout
	if req.TimeoutSeconds != nil {
		secs = *req.TimeoutSeconds
	}
	return time.Duration(secs)*time.Second + waitMargin
}

// CodeRunEvent is one event of a [CodeRunStream]. fmt prints the length of
// Text, not the output itself.
type CodeRunEvent struct {
	// Event is "stdout", "stderr", "result", "error" or "done", the API's
	// SSE event name.
	Event string
	// Text is the text of a stdout or stderr event.
	Text string
	// Result is the typed result of a result event.
	Result *CodeResult
	// Error is what the code raised, on an error event.
	Error *CodeError
	// Done holds the fields the done event sent, such as ContextID and
	// DurationMs. Fields it did not send are zero.
	Done *CodeRunResult
}

// Format prints the event with the length of Text in place of the output.
func (e CodeRunEvent) Format(f fmt.State, _ rune) {
	errName := ""
	if e.Error != nil {
		errName = e.Error.Name
	}
	_, _ = fmt.Fprintf(f, "meadow.CodeRunEvent{Event: %q, Text: [%d bytes], Result: %t, Error: %q, Done: %t}",
		e.Event, len(e.Text), e.Result != nil, errName, e.Done != nil)
}

// String prints the event with the length of Text in place of the output.
func (e CodeRunEvent) String() string { return fmt.Sprint(e) }

// GoString prints the event with the length of Text in place of the output.
func (e CodeRunEvent) GoString() string { return fmt.Sprint(e) }

// maxCodeOutput is how much of each output stream [CodeRunStream.Wait]
// keeps: the first 4 MiB. Past it the result is marked Truncated.
const maxCodeOutput = 4 << 20

// CodeRunStream reads the output of a code run as server-sent events. Call
// Next until it returns false, then Err, and always Close, which ends the
// request; defer it so an early return also closes:
//
//	defer stream.Close()
//	for stream.Next() { ev := stream.Event(); ... }
//	if err := stream.Err(); err != nil { ... }
//
// An error event is what the code raised, not a failure of the stream: Next
// returns it and goes on. A stream that ends with no done event, or that the
// server ends with an API error, ends with a [*StreamError].
type CodeRunStream struct {
	body   io.ReadCloser
	sse    sseReader
	client *Client
	// sent are the values of the request, hidden in an API error. They
	// never hold the key.
	sent   requestValues
	header http.Header
	event  CodeRunEvent
	done   bool
	closed bool
	err    error
	// result is what the events so far add up to, for Wait.
	result CodeRunResult
}

// Format prints the stream's state, never the client's key or the request.
func (st CodeRunStream) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprintf(f, "meadow.CodeRunStream{Done: %t, Closed: %t, Err: %v}", st.done, st.closed, st.err)
}

// String prints the stream's state, never the client's key or the request.
func (st CodeRunStream) String() string { return fmt.Sprint(st) }

// GoString prints the stream's state, never the client's key or the request.
func (st CodeRunStream) GoString() string { return fmt.Sprint(st) }

// Next reads the next event. It returns false after the done event, at the
// end of the stream, or on an error. Events with other names are skipped.
func (st *CodeRunStream) Next() bool {
	for !st.done && st.err == nil {
		name, data, err := st.sse.next()
		if err != nil {
			st.fail(err)
			return false
		}
		if st.dispatch(name, data) {
			return true
		}
	}
	return false
}

func (st *CodeRunStream) fail(err error) {
	var streamErr *StreamError
	switch {
	case errors.As(err, &streamErr):
		st.err = err
		_ = st.Close()
	case errors.Is(err, io.EOF):
		st.err = &StreamError{Message: "the stream ended with no done event; the code's outcome is unknown"}
	default:
		st.err = readError(err)
	}
}

// dispatch handles one event and reports whether Next should return it.
func (st *CodeRunStream) dispatch(name, data string) bool {
	switch name {
	case "stdout", "stderr":
		text := streamText(data)
		st.event = CodeRunEvent{Event: name, Text: text}
		st.keep(name, text)
		return true
	case "result":
		var r CodeResult
		if json.Unmarshal([]byte(data), &r) != nil {
			st.err = &StreamError{Message: "a result event is not the JSON the API describes"}
			_ = st.Close()
			return false
		}
		st.event = CodeRunEvent{Event: name, Result: &r}
		st.result.Results = append(st.result.Results, r)
		return true
	case "error":
		var raised CodeError
		if json.Unmarshal([]byte(data), &raised) == nil && raised.Name != "" {
			st.event = CodeRunEvent{Event: name, Error: &raised}
			st.result.Error = &raised
			return true
		}
		st.err = &StreamError{Message: "the server ended the stream with an error", Err: streamError(data, st.header, st.client.secrets(st.sent))}
		return false
	case "done":
		var done CodeRunResult
		_ = json.Unmarshal([]byte(data), &done)
		st.event = CodeRunEvent{Event: name, Done: &done}
		st.done = true
		if done.ContextID != nil {
			st.result.ContextID = done.ContextID
		}
		st.result.DurationMs = done.DurationMs
		st.result.Truncated = st.result.Truncated || done.Truncated
		if st.result.Error == nil {
			st.result.Error = done.Error
		}
		return true
	default:
		return false
	}
}

// streamText reads the text of an output event: a JSON string, or an
// object with a "text" or "data" string, or else the raw data.
func streamText(data string) string {
	var text string
	if json.Unmarshal([]byte(data), &text) == nil {
		return text
	}
	var obj struct {
		Text *string `json:"text"`
		Data *string `json:"data"`
	}
	if json.Unmarshal([]byte(data), &obj) == nil {
		switch {
		case obj.Text != nil:
			return *obj.Text
		case obj.Data != nil:
			return *obj.Data
		}
	}
	return data
}

// keep adds a chunk of output to the result, up to maxCodeOutput.
func (st *CodeRunStream) keep(name, text string) {
	dst := &st.result.Stdout
	if name == "stderr" {
		dst = &st.result.Stderr
	}
	if room := maxCodeOutput - len(*dst); len(text) > room {
		text, st.result.Truncated = text[:max(room, 0)], true
	}
	*dst += text
}

// Wait reads the stream to its end, then closes it. It returns the run's
// result: the output and results of the events, what the code raised, and
// the ContextID, DurationMs and Truncated the done event sent. It returns
// the stream's error when it ended without a done event.
func (st *CodeRunStream) Wait() (*CodeRunResult, error) {
	for st.Next() { //nolint:revive // Next adds each event to the result
	}
	closeErr := st.Close()
	if !st.done {
		if st.err != nil {
			return nil, st.err
		}
		if closeErr != nil {
			return nil, closeErr
		}
		return nil, &StreamError{Message: "the stream ended with no done event; the code's outcome is unknown"}
	}
	result := st.result
	if result.Results == nil {
		result.Results = []CodeResult{}
	}
	return &result, nil
}

// Event returns the event Next read.
func (st *CodeRunStream) Event() CodeRunEvent { return st.event }

// Err returns the error that stopped the stream, or nil after the done
// event. What the code raised is an event, not an error.
func (st *CodeRunStream) Err() error { return st.err }

// Close ends the request and frees the connection. It is safe to call more
// than once. A failed close returns the error that stopped the stream, when
// there is one, and otherwise a [*ConnectionError].
func (st *CodeRunStream) Close() error {
	if st.closed {
		return nil
	}
	st.closed = true
	err := st.body.Close()
	switch {
	case err == nil:
		return nil
	case st.err != nil:
		return st.err
	default:
		return closeError(err)
	}
}

// SandboxCode is the code interpreter of one sandbox. Read it from
// [Sandbox.Code].
type SandboxCode struct {
	service   *CodeService
	sandboxID string
}

// Format prints the sandbox id, never the client.
func (sc SandboxCode) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprintf(f, "meadow.SandboxCode{SandboxID: %q}", sc.sandboxID)
}

// Run runs code and waits for it to end. See [CodeService.Run].
func (sc *SandboxCode) Run(ctx context.Context, req CodeRunRequest, opts ...RequestOption) (*CodeRunResult, error) {
	return sc.service.Run(ctx, sc.sandboxID, req, opts...)
}

// RunStream runs code and returns its output as it is written. See
// [CodeService.RunStream].
func (sc *SandboxCode) RunStream(ctx context.Context, req CodeRunRequest, opts ...RequestOption) (*CodeRunStream, error) {
	return sc.service.RunStream(ctx, sc.sandboxID, req, opts...)
}

// ListContexts lists the interpreter's contexts. See
// [CodeService.ListContexts].
func (sc *SandboxCode) ListContexts(ctx context.Context, opts ...RequestOption) ([]CodeContext, error) {
	return sc.service.ListContexts(ctx, sc.sandboxID, opts...)
}

// DeleteContext deletes a context. See [CodeService.DeleteContext].
func (sc *SandboxCode) DeleteContext(ctx context.Context, contextID string, opts ...RequestOption) error {
	return sc.service.DeleteContext(ctx, sc.sandboxID, contextID, opts...)
}

// RestartContext clears a context's state. See
// [CodeService.RestartContext].
func (sc *SandboxCode) RestartContext(ctx context.Context, contextID string, opts ...RequestOption) error {
	return sc.service.RestartContext(ctx, sc.sandboxID, contextID, opts...)
}
