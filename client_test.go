package meadow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type recorded struct {
	Method, Path, Query, Body string
	Header                    http.Header
}

type fakeAPI struct {
	t       *testing.T
	mu      sync.Mutex
	calls   []recorded
	replies []func(w http.ResponseWriter)
	server  *httptest.Server
}

func newFakeAPI(t *testing.T, replies ...func(w http.ResponseWriter)) (*fakeAPI, *Client) {
	t.Helper()
	f := &fakeAPI{t: t, replies: replies}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		n := len(f.calls)
		f.calls = append(f.calls, recorded{r.Method, r.URL.Path, r.URL.RawQuery, string(body), r.Header.Clone()})
		f.mu.Unlock()
		if n >= len(f.replies) {
			t.Errorf("unexpected call %d: %s %s", n+1, r.Method, r.URL.Path)
			w.WriteHeader(http.StatusTeapot)
			return
		}
		f.replies[n](w)
	}))
	t.Cleanup(f.server.Close)
	c, err := NewClient(WithAPIKey("mdw_test_0000000000000000"), WithBaseURL(f.server.URL+"/"))
	if err != nil {
		t.Fatal(err)
	}
	c.baseDelay, c.maxDelay = time.Millisecond, 60*time.Second
	return f, c
}

// callCount is len(f.calls), read under the lock: a handler can still be
// recording a call that the client already gave up on.
func (f *fakeAPI) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func reply(status int, body string, headers ...string) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		for i := 0; i+1 < len(headers); i += 2 {
			w.Header().Set(headers[i], headers[i+1])
		}
		if body != "" {
			w.Header().Set("Content-Type", "application/json")
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

const errBody = `{"error":{"type":"internal","code":"internal_error","message":"boom"},"request_id":"req_000000000000000000000009"}`

func TestNewClientReadsTheEnvironment(t *testing.T) {
	t.Setenv("MEADOW_API_KEY", "")
	t.Setenv("MEADOW_BASE_URL", "")
	if _, err := NewClient(); !errors.Is(err, ErrNoAPIKey) {
		t.Fatalf("no key: got %v, want ErrNoAPIKey", err)
	}
	t.Setenv("MEADOW_API_KEY", "mdw_test_0000000000000001")
	c, err := NewClient()
	if err != nil {
		t.Fatal(err)
	}
	if c.BaseURL() != DefaultBaseURL || c.credential != "mdw_test_0000000000000001" {
		t.Fatalf("defaults: base %q key %q", c.BaseURL(), c.credential)
	}
	t.Setenv("MEADOW_BASE_URL", "http://localhost:9999/")
	c, _ = NewClient()
	if c.BaseURL() != "http://localhost:9999" {
		t.Fatalf("base URL from env: %q", c.BaseURL())
	}
	c, _ = NewClient(WithBaseURL("https://meadow.example"), WithAPIKey("mdw_test_0000000000000002"))
	if c.BaseURL() != "https://meadow.example" || c.credential != "mdw_test_0000000000000002" {
		t.Fatal("options do not override the environment")
	}
}

func TestRequestHeaders(t *testing.T) {
	f, c := newFakeAPI(t, reply(200, string(fixture(t, "sandbox_running.json"))))
	sb, err := c.Sandboxes.Get(context.Background(), "sbx_0000000000000000000000a1")
	if err != nil {
		t.Fatal(err)
	}
	if sb.ID != "sbx_0000000000000000000000a1" || sb.Status != SandboxStatusRunning || sb.Provider == nil || *sb.Provider != "modal" {
		t.Fatalf("decoded %+v", sb.SandboxObject)
	}
	h := f.calls[0].Header
	if h.Get("Authorization") != "Bearer mdw_test_0000000000000000" || h.Get("User-Agent") != "meadow-go/"+Version {
		t.Fatalf("headers %v", h)
	}
	if f.calls[0].Path != "/v1/sandboxes/sbx_0000000000000000000000a1" {
		t.Fatalf("path %s", f.calls[0].Path)
	}
}

func TestErrorEnvelope(t *testing.T) {
	_, c := newFakeAPI(t, reply(409, string(fixture(t, "error_not_running.json")), "X-Request-Id", "req_000000000000000000000004"))
	_, err := c.Sandboxes.Exec(context.Background(), "sbx_0000000000000000000000a1", ExecRequest{Command: Shell("true")})
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("got %T %v", err, err)
	}
	if apiErr.StatusCode != 409 || apiErr.Type != "conflict" || apiErr.Code != "sandbox_not_running" ||
		apiErr.RequestID != "req_000000000000000000000001" || apiErr.Message != "sandbox is not running" {
		t.Fatalf("fields %+v", apiErr)
	}
	if !IsConflict(err) || IsNotFound(err) {
		t.Fatal("predicates")
	}
	if !strings.Contains(err.Error(), "sandbox_not_running") {
		t.Fatalf("message %q", err.Error())
	}
}

