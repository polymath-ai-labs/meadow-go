package meadow

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestHiddenFieldsPrintHidden(t *testing.T) {
	user := "daytona-user-0000"
	env := map[string]string{"TOKEN": "env-value-0000"}
	output := "printed-output-0000"
	var userKeyStr UserAPIKeyCredentials
	_ = userKeyStr.FromUserAPIKeyString("user-key-plain-0000")
	var userKeyObj UserAPIKeyCredentials
	_ = userKeyObj.FromUserAPIKeyObject(UserAPIKeyObject{"api_key": "user-key-obj-0000"})
	values := map[string]struct {
		v      any
		hidden []string
		shown  string
	}{
		"SSHAccess":                   {SSHAccess{Host: "ssh.example", Port: 22, Username: user, PrivateKey: Ptr("key-0000")}, []string{user, "key-0000"}, "[redacted]"},
		"UserAPIKeyPutString":         {UserAPIKeyPut{Credentials: &userKeyStr}, []string{"user-key-plain-0000"}, "[redacted]"},
		"UserAPIKeyPutObject":         {UserAPIKeyPut{Credentials: &userKeyObj}, []string{"user-key-obj-0000"}, "[redacted]"},
		"UserAPIKeyCredentialsString": {userKeyStr, []string{"user-key-plain-0000"}, "[redacted]"},
		"UserAPIKeyCredentialsObject": {userKeyObj, []string{"user-key-obj-0000"}, "[redacted]"},
		"UserAPIKeyObject":            {UserAPIKeyObject{"api_key": "user-key-map-0000"}, []string{"user-key-map-0000"}, "[redacted]"},
		"PortAccess":                  {PortAccess{Port: 8080, URL: "https://port.example/t0000", Headers: &map[string]string{"Authorization": "tok-0000"}}, []string{"port.example/t0000", "tok-0000"}, "[redacted]"},
		"MachineCreate":               {MachineCreate{Image: Ptr("python:3.12-slim"), Env: &env, WebhookSecret: Ptr("hook-0000")}, []string{"env-value-0000", "hook-0000"}, "[redacted]"},
		"ProjectAgentLogin":           {ProjectAgentLogin{UserCode: Ptr("code-0000"), VerificationURL: Ptr("url-0000")}, []string{"code-0000", "url-0000"}, "[redacted]"},
		"MachineInboxMessage":         {MachineInboxMessage{Body: "payload-0000"}, []string{"payload-0000"}, "[redacted]"},
		"ExecRequest":                 {ExecRequest{Command: Shell("env"), Env: &env}, []string{"env-value-0000"}, "[redacted]"},
		"ExecResult":                  {ExecResult{Stdout: output, Stderr: "e"}, []string{output}, "[19 bytes]"},
		"Exec":                        {Exec{ID: "exe_0000000000000000000000e1", Status: "running", Stdout: Ptr(output)}, []string{output}, "[19 bytes]"},
		"ExecEvent":                   {ExecEvent{Event: "stdout", Data: output}, []string{output}, "[19 bytes]"},
	}
	for name, tt := range values {
		t.Run(name, func(t *testing.T) {
			for _, out := range formats(tt.v) {
				for _, h := range tt.hidden {
					if strings.Contains(out, h) {
						t.Fatalf("printed %q: %s", h, out)
					}
				}
				if !strings.Contains(out, tt.shown) {
					t.Fatalf("lacks %q: %s", tt.shown, out)
				}
			}
			if name == "ExecEvent" {
				return
			}
			raw, err := json.Marshal(tt.v)
			if err != nil || !strings.Contains(string(raw), tt.hidden[0]) {
				t.Fatalf("encoding/json must keep the value: %s %v", raw, err)
			}
		})
	}
}

func TestExecStreamNeverPrintsTheKey(t *testing.T) {
	_, c := newFakeAPI(t, reply(200, string(fixture(t, "exec_stream.txt"))))
	st, err := c.Machines.ExecStream(context.Background(), "mch_0000000000000000000000a1", ExecRequest{Command: Shell("x")})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, out := range append(formats(st), fmt.Sprintf("%+v", *st)) {
		if strings.Contains(out, testKey) {
			t.Fatalf("printed the key: %s", out)
		}
	}
}

