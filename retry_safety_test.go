package meadow

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type onceCall struct {
	name string
	call func(c *Client) error
}

func onceCalls() []onceCall {
	ctx := context.Background()
	return []onceCall{
		{"machine lifetime extension", func(c *Client) error {
			_, err := c.Machines.Update(ctx, "mch_0001", MachineUpdate{ExtendBySeconds: Ptr(60)})
			return err
		}},
		{"agent credential rename", func(c *Client) error {
			_, err := c.AgentCredentials.Rename(ctx, AgentClaudeCode, "old", AgentCredentialPatch{Name: "new"})
			return err
		}},
		{"agent profile create", func(c *Client) error {
			_, err := c.AgentProfiles.Create(ctx, AgentProfileCreate{Name: "work", Harnesses: map[string]AgentHarnessConfig{"codex": {AuthMode: AgentAuthModeProjectRelay}}})
			return err
		}},
		{"agent profile rename", func(c *Client) error {
			_, err := c.AgentProfiles.Update(ctx, "work", AgentProfilePatch{Name: Ptr("renamed")})
			return err
		}},
		{"personal API key create_only", func(c *Client) error {
			var creds UserAPIKeyCredentials
			_ = creds.FromUserAPIKeyString("sk-test-0000")
			_, err := c.UserAPIKeys.Put(ctx, PersonalAPIKeyProviderAnthropic, "", UserAPIKeyPut{Credentials: &creds, CreateOnly: Ptr(true)})
			return err
		}},
		{"image create", func(c *Client) error {
			_, err := c.Images.Create(ctx, ImageCreate{Dockerfile: Ptr("FROM python:3.12-slim")}, nil)
			return err
		}},
		{"webhook secret rotation", func(c *Client) error {
			_, err := c.Projects.Update(ctx, "prj_0000000000000000000000p1", ProjectUpdate{RotateWebhookSecret: Ptr(true)})
			return err
		}},
	}
}

func TestSentOnceAfterAConnectionLoss(t *testing.T) {
	for _, tc := range onceCalls() {
		t.Run(tc.name, func(t *testing.T) {
			var sends atomic.Int32
			lost := roundTripFunc(func(*http.Request) (*http.Response, error) {
				sends.Add(1)
				return nil, &net.OpError{Op: "read", Net: "tcp", Err: errors.New("connection reset by peer")}
			})
			c, err := NewClient(WithAPIKey(testKey), WithHTTPClient(&http.Client{Transport: lost}))
			if err != nil {
				t.Fatal(err)
			}
			c.baseDelay = time.Millisecond
			var connErr *ConnectionError
			if err := tc.call(c); !errors.As(err, &connErr) || sends.Load() != 1 {
				t.Fatalf("%v after %d sends", err, sends.Load())
			}
		})
	}
}

func TestSentOnceAfterATimeout(t *testing.T) {
	for _, tc := range onceCalls() {
		t.Run(tc.name, func(t *testing.T) {
			var sends atomic.Int32
			slow := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				sends.Add(1)
				<-r.Context().Done()
				return nil, r.Context().Err()
			})
			c, err := NewClient(WithAPIKey(testKey), WithHTTPClient(&http.Client{Transport: slow}), WithTimeout(30*time.Millisecond))
			if err != nil {
				t.Fatal(err)
			}
			c.baseDelay = time.Millisecond
			var timeoutErr *TimeoutError
			if err := tc.call(c); !errors.As(err, &timeoutErr) || sends.Load() != 1 {
				t.Fatalf("%v after %d sends", err, sends.Load())
			}
		})
	}
}

func TestRetriedOnA429(t *testing.T) {
	for _, tc := range onceCalls() {
		t.Run(tc.name, func(t *testing.T) {
			var sends atomic.Int32
			rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				n := sends.Add(1)
				resp := &http.Response{Header: http.Header{"Content-Type": {"application/json"}}, Request: r}
				if n == 1 {
					resp.StatusCode = http.StatusTooManyRequests
					resp.Header.Set("Retry-After", "0")
					resp.Body = io.NopCloser(strings.NewReader(`{"error":{"type":"rate_limited","message":"slow"}}`))
					return resp, nil
				}
				resp.StatusCode = http.StatusOK
				resp.Body = io.NopCloser(strings.NewReader(`{"id":"x0000","created_at":"2026-01-01T00:00:00Z","builds":[]}`))
				return resp, nil
			})
			c, err := NewClient(WithAPIKey(testKey), WithHTTPClient(&http.Client{Transport: rt}))
			if err != nil {
				t.Fatal(err)
			}
			if err := tc.call(c); err != nil || sends.Load() != 2 {
				t.Fatalf("%v after %d sends", err, sends.Load())
			}
		})
	}
}
