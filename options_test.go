package meadow

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestWithIdempotencyKeyReachesEveryCreate(t *testing.T) {
	ctx := context.Background()
	calls := map[string]func(c *Client) error{
		"Keys.Create": func(c *Client) error {
			_, err := c.Keys.Create(ctx, KeyCreate{ProjectID: "prj_0000000000000000000000p1"}, WithIdempotencyKey("chosen-0001"))
			return err
		},
		"Projects.Create": func(c *Client) error {
			_, err := c.Projects.Create(ctx, ProjectCreate{Name: "p"}, WithIdempotencyKey("chosen-0001"))
			return err
		},
		"Keys.Rotate": func(c *Client) error {
			_, err := c.Keys.Rotate(ctx, "key_0000000000000000000000k1", KeyRotate{}, WithIdempotencyKey("chosen-0001"))
			return err
		},
		"Sandboxes.ExecBackground": func(c *Client) error {
			_, err := c.Sandboxes.ExecBackground(ctx, "sbx_0000000000000000000000a1", ExecRequest{Command: Argv("true")}, WithIdempotencyKey("chosen-0001"))
			return err
		},
		"Sandboxes.Create": func(c *Client) error {
			_, err := c.Sandboxes.Create(ctx, SandboxCreate{}, nil, WithIdempotencyKey("chosen-0001"))
			return err
		},
		"Images.Create": func(c *Client) error {
			_, err := c.Images.Create(ctx, ImageCreate{Dockerfile: Ptr("FROM scratch")}, nil, WithIdempotencyKey("chosen-0001"))
			return err
		},
	}
	for name, run := range calls {
		t.Run(name, func(t *testing.T) {
			// A 429 is retried for every call, so the second try shows the
			// key is kept across retries.
			f, c := newFakeAPI(t, reply(429, errBody), reply(200, `{"id":"obj_0000"}`))
			if err := run(c); err != nil {
				t.Fatal(err)
			}
			for i, call := range f.calls {
				if got := call.Header.Get("Idempotency-Key"); got != "chosen-0001" {
					t.Fatalf("try %d sent Idempotency-Key %q", i+1, got)
				}
			}
			if len(f.calls) != 2 {
				t.Fatalf("%d tries", len(f.calls))
			}
		})
	}
}

func TestParamsIdempotencyKeyWinsOverTheOption(t *testing.T) {
	f, c := newFakeAPI(t, reply(202, string(fixture(t, "sandbox_running.json"))))
	_, err := c.Sandboxes.Create(context.Background(), SandboxCreate{}, &CreateSandboxParams{IdempotencyKey: Ptr("from-params")}, WithIdempotencyKey("from-option"))
	if err != nil {
		t.Fatal(err)
	}
	if got := f.calls[0].Header.Values("Idempotency-Key"); len(got) != 1 || got[0] != "from-params" {
		t.Fatalf("sent %q", got)
	}
}

func TestWithHeader(t *testing.T) {
	f, c := newFakeAPI(t, reply(200, string(fixture(t, "sandbox_running.json"))))
	if _, err := c.Sandboxes.Get(context.Background(), "sbx_0000000000000000000000a1", WithHeader("X-Trace", "trace-0001")); err != nil {
		t.Fatal(err)
	}
	if got := f.calls[0].Header.Get("X-Trace"); got != "trace-0001" {
		t.Fatalf("X-Trace %q", got)
	}

	f, c = newFakeAPI(t)
	_, err := c.Sandboxes.Get(context.Background(), "sbx_0000000000000000000000a1", WithHeader("authorization", "Bearer other"))
	if err == nil || len(f.calls) != 0 {
		t.Fatalf("Authorization was not refused: %v, %d calls", err, len(f.calls))
	}
}

func TestWithRequestMaxRetries(t *testing.T) {
	f, c := newFakeAPI(t, reply(500, errBody))
	if err := func() error {
		_, err := c.Sandboxes.Get(context.Background(), "sbx_0000000000000000000000a1", WithRequestMaxRetries(0))
		return err
	}(); err == nil {
		t.Fatal("no error")
	}
	if len(f.calls) != 1 {
		t.Fatalf("%d tries, want 1", len(f.calls))
	}
}