func TestErrorFieldsAreSanitized(t *testing.T) {
	pem := "-----BEGIN RSA PRIVATE KEY-----\nMIIBOgIBAAJBAKj\n-----END RSA PRIVATE KEY-----"
	shapes := []string{
		"AIza" + strings.Repeat("g", 30),
		"xai-" + strings.Repeat("h", 20),
		"ak-" + strings.Repeat("i", 12),
		"as-" + strings.Repeat("j", 12),
		"dtn_" + strings.Repeat("k", 12),
		"whsec_" + strings.Repeat("l", 12),
		"sk-proj-" + strings.Repeat("m", 20),
		pem,
	}
	body, _ := json.Marshal(map[string]any{
		"error": map[string]any{
			"type":    "conflict\nInjected: yes",
			"code":    strings.Repeat("c", 300),
			"param":   testKey,
			"message": "first line\r\nsecond " + strings.Join(shapes, " "),
		},
		"request_id": "req_000000000000000000000004\u0085",
	})
	_, c := newFakeAPI(t, reply(409, string(body)))
	err := getMachine(c)
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("got %v", err)
	}
	if apiErr.Type != `conflict\u000aInjected: yes` || strings.ContainsAny(apiErr.Message, "\r\n") || !strings.Contains(apiErr.Message, `\u000d\u000a`) {
		t.Fatalf("control characters: type %q message %q", apiErr.Type, apiErr.Message)
	}
	if n := len([]rune(apiErr.Code)); n != maxFieldRune+3 {
		t.Fatalf("code is %d characters", n)
	}
	if apiErr.Param != "[redacted]" || apiErr.RequestID != `req_000000000000000000000004\u0085` {
		t.Fatalf("param %q request id %q", apiErr.Param, apiErr.RequestID)
	}
	for _, shape := range append(shapes, "MIIBOgIBAAJBAKj") {
		if strings.Contains(apiErr.Message, shape) {
			t.Fatalf("message holds %q", shape)
		}
	}
}

func TestErrorFieldsThatAreNotStrings(t *testing.T) {
	_, c := newFakeAPI(t, reply(400, `{"error":{"type":{"x":1},"code":7,"message":["a"],"param":null},"request_id":5}`, "X-Request-Id", "req_000000000000000000000005"))
	err := getMachine(c)
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Type != "" || apiErr.Code != "" || apiErr.RequestID != "req_000000000000000000000005" {
		t.Fatalf("got %+v", err)
	}
}

func TestErrorPrintsNoRawDiagnostics(t *testing.T) {
	_, c := newFakeAPI(t, reply(400, `{"error":{"type":"invalid_request","message":"bad"},"raw":"raw-body-0000"}`, "X-Raw", "raw-header-0000"))
	err := getMachine(c)
	var apiErr *Error
	if !errors.As(err, &apiErr) || !bytes.Contains(apiErr.Body, []byte("raw-body-0000")) || apiErr.Header.Get("X-Raw") != "raw-header-0000" {
		t.Fatalf("raw access: %v", err)
	}
	raw, _ := json.Marshal(apiErr)
	for _, out := range append(formats(apiErr), string(raw), fmt.Sprintf("%#v", err)) {
		if strings.Contains(out, "raw-body-0000") || strings.Contains(out, "raw-header-0000") {
			t.Fatalf("printed raw diagnostics: %s", out)
		}
	}
}

func TestRedirectMessageNamesOnlyTheOrigin(t *testing.T) {
	_, c := newFakeAPI(t, reply(307, "", "Location", "https://user:pw@other.example:8443/v1/steal?token=t0000"))
	err := getMachine(c)
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("got %v", err)
	}
	if !strings.Contains(apiErr.Message, "https://other.example:8443;") || strings.ContainsAny(apiErr.Message, "@?") || strings.Contains(apiErr.Message, "steal") {
		t.Fatalf("message %q", apiErr.Message)
	}
}

func TestCallsSentOnceAfterA5xx(t *testing.T) {
	ctx := context.Background()
	t.Run("image create", func(t *testing.T) {
		f, c := newFakeAPI(t, reply(502, errBody))
		if _, err := c.Images.Create(ctx, ImageCreate{Dockerfile: Ptr("FROM python:3.12-slim")}, nil); !IsInternalServer(err) || len(f.calls) != 1 {
			t.Fatalf("%v after %d sends", err, len(f.calls))
		}
	})
	t.Run("webhook secret rotation", func(t *testing.T) {
		f, c := newFakeAPI(t, reply(502, errBody))
		if _, err := c.Projects.Update(ctx, "prj_0000000000000000000000p1", ProjectUpdate{RotateWebhookSecret: Ptr(true)}); !IsInternalServer(err) || len(f.calls) != 1 {
			t.Fatalf("%v after %d sends", err, len(f.calls))
		}
	})
	t.Run("a project update without rotation is retried", func(t *testing.T) {
		f, c := newFakeAPI(t, reply(502, errBody), reply(200, `{"id":"prj_0000000000000000000000p1","created_at":"2026-01-01T00:00:00Z"}`))
		if _, err := c.Projects.Update(ctx, "prj_0000000000000000000000p1", ProjectUpdate{Name: Ptr("renamed")}); err != nil || len(f.calls) != 2 {
			t.Fatalf("%v after %d sends", err, len(f.calls))
		}
	})
	t.Run("a restart with x-should-retry is retried for an image create", func(t *testing.T) {
		f, c := newFakeAPI(t,
			reply(503, `{"error":{"type":"unavailable","code":"server_restarting","message":"restart"}}`, "X-Should-Retry", "true", "Retry-After", "0"),
			reply(202, `{"id":"img_0000000000000000000000c1","builds":[],"created_at":"2026-01-01T00:00:00Z","name":null}`))
		if _, err := c.Images.Create(ctx, ImageCreate{Dockerfile: Ptr("FROM python:3.12-slim")}, nil); err != nil || len(f.calls) != 2 {
			t.Fatalf("%v after %d sends", err, len(f.calls))
		}
		if f.calls[0].Header.Get("Idempotency-Key") != f.calls[1].Header.Get("Idempotency-Key") {
			t.Fatal("the retry changed the Idempotency-Key")
		}
	})
}

