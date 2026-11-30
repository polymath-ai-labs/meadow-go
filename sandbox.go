package meadow

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

const closeTimeout = 60 * time.Second

// Sandbox is a sandbox and the operations on it. It embeds the API object,
// so sandbox.ID and sandbox.Status read its fields. [SandboxesService.Create]
// and [SandboxesService.Get] return one.
//
// Close deletes it, so a deferred Close ends the sandbox when the function
// returns:
//
//	sandbox, err := client.Sandboxes.Create(ctx, meadow.SandboxCreate{...}, nil)
//	if err != nil { ... }
//	defer sandbox.Close()
type Sandbox struct {
	SandboxObject
	service *SandboxesService
}

// Format prints the sandbox's fields, never the client.
func (s Sandbox) Format(f fmt.State, verb rune) { s.SandboxObject.Format(f, verb) }

// String prints the sandbox's fields, never the client.
func (s Sandbox) String() string { return fmt.Sprint(s) }

// GoString prints the sandbox's fields, never the client.
func (s Sandbox) GoString() string { return fmt.Sprint(s) }

// Exec runs a command in the sandbox and waits for it to end.
func (s *Sandbox) Exec(ctx context.Context, req ExecRequest, opts ...RequestOption) (*ExecResult, error) {
	return s.service.Exec(ctx, s.ID, req, opts...)
}

// ExecStream runs a command and returns its output as it is written.
func (s *Sandbox) ExecStream(ctx context.Context, req ExecRequest, opts ...RequestOption) (*ExecStream, error) {
	return s.service.ExecStream(ctx, s.ID, req, opts...)
}

// ExecBackground starts a command and returns at once.
func (s *Sandbox) ExecBackground(ctx context.Context, req ExecRequest, opts ...RequestOption) (*Exec, error) {
	return s.service.ExecBackground(ctx, s.ID, req, opts...)
}

// UploadFile writes content to path in the sandbox.
func (s *Sandbox) UploadFile(ctx context.Context, path string, content []byte, opts ...RequestOption) error {
	return s.service.UploadFile(ctx, s.ID, path, content, opts...)
}

// DownloadFile reads the file at path in the sandbox. The caller closes the
// reader.
func (s *Sandbox) DownloadFile(ctx context.Context, path string, opts ...RequestOption) (io.ReadCloser, error) {
	return s.service.DownloadFile(ctx, s.ID, path, opts...)
}

// Refresh reads the sandbox again and updates its fields.
func (s *Sandbox) Refresh(ctx context.Context, opts ...RequestOption) error {
	fresh, err := s.service.Get(ctx, s.ID, opts...)
	if err != nil {
		return err
	}
	s.SandboxObject = fresh.SandboxObject
	return nil
}

// WaitRunning polls until the sandbox runs, and updates its fields. It
// returns an error when the sandbox ends as failed or terminated, or when
// the wait ends while it is still creating. nil params wait 5 minutes and
// poll every second (see [WaitRunningParams]).
func (s *Sandbox) WaitRunning(ctx context.Context, params *WaitRunningParams, opts ...RequestOption) error {
	fresh, err := s.service.WaitRunning(ctx, s.ID, params, opts...)
	if fresh != nil {
		s.SandboxObject = fresh.SandboxObject
	}
	return err
}

// Delete deletes the sandbox. A sandbox that is already gone is not an
// error.
func (s *Sandbox) Delete(ctx context.Context, opts ...RequestOption) error {
	left, err := s.service.Delete(ctx, s.ID, opts...)
	if IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if left != nil {
		s.SandboxObject = left.SandboxObject
	} else {
		s.Status = SandboxStatusTerminated
	}
	return nil
}

// Close deletes the sandbox with a 60 second timeout of its own, so it can be
// deferred after the caller's context has ended.
func (s *Sandbox) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), closeTimeout)
	defer cancel()
	return s.Delete(ctx)
}

// ExecEvent is one event of an [ExecStream]. fmt prints the length of Data,
// not the output itself.
type ExecEvent struct {
	// Event is "stdout", "stderr" or "exit", the API's SSE event name.
	Event string
	// Data is the text of a stdout or stderr event.
	Data string
	// ExitCode is the exit code, on the exit event.
	ExitCode int
	// TimedOut is true on the exit event of a command killed at its timeout.
	TimedOut bool
}

