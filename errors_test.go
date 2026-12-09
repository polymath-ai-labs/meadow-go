package meadow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
)

func TestDereferencedErrorPrintsSafely(t *testing.T) {
	detail := "provider said Authorization: Bearer " + testKey
	body := `{"error":{"type":"all_providers_failed","code":"x","message":"failed","attempts":[{"provider":"modal","outcome":"error","detail":"` + detail + `"}]},"raw":"raw-body-0000"}`
	_, c := newFakeAPI(t, reply(502, body, "X-Raw", "raw-header-0000"))
	c.maxRetries = 0
	err := getMachine(c)
	var apiErr *Error
	if !errors.As(err, &apiErr) || len(apiErr.Attempts) != 1 {
		t.Fatalf("got %v", err)
	}
	raw, jerr := json.Marshal(apiErr)
	rawValue, jerr2 := json.Marshal(*apiErr)
	if jerr != nil || jerr2 != nil {
		t.Fatal(jerr, jerr2)
	}
	outs := []string{
		fmt.Sprintf("%v", *apiErr), fmt.Sprintf("%+v", *apiErr), fmt.Sprintf("%#v", *apiErr), fmt.Sprintf("%s", *apiErr),
		fmt.Sprintf("%+v", apiErr), fmt.Sprintf("%#v", apiErr), apiErr.String(), apiErr.GoString(),
		string(raw), string(rawValue),
	}
	for _, out := range outs {
		for _, leak := range []string{"raw-body-0000", "raw-header-0000", testKey} {
			if strings.Contains(out, leak) {
				t.Fatalf("printed %q: %s", leak, out)
			}
		}
	}
	if !strings.Contains(string(raw), `"attempts"`) || !strings.Contains(string(raw), "[redacted]") {
		t.Fatalf("the JSON should keep the sanitized attempts: %s", raw)
	}
	if !strings.Contains(string(apiErr.Body), "raw-body-0000") || apiErr.Header.Get("X-Raw") != "raw-header-0000" {
		t.Fatal("the raw fields must stay readable")
	}
}

type nestedTransportError struct{ inner error }

func (e nestedTransportError) Error() string { return "proxy failed: " + e.inner.Error() }
func (e nestedTransportError) Unwrap() error { return e.inner }

var errSentinel = errors.New("header Authorization: Bearer " + testKey)

func TestTransportErrorsPrintSafely(t *testing.T) {
	leaky := roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, nestedTransportError{fmt.Errorf("upstream: %w", errSentinel)}
	})
	c, err := NewClient(WithAPIKey(testKey), WithHTTPClient(&http.Client{Transport: leaky}), WithMaxRetries(0))
	if err != nil {
		t.Fatal(err)
	}
	err = getMachine(c)
	var connErr *ConnectionError
	if !errors.As(err, &connErr) || !errors.Is(err, errSentinel) {
		t.Fatalf("errors.As and errors.Is must still work: %v", err)
	}
	outs := []string{err.Error(), fmt.Sprint(err), fmt.Sprintf("%v", err), fmt.Sprintf("%+v", err), fmt.Sprintf("%#v", err),
		fmt.Sprintf("%+v", *connErr), fmt.Sprintf("%#v", *connErr), fmt.Sprintf("%s", err)}
	for _, out := range outs {
		if strings.Contains(out, testKey) || strings.Contains(out, "Bearer mdw") {
			t.Fatalf("printed the credential: %s", out)
		}
	}
	if err.Error() != msgConnectionReset {
		t.Fatalf("a transport error prints its fixed message only: %s", err.Error())
	}
}

func TestTimeoutErrorPrintsSafely(t *testing.T) {
	inner := &net.OpError{Op: "read", Net: "tcp", Err: errors.New("Bearer " + testKey)}
	e := newTimeoutError(inner)
	for _, out := range []string{e.Error(), fmt.Sprintf("%+v", e), fmt.Sprintf("%#v", *e)} {
		if strings.Contains(out, testKey) {
			t.Fatalf("printed the key: %s", out)
		}
	}
}

func TestRedirectLocations(t *testing.T) {
	cases := map[string]string{
		"a token-shaped host":    "https://mdw_0000000000000000.example/x",
		"the client key as host": "https://" + testKey + ".example/x",
		"javascript":             "javascript:alert(1)",
		"ftp":                    "ftp://files.example/x",
		"malformed IPv6":         "http://[::1",
		"empty":                  "",
	}
	for name, loc := range cases {
		t.Run(name, func(t *testing.T) {
			f, c := newFakeAPI(t, func(w http.ResponseWriter) {
				if loc != "" {
					w.Header()["Location"] = []string{loc}
				}
				w.WriteHeader(http.StatusTemporaryRedirect)
			})
			err := getMachine(c)
			var apiErr *Error
			if !errors.As(err, &apiErr) || apiErr.Code != "redirect_not_followed" || len(f.calls) != 1 {
				t.Fatalf("got %v after %d sends", err, len(f.calls))
			}
			msg := apiErr.Message
			if strings.Contains(msg, "mdw_") || strings.Contains(msg, "alert") || strings.Contains(msg, "files.example") || strings.Contains(msg, "[::1") {
				t.Fatalf("message %q", msg)
			}
			switch name {
			case "a token-shaped host", "the client key as host":
				if !strings.Contains(msg, "[redacted]") {
					t.Fatalf("message %q", msg)
				}
			default:
				if !strings.Contains(msg, "an unreadable location") {
					t.Fatalf("message %q", msg)
				}
			}
			if len([]rune(msg)) > maxMessageRune+3 {
				t.Fatalf("message is %d characters", len([]rune(msg)))
			}
		})
	}
}