func TestPathParametersAreChecked(t *testing.T) {
	_, c := newFakeAPI(t)
	ctx := context.Background()
	for _, id := range []string{"..", ".", "a/b", "", "mch_\x01", "%2e%2e", strings.Repeat("a", 257), "a b"} {
		if _, err := c.Machines.Get(ctx, id); !errors.Is(err, ErrInvalidParam) {
			t.Errorf("Get(%q): %v", id, err)
		}
	}
	if err := c.Machines.WriteStdin(ctx, "mch_0000000000000000000000a1", "../x", "data", false); !errors.Is(err, ErrInvalidParam) {
		t.Errorf("WriteStdin: %v", err)
	}
	if err := c.ProviderKeys.Delete(ctx, ProviderSlug("../keys")); !errors.Is(err, ErrInvalidParam) {
		t.Errorf("ProviderKeys.Delete: %v", err)
	}
	// The error names the parameter as the method's signature does.
	for name, err := range map[string]error{
		"Set":    func() error { _, err := c.ProviderKeys.Set(ctx, "", ProviderKeyWrite{}); return err }(),
		"Delete": c.ProviderKeys.Delete(ctx, ""),
		"Verify": func() error { _, err := c.ProviderKeys.Verify(ctx, ""); return err }(),
	} {
		if err == nil || !strings.HasPrefix(err.Error(), "meadow: invalid path parameter: provider must be") {
			t.Errorf("ProviderKeys.%s: %v", name, err)
		}
	}
	for _, port := range []int{0, -1, 65536} {
		if _, err := c.Machines.GetPortAccess(ctx, "mch_0000000000000000000000a1", port); !errors.Is(err, ErrInvalidParam) {
			t.Errorf("GetPortAccess(%d): %v", port, err)
		}
	}
	if err := c.Bus.DeleteChannel(ctx, "../chan"); !errors.Is(err, ErrInvalidParam) {
		t.Errorf("Bus.DeleteChannel: %v", err)
	}
	if _, err := c.AgentCredentials.Rename(ctx, AgentClaudeCode, "", AgentCredentialPatch{Name: "work"}); !errors.Is(err, ErrInvalidParam) {
		t.Errorf("AgentCredentials.Rename: %v", err)
	}
	if _, err := c.AgentProfiles.Get(ctx, "../work"); !errors.Is(err, ErrInvalidParam) {
		t.Errorf("AgentProfiles.Get: %v", err)
	}
	if _, err := c.UserAPIKeys.Put(ctx, PersonalAPIKeyProvider("../openai"), "", UserAPIKeyPut{}); !errors.Is(err, ErrInvalidParam) {
		t.Errorf("UserAPIKeys.Put: %v", err)
	}
	if _, err := c.UserAgentLogins.Get(ctx, "../login"); !errors.Is(err, ErrInvalidParam) {
		t.Errorf("UserAgentLogins.Get: %v", err)
	}
	if err := pathIDs("a", "mch_0000000000000000000000a1", "b", "prj.a:b-c_d", "c", strings.Repeat("a", 256)); err != nil {
		t.Fatalf("a valid id was refused: %v", err)
	}
}

func TestBasePathIsKept(t *testing.T) {
	var path atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path.Store(r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixture(t, "machine_running.json"))
	}))
	defer srv.Close()
	for _, base := range []string{srv.URL + "/meadow/", srv.URL + "/meadow"} {
		c, err := NewClient(WithAPIKey(testKey), WithBaseURL(base))
		if err != nil {
			t.Fatal(err)
		}
		if err := getMachine(c); err != nil {
			t.Fatal(err)
		}
		if got := path.Load(); got != "/meadow/v1/machines/mch_0000000000000000000000a1" {
			t.Fatalf("%s: request went to %v", base, got)
		}
	}
}

