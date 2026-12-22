package meadow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
)

// Made-up secrets of plain words, so no scanner reads them as real ones.
const (
	providerSecret = "provider-value-plain-words"
	registrySecret = "registry-plain-words"
	shortSecret    = "pass-ab"
	cursorValue    = "cursor-plain-words"
	envSecret      = "env-value-plain-words"
	opaqueCause    = "opaque-cause-plain-words"
)

// echoAPI answers every call with a 400 whose message repeats the given
// request values, read by echo from the request.
func echoAPI(t *testing.T, echo func(r *http.Request, body string) string) *Client {
	t.Helper()
	_, c := newFakeAPI(t)
	c.httpClient.Transport = redirectGuard{base: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var raw []byte
		if r.Body != nil {
			raw, _ = io.ReadAll(r.Body)
		}
		msg, _ := json.Marshal("refused: " + echo(r, string(raw)))
		body := `{"error":{"type":"invalid_request","code":"bad_request","message":` + string(msg) + `}}`
		return &http.Response{StatusCode: 400, Header: http.Header{"Content-Type": {"application/json"}},
			Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	c.maxRetries = 0
	return c
}

func TestServerErrorsHideWhatTheRequestSent(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name  string
		echo  func(r *http.Request, body string) string
		call  func(c *Client) error
		hide  []string
		shows string
	}{
		{
			name: "a short project agent login code",
			echo: func(_ *http.Request, body string) string { return body },
			call: func(c *Client) error {
				_, err := c.Projects.SubmitAgentLoginCode(ctx, "prj_0001", "login_0001", SubmitProjectAgentLoginCodeRequest{Code: Ptr(shortSecret)})
				return err
			},
			hide: []string{shortSecret},
		},
		{
			name: "a short user agent login code",
			echo: func(_ *http.Request, body string) string { return body },
			call: func(c *Client) error {
				_, err := c.UserAgentLogins.SubmitCode(ctx, "login_0001", SubmitProjectAgentLoginCodeRequest{Code: Ptr(shortSecret)})
				return err
			},
			hide: []string{shortSecret},
		},
		{
			name: "a short personal API key string",
			echo: func(_ *http.Request, body string) string { return body },
			call: func(c *Client) error {
				var creds UserAPIKeyCredentials
				_ = creds.FromUserAPIKeyString(shortSecret)
				_, err := c.UserAPIKeys.Put(ctx, PersonalAPIKeyProviderAnthropic, "", UserAPIKeyPut{Credentials: &creds})
				return err
			},
			hide: []string{shortSecret},
		},
		{
			name: "a short personal API key object credential",
			echo: func(_ *http.Request, body string) string { return body },
			call: func(c *Client) error {
				var creds UserAPIKeyCredentials
				_ = creds.FromUserAPIKeyObject(UserAPIKeyObject{"api_key": shortSecret})
				_, err := c.UserAPIKeys.Put(ctx, PersonalAPIKeyProviderAzure, "work", UserAPIKeyPut{Credentials: &creds})
				return err
			},
			hide: []string{shortSecret},
		},
		{
			name: "an opaque provider key in the credentials",
			echo: func(_ *http.Request, body string) string { return body },
			call: func(c *Client) error {
				_, err := c.ProviderKeys.Set(ctx, ProviderSlug("modal"), ProviderKeyWrite{Credentials: &map[string]any{"token": providerSecret}})
				return err
			},
			hide: []string{providerSecret},
		},
		{
			name: "a registry password, and a short one under a secret field",
			echo: func(_ *http.Request, body string) string { return body },
			call: func(c *Client) error {
				_, err := c.Images.Create(ctx, ImageCreate{Dockerfile: Ptr("FROM scratch"), Name: Ptr("tiny"),
					RegistryAuth: &RegistryAuth{Password: Ptr(registrySecret)}}, nil)
				return err
			},
			hide:  []string{registrySecret, "FROM scratch"},
			shows: "tiny",
		},
		{
			name: "the password field below 8 characters",
			echo: func(_ *http.Request, body string) string { return body },
			call: func(c *Client) error {
				_, err := c.Machines.Create(ctx, MachineCreate{RegistryAuth: &RegistryAuth{Password: Ptr(shortSecret)}}, nil)
				return err
			},
			hide: []string{shortSecret},
		},
		{
			name: "a header value",
			echo: func(r *http.Request, _ string) string { return "key " + r.Header.Get("Idempotency-Key") },
			call: func(c *Client) error {
				_, err := c.Keys.Create(ctx, KeyCreate{})
				return err
			},
		},
		{
			name: "a query value",
			echo: func(r *http.Request, _ string) string { return "cursor " + r.URL.Query().Get("cursor") },
			call: func(c *Client) error {
				_, err := c.Machines.List(ctx, &ListMachinesParams{Cursor: Ptr(cursorValue)})
				return err
			},
			hide: []string{cursorValue},
		},
	}
	for _, tc := range cases {
		var sentHeader string
		c := echoAPI(t, func(r *http.Request, body string) string {
			sentHeader = r.Header.Get("Idempotency-Key")
			return tc.echo(r, body)
		})
		err := tc.call(c)
		var apiErr *Error
		if !errors.As(err, &apiErr) {
			t.Fatalf("%s: got %T %v", tc.name, err, err)
		}
		hide := tc.hide
		if tc.name == "a header value" {
			hide = []string{sentHeader}
		}
		assertNoLeak(t, tc.name, append(printedForms(err), apiErr.Message), hide...)
		if !strings.Contains(apiErr.Message, redacted) {
			t.Errorf("%s: nothing was redacted: %s", tc.name, apiErr.Message)
		}
		if tc.shows != "" && !strings.Contains(apiErr.Message, tc.shows) {
			t.Errorf("%s: a generic string under 8 characters stays: %s", tc.name, apiErr.Message)
		}
	}
}

func TestStreamErrorHidesWhatTheRequestSent(t *testing.T) {
	sse := "event: error\ndata: {\"type\":\"bad\",\"message\":\"env " + envSecret + " and " + testKey + "\"}\n\n"
	c := bodyClient(t, 200, io.NopCloser(strings.NewReader(sse)))
	st, err := c.Machines.ExecStream(context.Background(), fmtID, ExecRequest{
		Command: Shell("true"), Env: &map[string]string{"TOKEN": envSecret, "MEADOW_API_KEY": testKey},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, v := range st.sent {
		if strings.Contains(v, testKey) {
			t.Fatal("the stream keeps a value that holds the key")
		}
	}
	for st.Next() {
	}
	var streamErr *StreamError
	if !errors.As(st.Err(), &streamErr) || streamErr.Err == nil {
		t.Fatalf("got %v", st.Err())
	}
	forms := append(printedForms(st.Err()), streamErr.Err.Message, fmt.Sprintf("%+v", st), fmt.Sprintf("%#v", *st))
	assertNoLeak(t, "stream error", forms, envSecret, testKey)
}

func TestTransportErrorsHideTheirCause(t *testing.T) {
	cases := map[string]struct {
		err  error
		want string
	}{
		"a lost connection": {fmt.Errorf("proxy: %w", errors.New(opaqueCause)), msgConnectionReset},
		"a failed dial":     {&net.OpError{Op: "dial", Net: "tcp", Err: errors.New(opaqueCause)}, msgConnectionFailed},
	}
	for name, tc := range cases {
		rt := roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, tc.err })
		c, err := NewClient(WithAPIKey(testKey), WithHTTPClient(&http.Client{Transport: rt}), WithMaxRetries(0))
		if err != nil {
			t.Fatal(err)
		}
		err = getMachine(c)
		var connErr *ConnectionError
		if !errors.As(err, &connErr) || err.Error() != tc.want {
			t.Fatalf("%s: got %T %q", name, err, err)
		}
		assertNoLeak(t, name, printedForms(err), opaqueCause)
		if !strings.Contains(connErr.Err.Error(), opaqueCause) {
			t.Fatalf("%s: the cause must stay reachable through Err and Unwrap", name)
		}
	}
	timeout := newTimeoutError(errors.New(opaqueCause))
	assertNoLeak(t, "a timeout", printedForms(timeout), opaqueCause)
	if timeout.Error() != msgTimedOut {
		t.Fatalf("a timeout prints %q", timeout.Error())
	}
}

// closingBody reads from r, then fails with readErr when it is set, and
// fails its Close with closeErr.
type closingBody struct {
	r        io.Reader
	readErr  error
	closeErr error
}

func (b *closingBody) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	if errors.Is(err, io.EOF) && b.readErr != nil {
		return n, b.readErr
	}
	return n, err
}

