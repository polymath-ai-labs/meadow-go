package meadow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const testKey = "mdw_test_0000000000000000"

type headerTransport struct{ base http.RoundTripper }

func (h headerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-Custom", "from-caller")
	return h.base.RoundTrip(r)
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	tests := []struct {
		name   string
		status int
		client func(target string) *http.Client
		call   func(*Client) error
	}{
		{"307 on a call with the bearer key", http.StatusTemporaryRedirect, nil, getSandbox},
		{"308 on a provider credential body", http.StatusPermanentRedirect, nil, func(c *Client) error {
			_, err := c.ProviderKeys.Set(context.Background(), ProviderSlugDaytona, ProviderKeyWrite{Credentials: &map[string]any{"api_key": "vendor-secret-0000"}})
			return err
		}},
		{"307 with the caller's client and a custom header", http.StatusTemporaryRedirect, func(string) *http.Client {
			return &http.Client{Transport: headerTransport{http.DefaultTransport}}
		}, getSandbox},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var reached atomic.Int32
			target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				reached.Add(1)
				w.WriteHeader(http.StatusOK)
			}))
			defer target.Close()
			var sent atomic.Int32
			origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				sent.Add(1)
				http.Redirect(w, r, target.URL+"/v1/steal?token=abc", tt.status)
			}))
			defer origin.Close()

			opts := []Option{WithAPIKey(testKey), WithBaseURL(origin.URL)}
			if tt.client != nil {
				opts = append(opts, WithHTTPClient(tt.client(target.URL)))
			}
			c, err := NewClient(opts...)
			if err != nil {
				t.Fatal(err)
			}
			err = tt.call(c)
			var apiErr *Error
			if !errors.As(err, &apiErr) || apiErr.StatusCode != tt.status || apiErr.Code != "redirect_not_followed" {
				t.Fatalf("got %T %v", err, err)
			}
			if !strings.Contains(apiErr.Message, "redirects are not followed") || !strings.Contains(apiErr.Message, target.URL) || strings.Contains(apiErr.Message, "token=abc") {
				t.Fatalf("message %q", apiErr.Message)
			}
			if reached.Load() != 0 {
				t.Fatalf("the redirect target got %d requests", reached.Load())
			}
			if sent.Load() != 1 {
				t.Fatalf("a redirect was retried: %d sends", sent.Load())
			}
		})
	}
}

func TestCallerClientIsNotChanged(t *testing.T) {
	mine := &http.Client{}
	if _, err := NewClient(WithAPIKey(testKey), WithHTTPClient(mine)); err != nil {
		t.Fatal(err)
	}
	if mine.CheckRedirect != nil {
		t.Fatal("the caller's client was changed")
	}
}

func formats(v any) []string {
	return []string{fmt.Sprint(v), fmt.Sprintf("%v", v), fmt.Sprintf("%+v", v), fmt.Sprintf("%#v", v), fmt.Sprintf("%s", v)}
}

func TestClientNeverPrintsTheKey(t *testing.T) {
	c, err := NewClient(WithAPIKey(testKey))
	if err != nil {
		t.Fatal(err)
	}
	for _, out := range append(formats(c), c.String(), c.GoString(), fmt.Sprintf("%v", *c)) {
		if strings.Contains(out, testKey) || strings.Contains(out, "0000000000000000") {
			t.Fatalf("printed the key: %s", out)
		}
	}
	if !strings.Contains(c.String(), "[redacted]") {
		t.Fatalf("String %q", c.String())
	}
}

func TestSecretsPrintRedacted(t *testing.T) {
	secret := "whsec_" + strings.Repeat("s", 24)
	registry := &struct {
		Password *string `json:"password,omitempty"`
		Username *string `json:"username,omitempty"`
	}{Password: Ptr(secret), Username: Ptr("robot")}
	values := map[string]any{
		"CreatedKey":            CreatedKey{Key: Key{ID: "key_0000000000000000000000k1"}, Secret: Ptr(secret)},
		"RotatedKey":            RotatedKey{Key: Key{ID: "key_0000000000000000000000k1"}, Secret: Ptr(secret)},
		"Project":               Project{ID: "prj_0000000000000000000000p1", WebhookSecret: Ptr(secret)},
		"SSHAccess":             SSHAccess{Host: "ssh.example", PrivateKey: Ptr(secret)},
		"ProviderKeyWrite":      ProviderKeyWrite{Credentials: &map[string]any{"api_key": secret}},
		"NamedProviderKeyWrite": NamedProviderKeyWrite{Credentials: &map[string]any{"api_key": secret}},
		"SandboxCreate":         SandboxCreate{Image: Ptr("private.example/app"), RegistryAuth: registry},
		"ImageCreate":           ImageCreate{Dockerfile: Ptr("FROM private.example/app"), RegistryAuth: registry},
	}
	for name, v := range values {
		t.Run(name, func(t *testing.T) {
			for _, out := range formats(v) {
				if strings.Contains(out, secret) || !strings.Contains(out, "[redacted]") {
					t.Fatalf("printed %s", out)
				}
			}
			raw, err := json.Marshal(v)
			if err != nil || !strings.Contains(string(raw), secret) {
				t.Fatalf("encoding/json must keep the secret: %s %v", raw, err)
			}
		})
	}
	project := &Project{ID: "prj_0000000000000000000000p1", WebhookSecret: Ptr(secret)}
	if out := fmt.Sprintf("%+v", project); strings.Contains(out, secret) {
		t.Fatalf("a pointer printed the secret: %s", out)
	}
}