func TestWithRequestID(t *testing.T) {
	_, c := newFakeAPI(t,
		reply(200, string(fixture(t, "sandbox_running.json")), "X-Request-Id", "req_0000000000000000000000r1"),
		reply(404, errBody, "X-Request-Id", "req_0000000000000000000000r2"),
	)
	var id string
	if _, err := c.Sandboxes.Get(context.Background(), "sbx_0000000000000000000000a1", WithRequestID(&id)); err != nil {
		t.Fatal(err)
	}
	if id != "req_0000000000000000000000r1" {
		t.Fatalf("success id %q", id)
	}
	if _, err := c.Sandboxes.Get(context.Background(), "sbx_0000000000000000000000a1", WithRequestID(&id)); err == nil {
		t.Fatal("no error")
	}
	if id != "req_0000000000000000000000r2" {
		t.Fatalf("error id %q", id)
	}
}

// hangingAPI answers every request after stall, or when the request ends.
func hangingAPI(t *testing.T, stall time.Duration, answer func(w http.ResponseWriter)) (*Client, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		select {
		case <-r.Context().Done():
			return
		case <-time.After(stall):
		}
		answer(w)
	}))
	t.Cleanup(srv.Close)
	c, err := NewClient(WithAPIKey("mdw_test_0000000000000000"), WithBaseURL(srv.URL), WithTimeout(150*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	c.baseDelay = time.Millisecond
	return c, &n
}

func TestOneDeadlineCoversEveryTry(t *testing.T) {
	c, tries := hangingAPI(t, 5*time.Second, func(http.ResponseWriter) {})
	start := time.Now()
	err := getSandbox(c)
	var timeoutErr *TimeoutError
	if !errors.As(err, &timeoutErr) {
		t.Fatalf("got %T %v", err, err)
	}
	if took := time.Since(start); took > time.Second {
		t.Fatalf("a hung safe call took %v with a 150ms timeout and 2 retries", took)
	}
	if n := tries.Load(); n != 1 {
		t.Fatalf("%d tries after the deadline", n)
	}
}

func TestDeadlineCoversTheWaitBeforeARetry(t *testing.T) {
	_, c := newFakeAPI(t, reply(503, errBody, "Retry-After", "5"), reply(200, string(fixture(t, "sandbox_running.json"))))
	c.timeout = 150 * time.Millisecond
	start := time.Now()
	err := getSandbox(c)
	var timeoutErr *TimeoutError
	if !errors.As(err, &timeoutErr) {
		t.Fatalf("got %T %v", err, err)
	}
	if took := time.Since(start); took > time.Second {
		t.Fatalf("the wait before a retry ran past the deadline: %v", took)
	}
}

func TestDeadlineCoversTheBody(t *testing.T) {
	c, _ := hangingAPI(t, 0, func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		_, _ = io.WriteString(w, `{"id":`)
		w.(http.Flusher).Flush()
		time.Sleep(2 * time.Second)
	})
	err := getSandbox(c)
	var timeoutErr *TimeoutError
	if !errors.As(err, &timeoutErr) {
		t.Fatalf("a stalled body gave %T %v", err, err)
	}
}

func TestCallerCancelIsNotATimeout(t *testing.T) {
	c, _ := hangingAPI(t, 5*time.Second, func(http.ResponseWriter) {})
	c.timeout = 5 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := c.Sandboxes.Get(ctx, "sbx_0000000000000000000000a1")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %T %v", err, err)
	}
	var timeoutErr *TimeoutError
	if errors.As(err, &timeoutErr) {
		t.Fatal("the caller's deadline was reported as the SDK's timeout")
	}
}

func TestWithRequestTimeoutReplacesTheClientTimeout(t *testing.T) {
	c, _ := hangingAPI(t, 300*time.Millisecond, func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixture(t, "sandbox_running.json"))
	})
	if _, err := c.Sandboxes.Get(context.Background(), "sbx_0000000000000000000000a1", WithRequestTimeout(2*time.Second)); err != nil {
		t.Fatalf("a 2s call timeout still timed out: %v", err)
	}
}