func (b *closingBody) Close() error { return b.closeErr }

func TestCloseErrorsAreTranslated(t *testing.T) {
	ctx := context.Background()
	closeCause := errors.New("close failed: Bearer " + testKey)
	readCause := errors.New("read failed: Bearer " + testKey)

	c := bodyClient(t, 200, &closingBody{r: strings.NewReader("file"), closeErr: closeCause})
	r, err := c.Machines.DownloadFile(ctx, fmtID, "/tmp/f")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(r); err != nil {
		t.Fatal(err)
	}
	err = r.Close()
	var connErr *ConnectionError
	if !errors.As(err, &connErr) || err.Error() != msgCloseFailed || !errors.Is(err, closeCause) {
		t.Fatalf("a failed close: %T %v", err, err)
	}
	assertNoLeak(t, "a failed close", printedForms(err), testKey)

	c = bodyClient(t, 200, &closingBody{r: strings.NewReader("file"), readErr: readCause, closeErr: closeCause})
	r, err = c.Machines.DownloadFile(ctx, fmtID, "/tmp/f")
	if err != nil {
		t.Fatal(err)
	}
	_, readErr := io.ReadAll(r)
	closeErr := r.Close()
	if readErr == nil || !errors.Is(closeErr, readErr) || closeErr.Error() != msgConnectionReset {
		t.Fatalf("a close after a read error returns the read error: read %v, close %v", readErr, closeErr)
	}
	assertNoLeak(t, "a close after a read error", printedForms(closeErr), testKey)

	c = bodyClient(t, 200, &closingBody{r: strings.NewReader("file"), readErr: readCause})
	r, _ = c.Machines.DownloadFile(ctx, fmtID, "/tmp/f")
	_, _ = io.ReadAll(r)
	if err := r.Close(); err != nil {
		t.Fatalf("a close that works returns nil, even after a read error: %v", err)
	}

	stream := "event: exit\ndata: {\"exit_code\":0}\n\n"
	c = bodyClient(t, 200, &closingBody{r: strings.NewReader(stream), closeErr: closeCause})
	st, err := c.Machines.ExecStream(ctx, fmtID, ExecRequest{Command: Shell("true")})
	if err != nil {
		t.Fatal(err)
	}
	for st.Next() {
	}
	err = st.Close()
	if !errors.As(err, &connErr) || err.Error() != msgCloseFailed {
		t.Fatalf("a stream's failed close: %T %v", err, err)
	}
	assertNoLeak(t, "a stream's failed close", printedForms(err), testKey)

	c = bodyClient(t, 200, &closingBody{r: strings.NewReader("event: stdout\ndata: \"x\"\n\n"), readErr: readCause, closeErr: closeCause})
	st, err = c.Machines.ExecStream(ctx, fmtID, ExecRequest{Command: Shell("true")})
	if err != nil {
		t.Fatal(err)
	}
	for st.Next() {
	}
	primary := st.Err()
	if err := st.Close(); primary == nil || !errors.Is(err, primary) {
		t.Fatalf("a stream's close after a read error returns that error: %v, %v", primary, err)
	}
	assertNoLeak(t, "a stream's close after a read error", printedForms(primary), testKey)
}