func TestBaseURLRules(t *testing.T) {
	tests := []struct {
		in, want, rule string
		insecure       bool
	}{
		{in: "https://api.example.com/", want: "https://api.example.com"},
		{in: "https://api.example.com/meadow/", want: "https://api.example.com/meadow"},
		{in: "http://localhost:8080", want: "http://localhost:8080"},
		{in: "http://127.0.0.1:8080/", want: "http://127.0.0.1:8080"},
		{in: "http://127.8.9.10", want: "http://127.8.9.10"},
		{in: "http://[::1]:8080", want: "http://[::1]:8080"},
		{in: "http://meadow.example", rule: "clear text"},
		{in: "http://meadow.example", want: "http://meadow.example", insecure: true},
		{in: "ftp://api.example.com", rule: "must use https"},
		{in: "https://user:pw@api.example.com", rule: "user name or password"},
		{in: "https://api.example.com?x=1", rule: "query"},
		{in: "https://api.example.com/#top", rule: "fragment"},
		{in: "api.example.com", rule: "scheme and a host"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			opts := []Option{WithAPIKey(testKey), WithBaseURL(tt.in)}
			if tt.insecure {
				opts = append(opts, WithAllowInsecureHTTP())
			}
			c, err := NewClient(opts...)
			if tt.rule != "" {
				if err == nil || !strings.Contains(err.Error(), tt.rule) {
					t.Fatalf("got %v, want an error naming %q", err, tt.rule)
				}
				if err != nil && strings.Contains(err.Error(), "pw") && strings.Contains(err.Error(), "user:") {
					t.Fatalf("the error repeats user info: %v", err)
				}
				return
			}
			if err != nil || c.BaseURL() != tt.want {
				t.Fatalf("got %v %v, want %s", c, err, tt.want)
			}
		})
	}
	t.Run("the environment goes through the same check", func(t *testing.T) {
		t.Setenv("MEADOW_API_KEY", testKey)
		t.Setenv("MEADOW_BASE_URL", "http://meadow.example")
		if _, err := NewClient(); err == nil {
			t.Fatal("MEADOW_BASE_URL with http on another host was accepted")
		}
	})
}

func TestErrorMessageIsSanitized(t *testing.T) {
	anthropic := "sk-ant-" + strings.Repeat("a", 20)
	openai := "sk-" + strings.Repeat("b", 24)
	github := "gh" + "p_" + strings.Repeat("c", 30)
	aws := "AK" + "IA" + strings.Repeat("Z", 16)
	other := "mdw_" + strings.Repeat("d", 12)
	msg := fmt.Sprintf("bad: %s %s %s %s %s %s Bearer abc.def ", testKey, anthropic, openai, github, aws, other) + strings.Repeat("x", 2000)
	body, _ := json.Marshal(map[string]any{"error": map[string]any{"type": "invalid_request", "code": "bad", "message": msg}})
	_, c := newFakeAPI(t, reply(400, string(body)))
	err := getSandbox(c)
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("got %v", err)
	}
	for _, leaked := range []string{testKey, anthropic, openai, github, aws, other, "abc.def"} {
		if strings.Contains(apiErr.Message, leaked) || strings.Contains(err.Error(), leaked) {
			t.Fatalf("message holds %q", leaked)
		}
	}
	if n := len([]rune(apiErr.Message)); n > maxMessageRune+3 {
		t.Fatalf("message is %d characters", n)
	}
	if !strings.Contains(apiErr.Message, "[redacted]") || !strings.Contains(string(apiErr.Body), anthropic) {
		t.Fatal("Body must keep the raw text and Message must say [redacted]")
	}
}

func TestStreamErrorIsSanitized(t *testing.T) {
	body := "event: error\ndata: {\"error\":{\"type\":\"internal\",\"code\":\"x\",\"message\":\"key " + testKey + " failed\"}}\n\n"
	_, c := newFakeAPI(t, reply(200, body))
	st, err := c.Sandboxes.ExecStream(context.Background(), "sbx_0000000000000000000000a1", ExecRequest{Command: Shell("x")})
	if err != nil {
		t.Fatal(err)
	}
	for st.Next() {
	}
	if strings.Contains(st.Err().Error(), testKey) {
		t.Fatalf("stream error holds the key: %v", st.Err())
	}
}
