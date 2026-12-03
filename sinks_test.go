package meadow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func printedForms(v any) []string {
	raw, err := json.Marshal(v)
	out := []string{fmt.Sprint(v), fmt.Sprintf("%v", v), fmt.Sprintf("%+v", v), fmt.Sprintf("%#v", v), fmt.Sprintf("%s", v), string(raw)}
	if err != nil {
		out = append(out, "marshal error: "+err.Error())
	}
	return out
}

func assertNoLeak(t *testing.T, what string, forms []string, leaks ...string) {
	t.Helper()
	for _, out := range forms {
		for _, leak := range leaks {
			if strings.Contains(out, leak) {
				t.Fatalf("%s printed %q: %s", what, leak, out)
			}
		}
	}
}

func TestEveryErrorTypePrintsAndMarshalsSafely(t *testing.T) {
	cause := &net.OpError{Op: "read", Net: "tcp", Err: errors.New("header Authorization: Bearer " + testKey)}
	attempts := `[{"provider":"modal ` + testKey + `","outcome":"error ` + testKey + `","reason":"refused ` + testKey + `","detail":"Bearer ` + testKey + `"}]`
	body := `{"error":{"type":"all_providers_failed","message":"failed","attempts":` + attempts + `},"raw":"raw-body-0000"}`
	_, c := newFakeAPI(t, reply(502, body))
	c.maxRetries = 0
	err := getSandbox(c)
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("got %v", err)
	}
	a := apiErr.Attempts[0]
	if strings.Contains(string(a.Provider)+string(a.Outcome)+string(*a.Reason)+*a.Detail, testKey) {
		t.Fatalf("an attempt kept the key: %+v", a)
	}
	unsanitized := Error{StatusCode: 502, Attempts: []Attempt{{Provider: ProviderSlug("p " + testKey), Outcome: "o", Detail: Ptr(testKey)}}, Body: []byte("raw-body-0000")}
	values := map[string]any{
		"Error":                 apiErr,
		"Error value":           *apiErr,
		"Error built":           unsanitized,
		"ConnectionError":       newConnectionError(cause),
		"ConnectionError value": *newConnectionError(cause),
		"TimeoutError":          newTimeoutError(cause),
		"TimeoutError value":    *newTimeoutError(cause),
		"StreamError":           &StreamError{Message: "the stream ended", Err: apiErr},
		"StreamError value":     StreamError{Message: "the stream ended", Err: apiErr},
	}
	for name, v := range values {
		assertNoLeak(t, name, printedForms(v), testKey, "raw-body-0000", "Bearer mdw")
	}
}

type failingBody struct{ sent bool }

func (b *failingBody) Read(p []byte) (int, error) {
	if !b.sent {
		b.sent = true
		return copy(p, "part"), nil
	}
	return 0, fmt.Errorf("proxy: %w", errors.New("header Authorization: Bearer "+testKey))
}

func (b *failingBody) Close() error { return nil }