// Format prints the event with the length of Data in place of the output.
func (e ExecEvent) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprintf(f, "meadow.ExecEvent{Event: %q, Data: [%d bytes], ExitCode: %d, TimedOut: %t}", e.Event, len(e.Data), e.ExitCode, e.TimedOut)
}

// String prints the event with the length of Data in place of the output.
func (e ExecEvent) String() string { return fmt.Sprint(e) }

// GoString prints the event with the length of Data in place of the output.
func (e ExecEvent) GoString() string { return fmt.Sprint(e) }

const (
	maxSSELine  = 1 << 20
	maxSSEEvent = 4 << 20
)

// ExecStream reads the output of a command as server-sent events. Call Next
// until it returns false, then Err, and always Close, which ends the request
// and frees the connection; defer it so an early return also closes:
//
//	defer stream.Close()
//	for stream.Next() { ev := stream.Event(); ... }
//	if err := stream.Err(); err != nil { ... }
//
// Cancelling the context passed to [SandboxesService.ExecStream] also ends
// the stream. A line over 1 MiB or an event over 4 MiB ends it with a
// [*StreamError].
type ExecStream struct {
	body   io.ReadCloser
	reader *bufio.Reader
	client *Client
	// sent are the values of the request, hidden in an error event. They
	// never hold the key.
	sent   requestValues
	event  ExecEvent
	exited bool
	closed bool
	err    error
}

// ExecStream runs a command and returns its output as it is written
// (execInSandbox with stream). The stream has no deadline of the SDK's own:
// the command's TimeoutSeconds ends it, and ctx or Close ends it sooner. It
// is sent once.
func (s *SandboxesService) ExecStream(ctx context.Context, sandboxID string, req ExecRequest, opts ...RequestOption) (*ExecStream, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	req.Stream, req.Background = Ptr(true), nil
	resp, err := s.c.send(ctx, call{opts: opts, timeout: noTimeout, accept: "text/event-stream", build: func(server string) (*http.Request, error) { //nolint:bodyclose // the returned ExecStream owns the body and closes it
		return apigen.NewExecInSandboxRequest(server, sandboxID, &ExecInSandboxParams{}, req)
	}})
	if err != nil {
		return nil, err
	}
	sent, _ := json.Marshal(req)
	return &ExecStream{
		body: resp.Body, reader: bufio.NewReaderSize(resp.Body, 64<<10), client: s.c, sent: s.c.jsonValues(sent),
	}, nil
}

// Format prints the stream's state, never the client's key or the request.
func (st ExecStream) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprintf(f, "meadow.ExecStream{Exited: %t, Closed: %t, Err: %v}", st.exited, st.closed, st.err)
}

// String prints the stream's state, never the client's key or the request.
func (st ExecStream) String() string { return fmt.Sprint(st) }

// GoString prints the stream's state, never the client's key or the request.
func (st ExecStream) GoString() string { return fmt.Sprint(st) }

// Next reads the next event. It returns false after the exit event, at the
// end of the stream, or on an error. Events with other names are skipped.
func (st *ExecStream) Next() bool {
	for !st.exited && st.err == nil {
		name, data, ok := st.readEvent()
		if !ok {
			return false
		}
		if st.dispatch(name, data) {
			return true
		}
	}
	return false
}

// readEvent reads one event: its name and its data lines joined by \n.
func (st *ExecStream) readEvent() (string, string, bool) {
	var name string
	var data strings.Builder
	lines, size := 0, 0
	for {
		line, err := st.readLine()
		if err != nil {
			if errors.Is(err, io.EOF) && (name != "" || lines > 0) {
				return name, data.String(), true
			}
			st.fail(err)
			return "", "", false
		}
		switch {
		case line == "":
			if name == "" && lines == 0 {
				continue
			}
			return name, data.String(), true
		case strings.HasPrefix(line, ":"):
		case strings.HasPrefix(line, "event:"):
			name = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			chunk := strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " ")
			size += len(chunk) + 1
			if size > maxSSEEvent {
				st.fail(&StreamError{Message: "an event is larger than 4 MiB; the stream was closed"})
				return "", "", false
			}
			if lines > 0 {
				data.WriteByte('\n')
			}
			data.WriteString(chunk)
			lines++
		}
	}
}