// A download takes as long as it needs while bytes arrive, and times out
// when they stop for longer than the timeout.
func TestDownloadTimeoutIsPerRead(t *testing.T) {
	steady, _ := hangingAPI(t, 0, func(w http.ResponseWriter) {
		for range 6 {
			_, _ = io.WriteString(w, "chunk")
			w.(http.Flusher).Flush()
			time.Sleep(60 * time.Millisecond)
		}
	})
	r, err := steady.Sandboxes.DownloadFile(context.Background(), "sbx_0000000000000000000000a1", "/f")
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(r)
	_ = r.Close()
	if err != nil || string(data) != "chunkchunkchunkchunkchunkchunk" {
		t.Fatalf("a steady 360ms download with a 150ms timeout: %q, %v", data, err)
	}

	// The server sends the whole file at once and the caller reads it
	// slowly: time between reads does not count.
	prompt, _ := hangingAPI(t, 0, func(w http.ResponseWriter) {
		_, _ = io.WriteString(w, "abcdef")
	})
	r, err = prompt.Sandboxes.DownloadFile(context.Background(), "sbx_0000000000000000000000a1", "/f")
	if err != nil {
		t.Fatal(err)
	}
	var slow []byte
	for {
		time.Sleep(200 * time.Millisecond)
		var b [2]byte
		n, err := r.Read(b[:])
		slow = append(slow, b[:n]...)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("a slow reader of a sent file got %T %v", err, err)
		}
	}
	_ = r.Close()
	if string(slow) != "abcdef" {
		t.Fatalf("read %q", slow)
	}

	stalled, _ := hangingAPI(t, 0, func(w http.ResponseWriter) {
		_, _ = io.WriteString(w, "chunk")
		w.(http.Flusher).Flush()
		time.Sleep(2 * time.Second)
	})
	r, err = stalled.Sandboxes.DownloadFile(context.Background(), "sbx_0000000000000000000000a1", "/f")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	_, err = io.ReadAll(r)
	var timeoutErr *TimeoutError
	if !errors.As(err, &timeoutErr) {
		t.Fatalf("a stalled download gave %T %v", err, err)
	}
}

// CreateBuildContext keeps 10 minutes as its own deadline only when the
// client has no WithTimeout.
func TestCreateBuildContextHonoursWithTimeout(t *testing.T) {
	c, _ := hangingAPI(t, 2*time.Second, func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"bctx_0000000000000000000000c1"}`)
	})
	_, err := c.Images.CreateBuildContext(context.Background(), []byte("x"))
	var timeoutErr *TimeoutError
	if !errors.As(err, &timeoutErr) {
		t.Fatalf("a 150ms WithTimeout gave %T %v", err, err)
	}
}

// With no WithTimeout, CreateBuildContext waits its own 10 minutes, not the
// client's default.
func TestCreateBuildContextKeepsItsOwnDefault(t *testing.T) {
	c, _ := hangingAPI(t, 300*time.Millisecond, func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"bctx_0000000000000000000000c1"}`)
	})
	c.timeout, c.timeoutSet = 50*time.Millisecond, false // a short default that no WithTimeout set
	if _, err := c.Images.CreateBuildContext(context.Background(), []byte("x")); err != nil {
		t.Fatalf("the client's default replaced the 10 minutes: %v", err)
	}
	if err := getSandbox(c); err == nil {
		t.Fatal("the short default did not apply to another call")
	}
}

// A negative retry count is an error, as other out-of-range options are.
func TestNegativeRetriesAreAnError(t *testing.T) {
	if _, err := NewClient(WithAPIKey("mdw_test_0000000000000000"), WithMaxRetries(-1)); err == nil {
		t.Fatal("WithMaxRetries(-1) was accepted")
	}
	f, c := newFakeAPI(t)
	if _, err := c.Sandboxes.Get(context.Background(), "sbx_0000000000000000000000a1", WithRequestMaxRetries(-1)); err == nil {
		t.Fatal("WithRequestMaxRetries(-1) was accepted")
	}
	if len(f.calls) != 0 {
		t.Fatalf("%d requests sent", len(f.calls))
	}
}