func TestErrorWithoutEnvelope(t *testing.T) {
	_, c := newFakeAPI(t, reply(404, "", "X-Request-Id", "req_000000000000000000000004"))
	_, err := c.Images.Get(context.Background(), "img_0000000000000000000000c1")
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 404 || apiErr.RequestID != "req_000000000000000000000004" || !IsNotFound(err) {
		t.Fatalf("got %+v", err)
	}
}

func TestRetryRules(t *testing.T) {
	ok := reply(200, string(fixture(t, "sandbox_running.json")))
	tooMany := reply(429, `{"error":{"type":"rate_limited","message":"slow down"}}`, "Retry-After", "0")
	tests := []struct {
		name    string
		replies []func(http.ResponseWriter)
		call    func(*Client) error
		calls   int
		wantErr bool
	}{
		{"429 is retried for a safe call", []func(http.ResponseWriter){tooMany, tooMany, ok}, getSandbox, 3, false},
		{"429 is retried for a command", []func(http.ResponseWriter){tooMany, reply(200, string(fixture(t, "exec_result.json")))}, execTrue, 2, false},
		{"at most 3 sends", []func(http.ResponseWriter){tooMany, tooMany, tooMany}, getSandbox, 3, true},
		{"a retry-after above 60 seconds is not waited for", []func(http.ResponseWriter){reply(429, errBody, "Retry-After", "61")}, getSandbox, 1, true},
		{"a 5xx is retried for a safe call", []func(http.ResponseWriter){reply(502, errBody), ok}, getSandbox, 2, false},
		{"a 5xx is not retried for a command", []func(http.ResponseWriter){reply(502, errBody)}, execTrue, 1, true},
		{"x-should-retry on a restart retries a command", []func(http.ResponseWriter){
			reply(503, `{"error":{"type":"unavailable","code":"server_restarting","message":"restart"}}`, "X-Should-Retry", "true", "Retry-After", "0"),
			reply(200, string(fixture(t, "exec_result.json"))),
		}, execTrue, 2, false},
		{"x-should-retry with another code is ignored", []func(http.ResponseWriter){
			reply(503, `{"error":{"type":"unavailable","code":"not_configured","message":"no"}}`, "X-Should-Retry", "true"),
		}, execTrue, 1, true},
		{"x-should-retry false does not stop a safe retry", []func(http.ResponseWriter){reply(500, errBody, "X-Should-Retry", "false"), ok}, getSandbox, 2, false},
		{"a 4xx is not retried", []func(http.ResponseWriter){reply(400, errBody)}, getSandbox, 1, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, c := newFakeAPI(t, tt.replies...)
			err := tt.call(c)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err %v, want error %v", err, tt.wantErr)
			}
			if len(f.calls) != tt.calls {
				t.Fatalf("%d calls, want %d", len(f.calls), tt.calls)
			}
		})
	}
}

func getSandbox(c *Client) error {
	_, err := c.Sandboxes.Get(context.Background(), "sbx_0000000000000000000000a1")
	return err
}

func execTrue(c *Client) error {
	_, err := c.Sandboxes.Exec(context.Background(), "sbx_0000000000000000000000a1", ExecRequest{Command: Argv("true")})
	return err
}

