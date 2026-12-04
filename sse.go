package meadow

import (
	"bufio"
	"errors"
	"io"
	"strings"
)

// sseReader reads server-sent events: [ExecStream] and [FileWatch] use it.
type sseReader struct {
	reader *bufio.Reader
}

// next reads one event: its name and its data lines joined by \n. A
// comment line is skipped. At the end of the stream it returns [io.EOF], and
// a line over 1 MiB or an event over 4 MiB returns a [*StreamError].
func (r *sseReader) next() (string, string, error) {
	var name string
	var data strings.Builder
	lines, size := 0, 0
	for {
		line, err := r.readLine()
		if err != nil {
			if errors.Is(err, io.EOF) && (name != "" || lines > 0) {
				return name, data.String(), nil
			}
			return "", "", err
		}
		switch {
		case line == "":
			if name == "" && lines == 0 {
				continue
			}
			return name, data.String(), nil
		case strings.HasPrefix(line, ":"):
		case strings.HasPrefix(line, "event:"):
			name = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			chunk := strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " ")
			size += len(chunk) + 1
			if size > maxSSEEvent {
				return "", "", &StreamError{Message: "an event is larger than 4 MiB; the stream was closed"}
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
func (r *sseReader) readLine() (string, error) {
	var line []byte
	for {
		part, err := r.reader.ReadSlice('\n')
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
