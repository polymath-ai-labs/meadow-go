package meadow

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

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
	sent requestValues
	// header holds the headers of the response that opened the stream.
	header http.Header
	event  ExecEvent
	exited bool
	closed bool
	err    error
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
		st.err = &StreamError{Message: "the server ended the stream with an error", Err: streamError(data, st.header, st.client.secrets(st.sent))}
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
// The event has no status, so StatusCode stays 0. Header and, when the event
// names none, RequestID come from the response that opened the stream.
func streamError(data string, header http.Header, secrets []string) *Error {
	raw := []byte(data)
	if len(raw) > maxErrorBody {
		raw = raw[:maxErrorBody]
	}
	e := &Error{Body: raw, Header: header}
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
	if e.RequestID == "" {
		e.RequestID = sanitize(header.Get("X-Request-Id"), secrets, maxFieldRune)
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