func bodyClient(t *testing.T, status int, body io.ReadCloser, opts ...Option) *Client {
	t.Helper()
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: body, Request: r}, nil
	})
	c, err := NewClient(append([]Option{WithAPIKey(testKey), WithHTTPClient(&http.Client{Transport: rt}), WithMaxRetries(0)}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestDownloadReadErrorsAreTranslated(t *testing.T) {
	c := bodyClient(t, 200, &failingBody{})
	r, err := c.Sandboxes.DownloadFile(context.Background(), "sbx_0000000000000000000000a1", "/tmp/f")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	_, err = io.ReadAll(r)
	var connErr *ConnectionError
	if !errors.As(err, &connErr) {
		t.Fatalf("got %T %v", err, err)
	}
	assertNoLeak(t, "download error", printedForms(err), testKey, "Bearer mdw")
	if !strings.Contains(fmt.Sprint(errors.Unwrap(err)), testKey) {
		t.Fatal("the raw cause must stay reachable through Unwrap")
	}
}

func TestVoidResponsesDrainWithinLimits(t *testing.T) {
	ctx := context.Background()
	t.Run("a read error is returned", func(t *testing.T) {
		c := bodyClient(t, 200, &failingBody{})
		var connErr *ConnectionError
		if err := c.Keys.Revoke(ctx, "key_0000000000000000000000k1"); !errors.As(err, &connErr) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("a body over the limit is returned", func(t *testing.T) {
		c := bodyClient(t, 200, io.NopCloser(strings.NewReader(strings.Repeat("z", 4096))), WithMaxResponseBytes(1024))
		if err := c.Keys.Revoke(ctx, "key_0000000000000000000000k1"); !errors.Is(err, ErrResponseTooLarge) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("a slow body past the deadline is a timeout", func(t *testing.T) {
		c := limitClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			for range 40 {
				select {
				case <-r.Context().Done():
					return
				case <-time.After(25 * time.Millisecond):
				}
				_, _ = io.WriteString(w, " ")
				w.(http.Flusher).Flush()
			}
		}, WithTimeout(200*time.Millisecond))
		var timeoutErr *TimeoutError
		if err := c.Keys.Revoke(ctx, "key_0000000000000000000000k1"); !errors.As(err, &timeoutErr) {
			t.Fatalf("got %T %v", err, err)
		}
	})
	t.Run("an empty 204 is a success", func(t *testing.T) {
		c := bodyClient(t, 204, io.NopCloser(strings.NewReader("")))
		if err := c.Keys.Revoke(ctx, "key_0000000000000000000000k1"); err != nil {
			t.Fatal(err)
		}
	})
}

func TestClientPrintsOnlyTheOrigin(t *testing.T) {
	token := "mdw_" + strings.Repeat("0", 20)
	c, err := NewClient(WithAPIKey(testKey), WithBaseURL("https://gateway.example:8443/"+token+"/meadow/"))
	if err != nil {
		t.Fatal(err)
	}
	forms := append(printedForms(c), printedForms(*c)...)
	assertNoLeak(t, "client", forms, token, "/meadow", testKey)
	if !strings.Contains(c.String(), "https://gateway.example:8443") {
		t.Fatalf("String %q", c.String())
	}
	if c.BaseURL() != "https://gateway.example:8443/"+token+"/meadow" {
		t.Fatal("BaseURL is the raw accessor and keeps the path")
	}
}

func TestErrorsNeverEchoIDs(t *testing.T) {
	_, c := newFakeAPI(t)
	id := "mdw_" + strings.Repeat("1", 20) + "/x"
	_, err := c.Sandboxes.GetExec(context.Background(), "sbx_0000000000000000000000a1", id, nil)
	if !errors.Is(err, ErrInvalidParam) || strings.Contains(err.Error(), id) || strings.Contains(err.Error(), "1111") || !strings.Contains(err.Error(), "execID") {
		t.Fatalf("got %v", err)
	}
	failed := strings.Replace(string(fixture(t, "sandbox_running.json")), `"status":"running"`, `"status":"failed"`, 1)
	_, c = newFakeAPI(t, reply(200, failed))
	// A failed sandbox is named by the id the server sent, sanitized, so the
	// caller can find it; the id the caller passed is not echoed.
	_, err = c.Sandboxes.WaitRunning(context.Background(), "sbx_0000000000000000000000a1", nil)
	var sandboxFailed *SandboxFailedError
	if !errors.As(err, &sandboxFailed) || !strings.HasPrefix(err.Error(), "meadow: sandbox ") || !strings.Contains(err.Error(), " failed") {
		t.Fatalf("got %v", err)
	}
}

func TestSizeOptionsRejectOverflow(t *testing.T) {
	for _, n := range []int64{math.MaxInt64, MaxDownloadBytesLimit + 1, 0, -1} {
		if _, err := NewClient(WithAPIKey(testKey), WithMaxDownloadBytes(n)); err == nil {
			t.Errorf("WithMaxDownloadBytes(%d) was accepted", n)
		}
	}
	for _, n := range []int64{math.MaxInt64, MaxResponseBytesLimit + 1, 0, -1} {
		if _, err := NewClient(WithAPIKey(testKey), WithMaxResponseBytes(n)); err == nil {
			t.Errorf("WithMaxResponseBytes(%d) was accepted", n)
		}
	}
	c := bodyClient(t, 200, io.NopCloser(strings.NewReader("file content")), WithMaxDownloadBytes(MaxDownloadBytesLimit))
	r, err := c.Sandboxes.DownloadFile(context.Background(), "sbx_0000000000000000000000a1", "/tmp/f")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(r); err != nil || string(got) != "file content" {
		t.Fatalf("download at the largest limit: %q %v", got, err)
	}
	streamed := newLimitedBody(io.NopCloser(strings.NewReader("abc")), math.MaxInt64, "download")
	if got, err := io.ReadAll(streamed); err != nil || string(got) != "abc" {
		t.Fatalf("a MaxInt64 limit on a streamed body: %q %v", got, err)
	}
	if _, err := readBounded(strings.NewReader("abc"), math.MaxInt64); !errors.Is(err, ErrResponseTooLarge) {
		t.Fatalf("readBounded with MaxInt64: %v", err)
	}
}