// readLine reads one line without its line ending, refusing a line over
// 1 MiB.
func (st *ExecStream) readLine() (string, error) {
	var line []byte
	for {
		part, err := st.reader.ReadSlice('\n')
		if len(line)+len(part) > maxSSELine {
			return "", &StreamError{Message: "a line is longer than 1 MiB; the stream was closed"}
		}
		line = append(line, part...)
		switch {
		case err == nil:
			return strings.TrimRight(string(line), "\r\n"), nil
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF) && len(line) > 0:
			return strings.TrimRight(string(line), "\r\n"), nil
		default:
			return "", err
		}
	}
}

func (st *ExecStream) fail(err error) {
	var streamErr *StreamError
	switch {
	case errors.As(err, &streamErr):
		st.err = err
		_ = st.Close()
	case errors.Is(err, io.EOF):
		st.err = &StreamError{Message: "the stream ended with no exit event; the command's outcome is unknown"}
	default:
		st.err = readError(err)
	}
}

// dispatch handles one event and reports whether Next should return it.
func (st *ExecStream) dispatch(name, data string) bool {
	switch name {
	case "stdout", "stderr":
		var text string
		if err := json.Unmarshal([]byte(data), &text); err != nil {
			text = data
		}
		st.event = ExecEvent{Event: name, Data: text}
		return true
	case "exit":
		code, timedOut, ok := parseExit(data)
		if !ok {
			st.err = &StreamError{Message: "the exit event has no exit_code that is an integer from 0 to 255; the command's outcome is unknown"}
			_ = st.Close()
			return false
		}
		st.event = ExecEvent{Event: "exit", ExitCode: code, TimedOut: timedOut}
		st.exited = true
		return true
	case "error":
		st.err = &StreamError{Message: "the server ended the stream with an error", Err: streamError(data, st.client.secrets(st.sent))}
		return false
	default:
		return false
	}
}

// parseExit reads an exit event. It needs a JSON object with an exit_code
// that is an integer from 0 to 255. timed_out is optional and must be a
// boolean when present.
func parseExit(data string) (int, bool, bool) {
	var fields map[string]json.RawMessage
	if json.Unmarshal([]byte(data), &fields) != nil || fields == nil {
		return 0, false, false
	}
	raw, ok := fields["exit_code"]
	if !ok {
		return 0, false, false
	}
	if len(raw) == 0 || raw[0] == '"' {
		return 0, false, false
	}
	var number json.Number
	if json.Unmarshal(raw, &number) != nil {
		return 0, false, false
	}
	code, err := strconv.Atoi(number.String())
	if err != nil || code < 0 || code > 255 {
		return 0, false, false
	}
	var timedOut bool
	if rawTimedOut, present := fields["timed_out"]; present && json.Unmarshal(rawTimedOut, &timedOut) != nil {
		return 0, false, false
	}
	return code, timedOut, true
}

// streamError reads an error event through the same sanitizer as an error
// answer, with the same secrets. Body keeps at most 1 MiB of the raw data.
func streamError(data string, secrets []string) *Error {
	raw := []byte(data)
	if len(raw) > maxErrorBody {
		raw = raw[:maxErrorBody]
	}
	e := &Error{Body: raw}
	e.errorFields(raw, secrets)
	if e.Message == "" {
		var inner map[string]json.RawMessage
		if json.Unmarshal(raw, &inner) == nil {
			wrapped, _ := json.Marshal(map[string]any{"error": inner})
			e.errorFields(wrapped, secrets)
		}
	}
	if e.Message == "" {
		e.Message = sanitize(data, secrets, maxMessageRune)
	}
	return e
}

// Event returns the event Next read.
func (st *ExecStream) Event() ExecEvent { return st.event }

// Err returns the error that stopped the stream, or nil after the exit event.
func (st *ExecStream) Err() error { return st.err }

// Close ends the request and frees the connection. It is safe to call more
// than once. A failed close returns the error that stopped the stream, when
// there is one, and otherwise a [*ConnectionError].
func (st *ExecStream) Close() error {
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