func streamServer(t *testing.T, write func(w http.ResponseWriter, r *http.Request)) (*Client, *atomic.Bool) {
	t.Helper()
	var cancelled atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		write(w, r)
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
			cancelled.Store(true)
		case <-time.After(5 * time.Second):
		}
	}))
	t.Cleanup(srv.Close)
	c, err := NewClient(WithAPIKey(testKey), WithBaseURL(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	return c, &cancelled
}

func waitTrue(t *testing.T, b *atomic.Bool, what string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !b.Load() {
		if time.Now().After(deadline) {
			t.Fatalf("%s: the server saw no cancellation", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func openStream(t *testing.T, ctx context.Context, c *Client) *ExecStream {
	t.Helper()
	st, err := c.Machines.ExecStream(ctx, "mch_0000000000000000000000a1", ExecRequest{Command: Shell("x")})
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestStreamLimits(t *testing.T) {
	t.Run("a line over 1 MiB", func(t *testing.T) {
		c, cancelled := streamServer(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, "event: stdout\ndata: \""+strings.Repeat("a", maxSSELine+10)+"\"\n\n")
		})
		st := openStream(t, context.Background(), c)
		for st.Next() {
		}
		var streamErr *StreamError
		if !errors.As(st.Err(), &streamErr) || !strings.Contains(streamErr.Message, "1 MiB") {
			t.Fatalf("got %v", st.Err())
		}
		waitTrue(t, cancelled, "long line")
	})
	t.Run("an event over 4 MiB", func(t *testing.T) {
		c, cancelled := streamServer(t, func(w http.ResponseWriter, _ *http.Request) {
			line := "data: " + strings.Repeat("b", 512<<10) + "\n"
			_, _ = io.WriteString(w, "event: stdout\n"+strings.Repeat(line, 10)+"\n")
		})
		st := openStream(t, context.Background(), c)
		for st.Next() {
		}
		var streamErr *StreamError
		if !errors.As(st.Err(), &streamErr) || !strings.Contains(streamErr.Message, "4 MiB") {
			t.Fatalf("got %v", st.Err())
		}
		waitTrue(t, cancelled, "large event")
	})
	t.Run("unknown events are skipped without recursion", func(t *testing.T) {
		c, _ := streamServer(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, strings.Repeat("event: ping\ndata: {}\n\n", 200000)+"event: exit\ndata: {\"exit_code\":0}\n\n")
		})
		st := openStream(t, context.Background(), c)
		defer st.Close()
		var events []string
		for st.Next() {
			events = append(events, st.Event().Event)
		}
		if st.Err() != nil || strings.Join(events, ",") != "exit" {
			t.Fatalf("events %v err %v", events, st.Err())
		}
	})
	t.Run("an error answer reads at most 1 MiB", func(t *testing.T) {
		big := strings.Repeat("z", 3<<20)
		_, c := newFakeAPI(t, reply(500, big))
		_, err := c.Machines.ExecStream(context.Background(), "mch_0000000000000000000000a1", ExecRequest{Command: Shell("x")})
		var apiErr *Error
		if !errors.As(err, &apiErr) || len(apiErr.Body) != maxErrorBody || len([]rune(apiErr.Message)) > maxMessageRune+3 {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("an error event keeps at most 1 MiB of body", func(t *testing.T) {
		pad := strings.Repeat("y", 700<<10)
		body := "event: error\ndata: {\"error\":{\"type\":\"internal\",\"message\":\"short\"},\n"
		for i := range 3 {
			body += fmt.Sprintf("data: \"p%d\":\"%s\",\n", i, pad)
		}
		body += "data: \"end\":1}\n\n"
		_, c := newFakeAPI(t, reply(200, body))
		st := openStream(t, context.Background(), c)
		for st.Next() {
		}
		var streamErr *StreamError
		if !errors.As(st.Err(), &streamErr) || streamErr.Err == nil || len(streamErr.Err.Body) != maxErrorBody {
			t.Fatalf("got %v", st.Err())
		}
	})
}

func TestStreamEndsEarly(t *testing.T) {
	first := func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "event: stdout\ndata: \"one\\n\"\n\n")
	}
	t.Run("Close after the first event", func(t *testing.T) {
		c, cancelled := streamServer(t, first)
		st := openStream(t, context.Background(), c)
		if !st.Next() {
			t.Fatal(st.Err())
		}
		if err := st.Close(); err != nil {
			t.Fatal(err)
		}
		if err := st.Close(); err != nil {
			t.Fatalf("a second Close: %v", err)
		}
		waitTrue(t, cancelled, "Close")
	})
	t.Run("context cancelled while waiting", func(t *testing.T) {
		c, cancelled := streamServer(t, first)
		ctx, cancel := context.WithCancel(context.Background())
		st := openStream(t, ctx, c)
		defer st.Close()
		if !st.Next() {
			t.Fatal(st.Err())
		}
		cancel()
		if st.Next() {
			t.Fatal("Next returned an event after the context ended")
		}
		waitTrue(t, cancelled, "context cancel")
	})
}