func TestRetryAfterParsing(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for in, want := range map[string]time.Duration{"2": 2 * time.Second, "0.5": 500 * time.Millisecond, "Thu, 01 Jan 2026 00:00:03 GMT": 3 * time.Second} {
		got, ok := parseRetryAfter(in, now)
		if !ok || got != want {
			t.Errorf("%q: got %v %v, want %v", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "soon", "-1"} {
		if _, ok := parseRetryAfter(in, now); ok {
			t.Errorf("%q parsed", in)
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestConnectionFailures(t *testing.T) {
	var n int
	dialFails := roundTripFunc(func(*http.Request) (*http.Response, error) {
		n++
		return nil, &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
	})
	c, _ := NewClient(WithAPIKey("mdw_test_0000000000000000"), WithHTTPClient(&http.Client{Transport: dialFails}))
	c.baseDelay = time.Millisecond
	err := execTrue(c)
	var connErr *ConnectionError
	if !errors.As(err, &connErr) || n != 3 {
		t.Fatalf("a dial failure is retried for every call: %d sends, err %v", n, err)
	}

	n = 0
	reset := roundTripFunc(func(*http.Request) (*http.Response, error) {
		n++
		return nil, &net.OpError{Op: "read", Net: "tcp", Err: errors.New("connection reset")}
	})
	c, _ = NewClient(WithAPIKey("mdw_test_0000000000000000"), WithHTTPClient(&http.Client{Transport: reset}))
	c.baseDelay = time.Millisecond
	if err := execTrue(c); err == nil || n != 1 {
		t.Fatalf("a lost connection is not retried for a command: %d sends", n)
	}
	n = 0
	if err := getSandbox(c); err == nil || n != 3 {
		t.Fatalf("a lost connection is retried for a safe call: %d sends", n)
	}
}

func TestTimeout(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer slow.Close()
	c, _ := NewClient(WithAPIKey("mdw_test_0000000000000000"), WithBaseURL(slow.URL), WithTimeout(20*time.Millisecond), WithMaxRetries(0))
	var timeoutErr *TimeoutError
	if err := getSandbox(c); !errors.As(err, &timeoutErr) {
		t.Fatalf("got %T %v", err, err)
	}
}

func TestIdempotencyKeyIsReusedAcrossRetries(t *testing.T) {
	f, c := newFakeAPI(t, reply(500, errBody), reply(202, string(fixture(t, "sandbox_running.json"))))
	sb, err := c.Sandboxes.Create(context.Background(), SandboxCreate{Image: Ptr("python:3.12-slim")}, &CreateSandboxParams{Wait: Ptr(true)})
	if err != nil {
		t.Fatal(err)
	}
	first, second := f.calls[0].Header.Get("Idempotency-Key"), f.calls[1].Header.Get("Idempotency-Key")
	if first == "" || first != second {
		t.Fatalf("keys %q %q", first, second)
	}
	if f.calls[0].Query != "wait=true" || !strings.Contains(f.calls[0].Body, `"image":"python:3.12-slim"`) {
		t.Fatalf("request %+v", f.calls[0])
	}
	if sb.Status != SandboxStatusRunning {
		t.Fatal(sb.Status)
	}

	f, c = newFakeAPI(t, reply(202, string(fixture(t, "sandbox_running.json"))))
	if _, err := c.Sandboxes.Create(context.Background(), SandboxCreate{}, &CreateSandboxParams{IdempotencyKey: Ptr("mine")}); err != nil {
		t.Fatal(err)
	}
	if got := f.calls[0].Header.Get("Idempotency-Key"); got != "mine" {
		t.Fatalf("caller's key was replaced: %q", got)
	}
}

func TestPagination(t *testing.T) {
	f, c := newFakeAPI(t, reply(200, string(fixture(t, "sandboxes_page1.json"))), reply(200, string(fixture(t, "sandboxes_page2.json"))))
	page, err := c.Sandboxes.List(context.Background(), &ListSandboxesParams{Limit: Ptr(2)})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for sb, err := range page.All(context.Background()) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, sb.ID)
	}
	if strings.Join(ids, ",") != "sbx_0000000000000000000000a1,sbx_0000000000000000000000a2,sbx_0000000000000000000000a3" {
		t.Fatalf("ids %v", ids)
	}
	if f.calls[1].Query != "limit=2&cursor=cur_page2" {
		t.Fatalf("second page query %q", f.calls[1].Query)
	}
}

func TestPaginationStopsOnError(t *testing.T) {
	_, c := newFakeAPI(t, reply(200, string(fixture(t, "sandboxes_page1.json"))), reply(400, errBody))
	page, err := c.Sandboxes.List(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	var last error
	for _, err := range page.All(context.Background()) {
		n++
		last = err
	}
	if n != 3 || !IsBadRequest(last) {
		t.Fatalf("%d yields, last %v", n, last)
	}
}

func TestPagesAndHasNextPage(t *testing.T) {
	f, c := newFakeAPI(t, reply(200, string(fixture(t, "sandboxes_page1.json"))), reply(200, string(fixture(t, "sandboxes_page2.json"))))
	first, err := c.Sandboxes.List(context.Background(), &ListSandboxesParams{Limit: Ptr(2)})
	if err != nil {
		t.Fatal(err)
	}
	if !first.HasNextPage() {
		t.Fatal("the first page has no next page")
	}
	var sizes []int
	var last *Page[*Sandbox]
	for page, err := range first.Pages(context.Background()) {
		if err != nil {
			t.Fatal(err)
		}
		sizes = append(sizes, len(page.Data))
		last = page
	}
	if fmt.Sprint(sizes) != "[2 1]" || len(f.calls) != 2 {
		t.Fatalf("page sizes %v after %d calls", sizes, len(f.calls))
	}
	if last.HasNextPage() {
		t.Fatal("the last page has a next page")
	}
	if (&Page[int]{HasMore: true}).HasNextPage() {
		t.Fatal("a page with no cursor has a next page")
	}
}

func TestPagesStopsEarlyAndOnError(t *testing.T) {
	f, c := newFakeAPI(t, reply(200, string(fixture(t, "sandboxes_page1.json"))), reply(400, errBody))
	first, err := c.Sandboxes.List(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range first.Pages(context.Background()) {
		if err != nil {
			t.Fatal(err)
		}
		break
	}
	if len(f.calls) != 1 {
		t.Fatalf("breaking after the first page sent %d calls", len(f.calls))
	}
	var yields int
	var last error
	for page, err := range first.Pages(context.Background()) {
		yields++
		last = err
		if err != nil && page != nil {
			t.Fatal("an error came with a page")
		}
	}
	if yields != 2 || !IsBadRequest(last) {
		t.Fatalf("%d yields, last %v", yields, last)
	}
}

func TestExecStream(t *testing.T) {
	_, c := newFakeAPI(t, reply(200, string(fixture(t, "exec_stream.txt")), "Content-Type", "text/event-stream"))
	st, err := c.Sandboxes.ExecStream(context.Background(), "sbx_0000000000000000000000a1", ExecRequest{Command: Shell("x")})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	var got []string
	for st.Next() {
		ev := st.Event()
		got = append(got, ev.Event+":"+ev.Data)
		if ev.Event == "exit" && ev.ExitCode != 2 {
			t.Fatalf("exit code %d", ev.ExitCode)
		}
	}
	if err := st.Err(); err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, "|") != "stdout:line 1\n|stdout:line 2\n|stderr:warn\n|exit:" {
		t.Fatalf("events %q", got)
	}
}

func TestExecStreamFailures(t *testing.T) {
	cut := "event: stdout\ndata: \"start\\n\"\n\n"
	broken := cut + "event: error\ndata: {\"error\":{\"type\":\"unavailable\",\"code\":\"server_restarting\",\"message\":\"restart\"}}\n\n"
	for name, body := range map[string]string{"no exit": cut, "error event": broken} {
		t.Run(name, func(t *testing.T) {
			_, c := newFakeAPI(t, reply(200, body))
			st, err := c.Sandboxes.ExecStream(context.Background(), "sbx_0000000000000000000000a1", ExecRequest{Command: Shell("x")})
			if err != nil {
				t.Fatal(err)
			}
			for st.Next() {
			}
			var streamErr *StreamError
			if !errors.As(st.Err(), &streamErr) {
				t.Fatalf("got %v", st.Err())
			}
			if name == "error event" && (streamErr.Err == nil || streamErr.Err.Code != "server_restarting") {
				t.Fatalf("server error %+v", streamErr.Err)
			}
		})
	}
}

func TestExecRequestBody(t *testing.T) {
	f, c := newFakeAPI(t, reply(200, string(fixture(t, "exec_result.json"))), reply(202, `{"id":"exe_0000000000000000000000e1","status":"running","exit_code":null,"failure_reason":null,"finished_at":null}`))
	res, err := c.Sandboxes.Exec(context.Background(), "sbx_0000000000000000000000a1", ExecRequest{Command: Argv("python", "--version"), Stream: Ptr(true)})
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	_ = json.Unmarshal([]byte(f.calls[0].Body), &body)
	if _, streamed := body["stream"]; streamed || res.ExitCode != 0 {
		t.Fatalf("foreground body %s", f.calls[0].Body)
	}
	if !strings.Contains(f.calls[0].Body, `"command":["python","--version"]`) {
		t.Fatalf("argv body %s", f.calls[0].Body)
	}
	ex, err := c.Sandboxes.ExecBackground(context.Background(), "sbx_0000000000000000000000a1", ExecRequest{Command: Shell("sleep 1")})
	if err != nil || ex.ID != "exe_0000000000000000000000e1" {
		t.Fatalf("background %v %+v", err, ex)
	}
	if !strings.Contains(f.calls[1].Body, `"background":true`) || !strings.Contains(f.calls[1].Body, `"command":"sleep 1"`) || f.calls[1].Header.Get("Idempotency-Key") == "" {
		t.Fatalf("background request %+v", f.calls[1])
	}
}

func TestFiles(t *testing.T) {
	f, c := newFakeAPI(t, reply(204, ""), func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = io.WriteString(w, "hello")
	})
	sb := c.Sandboxes.handle(SandboxObject{ID: "sbx_0000000000000000000000a1"})
	if err := sb.UploadFile(context.Background(), "/tmp/hello.txt", []byte("hello")); err != nil {
		t.Fatal(err)
	}
	r, err := sb.DownloadFile(context.Background(), "/tmp/hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(r)
	_ = r.Close()
	up, down := f.calls[0], f.calls[1]
	if up.Method != "PUT" || up.Query != "path=%2Ftmp%2Fhello.txt" || up.Body != "hello" || up.Header.Get("Content-Type") != "application/octet-stream" {
		t.Fatalf("upload %+v", up)
	}
	if down.Method != "GET" || string(got) != "hello" {
		t.Fatalf("download %+v %q", down, got)
	}
}

func TestSandboxClose(t *testing.T) {
	f, c := newFakeAPI(t, reply(204, ""), reply(404, `{"error":{"type":"not_found","code":"sandbox_not_found","message":"gone"}}`))
	sb := c.Sandboxes.handle(SandboxObject{ID: "sbx_0000000000000000000000a1", Status: SandboxStatusRunning})
	if err := sb.Close(); err != nil || sb.Status != SandboxStatusTerminated {
		t.Fatalf("close %v %s", err, sb.Status)
	}
	if err := sb.Close(); err != nil {
		t.Fatalf("a second close: %v", err)
	}
	if f.calls[0].Method != "DELETE" {
		t.Fatal(f.calls[0].Method)
	}
}

func TestWaitRunning(t *testing.T) {
	creating := strings.Replace(string(fixture(t, "sandbox_running.json")), `"status":"running"`, `"status":"creating"`, 1)
	failed := strings.Replace(creating, `"status":"creating"`, `"status":"failed"`, 1)
	_, c := newFakeAPI(t, reply(200, creating), reply(200, string(fixture(t, "sandbox_running.json"))), reply(200, failed))
	sb := c.Sandboxes.handle(SandboxObject{ID: "sbx_0000000000000000000000a1"})
	if err := sb.WaitRunning(context.Background(), &WaitRunningParams{Interval: time.Millisecond}); err != nil || sb.Status != SandboxStatusRunning {
		t.Fatalf("wait %v %s", err, sb.Status)
	}
	if err := sb.WaitRunning(context.Background(), nil); err == nil || sb.Status != SandboxStatusFailed {
		t.Fatalf("a failed sandbox: %v %s", err, sb.Status)
	}
}

func TestOtherServices(t *testing.T) {
	f, c := newFakeAPI(t,
		reply(200, `{"object":"list","data":[{"id":"prj_0000000000000000000000p1","name":"default","created_at":"2026-01-01T00:00:00Z"}],"has_more":false}`),
		reply(201, `{"id":"key_0000000000000000000000k1","project_id":"prj_0000000000000000000000p1","created_at":"2026-01-01T00:00:00Z","secret":"mdw_test_0000000000000003"}`),
		reply(204, ""),
		reply(200, `{"object":"list","data":[{"provider":"modal","created_at":"2026-01-01T00:00:00Z"}],"has_more":false}`),
	)
	ctx := context.Background()
	projects, err := c.Projects.List(ctx)
	if err != nil || len(projects) != 1 || projects[0].ID != "prj_0000000000000000000000p1" {
		t.Fatalf("projects %v %+v", err, projects)
	}
	key, err := c.Keys.Create(ctx, KeyCreate{ProjectID: "prj_0000000000000000000000p1"})
	if err != nil || key.ID != "key_0000000000000000000000k1" || *key.Secret != "mdw_test_0000000000000003" {
		t.Fatalf("key %v %+v", err, key)
	}
	if err := c.Keys.Revoke(ctx, "key_0000000000000000000000k1"); err != nil {
		t.Fatal(err)
	}
	pks, err := c.ProviderKeys.List(ctx)
	if err != nil || len(pks) != 1 {
		t.Fatalf("provider keys %v %+v", err, pks)
	}
	if f.calls[1].Header.Get("Idempotency-Key") == "" || f.calls[2].Method != "DELETE" || f.calls[2].Path != "/v1/keys/key_0000000000000000000000k1" {
		t.Fatalf("calls %+v", f.calls)
	}
}

// An error event has no HTTP status of its own. Its error prints no status,
// takes the request id of the stream's response when the event has none,
// and the status helpers report false for it.
func TestExecStreamErrorEventHasNoStatus(t *testing.T) {
	cases := map[string]struct{ data, want string }{
		"with a code": {`{"error":{"type":"unavailable","code":"server_restarting","message":"restart"}}`,
			"meadow: exec stream: server_restarting: restart (request_id: req_7)"},
		"without a code": {`{"error":{"type":"provider_error","message":"sandbox provider exec request failed","retry":"check_outcome","outcome":"unknown"}}`,
			"meadow: exec stream: sandbox provider exec request failed (request_id: req_7)"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, c := newFakeAPI(t, reply(200, "event: error\ndata: "+tc.data+"\n\n", "X-Request-Id", "req_7"))
			st, err := c.Sandboxes.ExecStream(context.Background(), "sbx_0000000000000000000000a1", ExecRequest{Command: Shell("x")})
			if err != nil {
				t.Fatal(err)
			}
			for st.Next() {
			}
			err = st.Err()
			if err == nil || err.Error() != tc.want {
				t.Fatalf("got %v, want %s", err, tc.want)
			}
			var apiErr *Error
			if !errors.As(err, &apiErr) || apiErr.StatusCode != 0 || apiErr.RequestID != "req_7" {
				t.Fatalf("server error %+v", apiErr)
			}
			if got, want := fmt.Sprint(apiErr), strings.TrimPrefix(tc.want, "meadow: exec stream: "); got != want {
				t.Fatalf("fmt prints %q, want %q", got, want)
			}
			if IsInternalServer(err) || IsNotFound(err) || IsBadRequest(err) {
				t.Fatal("a status helper matched an error event")
			}
		})
	}
}

// Sandbox.Delete treats a 404 as gone only when the code says the sandbox
// is not found. Any other 404, such as a wrong base URL path, is an error.
func TestSandboxDeleteNotFound(t *testing.T) {
	running := string(fixture(t, "sandbox_running.json"))
	t.Run("sandbox_not_found", func(t *testing.T) {
		_, c := newFakeAPI(t, reply(200, running), reply(404, `{"error":{"type":"not_found","code":"sandbox_not_found","message":"sandbox not found"}}`))
		sandbox, err := c.Sandboxes.Get(context.Background(), "sbx_0000000000000000000000a1")
		if err != nil {
			t.Fatal(err)
		}
		if err := sandbox.Delete(context.Background()); err != nil {
			t.Fatalf("a deleted sandbox gave %v", err)
		}
		if sandbox.Status != SandboxStatusTerminated {
			t.Fatalf("status %q after delete", sandbox.Status)
		}
	})
	for name, body := range map[string]string{
		"another code": `{"error":{"type":"not_found","code":"project_not_found","message":"project not found"}}`,
		"no code":      `{"error":{"type":"not_found","message":"no route"}}`,
		"no envelope":  `404 page not found`,
	} {
		t.Run(name, func(t *testing.T) {
			_, c := newFakeAPI(t, reply(200, running), reply(404, body))
			sandbox, err := c.Sandboxes.Get(context.Background(), "sbx_0000000000000000000000a1")
			if err != nil {
				t.Fatal(err)
			}
			if err := sandbox.Delete(context.Background()); !IsNotFound(err) {
				t.Fatalf("got %v, want the 404", err)
			}
			if sandbox.Status != SandboxStatusRunning {
				t.Fatalf("status %q after a failed delete", sandbox.Status)
			}
		})
	}
}