func TestBaseURLErrorsDoNotEchoTheInput(t *testing.T) {
	secret := "whsec_" + strings.Repeat("q", 20)
	for name, base := range map[string]string{
		"user info": "https://user:" + secret + "@api.example.com",
		"query":     "https://api.example.com/?token=" + secret,
		"fragment":  "https://api.example.com/#" + secret,
		"http":      "http://" + secret + ".example",
		"unparsed":  "https://api.example.com/%zz" + secret,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := NewClient(WithAPIKey(testKey), WithBaseURL(base))
			if err == nil {
				t.Fatal("accepted")
			}
			for _, out := range []string{err.Error(), fmt.Sprintf("%+v", err), fmt.Sprintf("%#v", err)} {
				if strings.Contains(out, secret) || strings.Contains(out, "api.example.com") {
					t.Fatalf("echoed the input: %s", out)
				}
			}
		})
	}
}

func TestExitEventNeedsAnExitCode(t *testing.T) {
	for name, data := range map[string]string{
		"missing":       `{"timed_out":false}`,
		"null":          `{"exit_code":null}`,
		"a string":      `{"exit_code":"2"}`,
		"a fraction":    `{"exit_code":2.5}`,
		"an exponent":   `{"exit_code":1e2}`,
		"negative":      `{"exit_code":-1}`,
		"above 255":     `{"exit_code":256}`,
		"empty object":  `{}`,
		"null data":     `null`,
		"an array":      `[0]`,
		"bad timed_out": `{"exit_code":0,"timed_out":"yes"}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, c := newFakeAPI(t, reply(200, "event: stdout\ndata: \"x\"\n\nevent: exit\ndata: "+data+"\n\n"))
			st, err := c.Machines.ExecStream(context.Background(), "mch_0000000000000000000000a1", ExecRequest{Command: Shell("x")})
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			var types []string
			for st.Next() {
				types = append(types, st.Event().Event)
			}
			var streamErr *StreamError
			if !errors.As(st.Err(), &streamErr) || strings.Join(types, ",") != "stdout" {
				t.Fatalf("events %v err %v", types, st.Err())
			}
		})
	}
	for _, data := range []string{`{"exit_code":0}`, `{"exit_code":255,"timed_out":true}`, `{"exit_code":143,"timed_out":true}`} {
		_, c := newFakeAPI(t, reply(200, "event: exit\ndata: "+data+"\n\n"))
		st, err := c.Machines.ExecStream(context.Background(), "mch_0000000000000000000000a1", ExecRequest{Command: Shell("x")})
		if err != nil {
			t.Fatal(err)
		}
		if !st.Next() || st.Event().Event != "exit" || st.Err() != nil {
			t.Fatalf("%s: %v", data, st.Err())
		}
		_ = st.Close()
	}
}

// TestErrorTextFormat pins the error text every Meadow SDK prints for a
// status error: status, error code, message, request id. The same four cases
// are in the Python and Node SDKs' tests. Message is the server's text alone
// in every SDK; Error() is the whole text.
func TestErrorTextFormat(t *testing.T) {
	cases := []struct {
		status  int
		body    string
		header  string
		message string
		want    string
	}{
		{404, `{"error":{"type":"not_found","code":"machine_not_found","message":"no such machine"},"request_id":"req_123"}`, "",
			"no such machine", "404 machine_not_found: no such machine (request_id: req_123)"},
		{409, `{"error":{"type":"conflict","message":"machine is not running"}}`, "req_9",
			"machine is not running", "409: machine is not running (request_id: req_9)"},
		{500, `{"error":{"type":"api_error","code":"internal_error","message":"boom"}}`, "",
			"boom", "500 internal_error: boom"},
		{502, `{"error":{"type":"api_error"}}`, "",
			"", "502: (no message)"},
	}
	for _, tc := range cases {
		var headers []string
		if tc.header != "" {
			headers = []string{"X-Request-Id", tc.header}
		}
		_, c := newFakeAPI(t, reply(tc.status, tc.body, headers...))
		c.maxRetries = 0
		err := getMachine(c)
		var apiErr *Error
		if !errors.As(err, &apiErr) {
			t.Fatalf("%d: got %v", tc.status, err)
		}
		if got := apiErr.Error(); got != tc.want {
			t.Errorf("%d: got %q, want %q", tc.status, got, tc.want)
		}
		if apiErr.Message != tc.message {
			t.Errorf("%d: Message %q, want %q", tc.status, apiErr.Message, tc.message)
		}
	}
}
