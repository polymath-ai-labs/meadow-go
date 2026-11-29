package meadow

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func limitClient(t *testing.T, h http.HandlerFunc, opts ...Option) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := NewClient(append([]Option{WithAPIKey(testKey), WithBaseURL(srv.URL), WithMaxRetries(0)}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func bigJSON(n int) string {
	return `{"id":"sbx_0000000000000000000000a1","labels":{"pad":"` + strings.Repeat("x", n) + `"}}`
}

func TestResponseSizeLimit(t *testing.T) {
	const limit = 64 << 10
	t.Run("chunked with no length", func(t *testing.T) {
		c := limitClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			body := bigJSON(4 * limit)
			for i := 0; i < len(body); i += 4096 {
				_, _ = io.WriteString(w, body[i:min(i+4096, len(body))])
				w.(http.Flusher).Flush()
			}
		}, WithMaxResponseBytes(limit))
		if err := getSandbox(c); !errors.Is(err, ErrResponseTooLarge) || !strings.Contains(err.Error(), fmt.Sprintf("larger than %d bytes", limit)) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("a gzip body that expands past the limit", func(t *testing.T) {
		var zipped bytes.Buffer
		zw := gzip.NewWriter(&zipped)
		_, _ = io.WriteString(zw, bigJSON(16*limit))
		_ = zw.Close()
		if zipped.Len() >= limit {
			t.Fatalf("the compressed body is %d bytes, not under the limit", zipped.Len())
		}
		c := limitClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(zipped.Bytes())
		}, WithMaxResponseBytes(limit))
		if err := getSandbox(c); !errors.Is(err, ErrResponseTooLarge) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("a content-length smaller than the body", func(t *testing.T) {
		body := `{"id":"sbx_0000000000000000000000a1","status":"running"}`
		c := limitClient(t, func(w http.ResponseWriter, _ *http.Request) {
			conn, buf, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			defer func() { _ = conn.Close() }()
			_, _ = fmt.Fprintf(buf, "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s%s",
				len(body), body, strings.Repeat("y", 4*limit))
			_ = buf.Flush()
		}, WithMaxResponseBytes(limit))
		sb, err := c.Sandboxes.Get(context.Background(), "sbx_0000000000000000000000a1")
		if err != nil || sb.Status != SandboxStatusRunning {
			t.Fatalf("got %v %v", sb, err)
		}
	})
	t.Run("the default is 32 MiB", func(t *testing.T) {
		c, err := NewClient(WithAPIKey(testKey))
		if err != nil || c.maxResponseBytes != 32<<20 || c.maxDownloadBytes != 2<<30 {
			t.Fatalf("defaults %d %d %v", c.maxResponseBytes, c.maxDownloadBytes, err)
		}
	})
}

func TestTotalDeadline(t *testing.T) {
	c := limitClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"sbx_0000000000000000000000a1","labels":{"pad":"`)
		for range 40 {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(25 * time.Millisecond):
			}
			_, _ = io.WriteString(w, "x")
			w.(http.Flusher).Flush()
		}
		_, _ = io.WriteString(w, `"}}`)
	}, WithTimeout(300*time.Millisecond))
	start := time.Now()
	err := getSandbox(c)
	var timeoutErr *TimeoutError
	if !errors.As(err, &timeoutErr) {
		t.Fatalf("a body that drips past the deadline: %T %v", err, err)
	}
	if took := time.Since(start); took > 900*time.Millisecond {
		t.Fatalf("the call took %v", took)
	}
}

func TestDownloadLimitAndStreaming(t *testing.T) {
	const limit = 1 << 20
	c := limitClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		chunk := bytes.Repeat([]byte("d"), 64<<10)
		for range 3 * limit / len(chunk) {
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	}, WithMaxDownloadBytes(limit))
	r, err := c.Sandboxes.DownloadFile(context.Background(), "sbx_0000000000000000000000a1", "/tmp/big")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	br := bufio.NewReaderSize(r, 4096)
	first, err := br.Peek(4096)
	if err != nil || len(first) != 4096 {
		t.Fatalf("the download does not stream: %d bytes, %v", len(first), err)
	}
	n, err := io.Copy(io.Discard, br)
	if !errors.Is(err, ErrResponseTooLarge) || n != limit {
		t.Fatalf("read %d bytes, err %v", n, err)
	}
}

func TestRetryAfterBounds(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, in := range []string{"NaN", "nan", "Inf", "+Inf", "-Inf", "-1", "-0.5", "1e400"} {
		if d, ok := parseRetryAfter(in, now); ok {
			t.Errorf("%q was accepted as %v", in, d)
		}
	}
	for _, in := range []string{"1e300", "9223372036854775807", fmt.Sprint(math.MaxFloat64)} {
		d, ok := parseRetryAfter(in, now)
		if !ok || d != maxRetryAfterSeconds*time.Second {
			t.Errorf("%q gave %v %v, want the bound", in, d, ok)
		}
	}
	if d, ok := parseRetryAfter("Fri, 01 Jan 2100 00:00:00 GMT", now); !ok || d != maxRetryAfterSeconds*time.Second {
		t.Errorf("a far date gave %v %v", d, ok)
	}

	f, c := newFakeAPI(t, reply(429, `{"error":{"type":"rate_limited","message":"slow"}}`, "Retry-After", "1e300"))
	if err := getSandbox(c); !IsRateLimited(err) || len(f.calls) != 1 {
		t.Fatalf("a huge retry-after is returned as the error: %v after %d sends", err, len(f.calls))
	}
}