// A call's own default deadline holds only while the client has no
// WithTimeout. WithTimeout(0) turns it off, as it turns off the client's.
func TestOwnDefaultDeadline(t *testing.T) {
	cl := call{ownDefault: buildContextTimeout}
	cases := []struct {
		name string
		opts []Option
		req  []RequestOption
		want time.Duration
	}{
		{"no WithTimeout", nil, nil, buildContextTimeout},
		{"WithTimeout(0)", []Option{WithTimeout(0)}, nil, 0},
		{"WithTimeout(30m)", []Option{WithTimeout(30 * time.Minute)}, nil, 30 * time.Minute},
		{"WithRequestTimeout(5s)", nil, []RequestOption{WithRequestTimeout(5 * time.Second)}, 5 * time.Second},
	}
	for _, tc := range cases {
		c, err := NewClient(append([]Option{WithAPIKey("mdw_test_0000000000000000")}, tc.opts...)...)
		if err != nil {
			t.Fatal(err)
		}
		cl.opts = tc.req
		if got, _ := c.limits(cl, resolveOptions(cl.opts)); got != tc.want {
			t.Errorf("%s: deadline %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestExecWaitsItsCommandTimeoutPlus30(t *testing.T) {
	if got := execTimeout(ExecRequest{}); got != 630*time.Second {
		t.Fatalf("no TimeoutSeconds: deadline %s, want 10m30s (Meadow kills the command after 600 seconds)", got)
	}
	if got := execTimeout(ExecRequest{TimeoutSeconds: Ptr(10)}); got != 40*time.Second {
		t.Fatalf("TimeoutSeconds 10: deadline %s, want 40s", got)
	}
	if got := execTimeout(ExecRequest{TimeoutSeconds: Ptr(3600)}); got != 3630*time.Second {
		t.Fatalf("TimeoutSeconds 3600: deadline %s, want 1h0m30s, with no upper bound", got)
	}
	// The command's deadline wins over a shorter client timeout. Only a
	// per-call WithRequestTimeout replaces it.
	c, err := NewClient(WithAPIKey("mdw_test_0000000000000000"), WithTimeout(90*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		req  ExecRequest
		opts []RequestOption
		want time.Duration
	}{
		{ExecRequest{}, nil, 630 * time.Second},
		{ExecRequest{TimeoutSeconds: Ptr(3600)}, nil, 3630 * time.Second},
		{ExecRequest{}, []RequestOption{WithRequestTimeout(5 * time.Second)}, 5 * time.Second},
	} {
		cl := call{timeout: execTimeout(tc.req), opts: tc.opts}
		if got, _ := c.limits(cl, resolveOptions(cl.opts)); got != tc.want {
			t.Errorf("client timeout 90s, %v: deadline %v, want %v", tc.req.TimeoutSeconds, got, tc.want)
		}
	}
}

// TestExecOutlivesAShortClientTimeout runs Exec, on the service and on a
// handle, against a server that answers after the client's own timeout.
// The command's deadline, its TimeoutSeconds plus 30 seconds, applies.
func TestExecOutlivesAShortClientTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"exit_code":0,"stdout":"done\n","stderr":"","timed_out":false}`)
	}))
	t.Cleanup(srv.Close)
	c, err := NewClient(WithAPIKey("mdw_test_0000000000000000"), WithBaseURL(srv.URL), WithTimeout(50*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	req := ExecRequest{Command: Shell("sleep 610; echo done"), TimeoutSeconds: Ptr(1)}
	if res, err := c.Sandboxes.Exec(ctx, "sbx_0000000000000000000000a1", req); err != nil || res.Stdout != "done\n" {
		t.Fatalf("service Exec: %v %v", res, err)
	}
	h := c.Sandboxes.handle(SandboxObject{ID: "sbx_0000000000000000000000a1"})
	if res, err := h.Exec(ctx, req); err != nil || res.Stdout != "done\n" {
		t.Fatalf("handle Exec: %v %v", res, err)
	}
	// A control: a call with no deadline of its own stops at the client's.
	var timeoutErr *TimeoutError
	if _, err := c.Sandboxes.Get(ctx, "sbx_0000000000000000000000a1"); !errors.As(err, &timeoutErr) {
		t.Fatalf("Get past the client timeout: %v", err)
	}
}

// TestExecStreamHasNoTotalDeadline streams keepalive comments for longer
// than the client's timeout before the output: the stream is not cut.
func TestExecStreamHasNoTotalDeadline(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for range 10 {
			_, _ = io.WriteString(w, ": keepalive\n\n")
			w.(http.Flusher).Flush()
			time.Sleep(40 * time.Millisecond)
		}
		_, _ = io.WriteString(w, "event: stdout\ndata: \"done\"\n\nevent: exit\ndata: {\"exit_code\":0}\n\n")
	}))
	t.Cleanup(srv.Close)
	c, err := NewClient(WithAPIKey("mdw_test_0000000000000000"), WithBaseURL(srv.URL), WithTimeout(100*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	st, err := c.Sandboxes.ExecStream(context.Background(), "sbx_0000000000000000000000a1", ExecRequest{Command: Shell("sleep 610; echo done")})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var out string
	exited := false
	for st.Next() {
		ev := st.Event()
		out += ev.Data
		exited = exited || ev.Event == "exit"
	}
	if err := st.Err(); err != nil || out != "done" || !exited {
		t.Fatalf("stream: %q exited %t: %v", out, exited, err)
	}
}
