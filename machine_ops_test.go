package meadow

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
)

// TestMachineOperationsSendTheRightRequest sends each machine, network and
// egress secret call added with the machine cutover, and checks the method,
// path, query and body it sends.
func TestMachineOperationsSendTheRightRequest(t *testing.T) {
	const id = "mch_0000000000000000000000a1"
	machine := `{"id":"` + id + `","status":"running"}`
	cases := []struct {
		name, method, path, query, body string
		answer                          string
		call                            func(ctx context.Context, c *Client) error
	}{
		{"Recover", "POST", "/v1/machines/" + id + "/recover", "", "", machine, func(ctx context.Context, c *Client) error {
			_, err := c.Machines.Recover(ctx, id)
			return err
		}},
		{"AttachAgentSignIn", "POST", "/v1/machines/" + id + "/agent-sign-ins", "", `{"agent":"codex","replace":true}`, machine, func(ctx context.Context, c *Client) error {
			_, err := c.Machines.AttachAgentSignIn(ctx, id, AttachMachineAgentSignInRequest{Agent: AgentCodex, Replace: Ptr(true)})
			return err
		}},
		{"Logs", "GET", "/v1/machines/" + id + "/logs", "cursor=cur_1&limit=10", "", `{"object":"list","data":[],"has_more":false,"next_cursor":""}`, func(ctx context.Context, c *Client) error {
			_, err := c.Machines.Logs(ctx, id, &GetMachineLogsParams{Limit: Ptr(10), Cursor: Ptr("cur_1")})
			return err
		}},
		{"Metrics", "GET", "/v1/machines/" + id + "/metrics", "", "", `{}`, func(ctx context.Context, c *Client) error {
			_, err := c.Machines.Metrics(ctx, id, nil)
			return err
		}},
		{"ReloadVolumes", "POST", "/v1/machines/" + id + "/volumes/reload", "", "", "", func(ctx context.Context, c *Client) error {
			return c.Machines.ReloadVolumes(ctx, id)
		}},
		{"PublishPort", "POST", "/v1/machines/" + id + "/ports/3000", "", `{"public":true,"ttl_seconds":60}`, `{}`, func(ctx context.Context, c *Client) error {
			_, err := c.Machines.PublishPort(ctx, id, 3000, PortPublishRequest{Public: true, TTLSeconds: Ptr(60)})
			return err
		}},
		{"UnpublishPort", "DELETE", "/v1/machines/" + id + "/ports/3000", "", "", "", func(ctx context.Context, c *Client) error {
			return c.Machines.UnpublishPort(ctx, id, 3000)
		}},
		{"RevokeSSHAccess", "DELETE", "/v1/machines/" + id + "/ssh", "", "", "", func(ctx context.Context, c *Client) error {
			return c.Machines.RevokeSSHAccess(ctx, id)
		}},
		{"ListFiles", "GET", "/v1/machines/" + id + "/files/list", "limit=5&path=%2Ftmp", "", `{"object":"list","data":[],"has_more":false,"next_cursor":null}`, func(ctx context.Context, c *Client) error {
			_, err := c.Machines.ListFiles(ctx, id, ListFilesParams{Path: "/tmp", Limit: Ptr(5)})
			return err
		}},
		{"StatFile", "GET", "/v1/machines/" + id + "/files/stat", "path=%2Ftmp%2Fa", "", `{}`, func(ctx context.Context, c *Client) error {
			_, err := c.Machines.StatFile(ctx, id, "/tmp/a")
			return err
		}},
		{"DeleteFile", "DELETE", "/v1/machines/" + id + "/files", "path=%2Ftmp%2Fd&recursive=true", "", "", func(ctx context.Context, c *Client) error {
			return c.Machines.DeleteFile(ctx, id, "/tmp/d", true)
		}},
		{"MoveFile", "POST", "/v1/machines/" + id + "/files/move", "path=%2Ftmp%2Fa&to=%2Ftmp%2Fb", "", "", func(ctx context.Context, c *Client) error {
			return c.Machines.MoveFile(ctx, id, "/tmp/a", "/tmp/b", false)
		}},
		{"CopyFile", "POST", "/v1/machines/" + id + "/files/copy", "", `{"overwrite":true,"path":"/tmp/a","to":"/tmp/b"}`, "", func(ctx context.Context, c *Client) error {
			return c.Machines.CopyFile(ctx, id, "/tmp/a", "/tmp/b", true)
		}},
		{"MakeDirectory", "POST", "/v1/machines/" + id + "/files/mkdir", "path=%2Ftmp%2Fd", "", "", func(ctx context.Context, c *Client) error {
			return c.Machines.MakeDirectory(ctx, id, "/tmp/d")
		}},
		{"RunCode", "POST", "/v1/machines/" + id + "/code", "", `{"code":"print(1)","language":"python"}`, `{"stdout":"1\n","stderr":"","results":[],"duration_ms":1,"truncated":false}`, func(ctx context.Context, c *Client) error {
			_, err := c.Machines.RunCode(ctx, id, CodeRunRequest{Code: "print(1)", Language: CodeRunRequestLanguagePython, Stream: Ptr(true)})
			return err
		}},
		{"DesktopActions", "POST", "/v1/machines/" + id + "/desktop/actions", "", `{"actions":[{"keys":["Enter"],"type":"key"}],"screenshot_after":true}`, `{}`, func(ctx context.Context, c *Client) error {
			_, err := c.Machines.DesktopActions(ctx, id, DesktopActionsRequest{Actions: []DesktopInput{{Type: DesktopInputTypeKey, Keys: &[]string{"Enter"}}}, ScreenshotAfter: Ptr(true)})
			return err
		}},
		{"Networks.Create", "POST", "/v1/networks", "", `{"name":"mesh","provider":"primeintellect"}`, `{}`, func(ctx context.Context, c *Client) error {
			_, err := c.Networks.Create(ctx, MachineNetworkCreate{Name: "mesh", Provider: MachineNetworkCreateProviderPrimeintellect})
			return err
		}},
		{"Networks.List", "GET", "/v1/networks", "", "", `{"object":"list","data":[{"id":"net_0000c3d4"}]}`, func(ctx context.Context, c *Client) error {
			nets, err := c.Networks.List(ctx)
			if err == nil && (len(nets) != 1 || nets[0].ID != "net_0000c3d4") {
				return fmt.Errorf("networks %v", nets)
			}
			return err
		}},
		{"Networks.Delete", "DELETE", "/v1/networks/net_0000c3d4", "", "", "", func(ctx context.Context, c *Client) error {
			return c.Networks.Delete(ctx, "net_0000c3d4")
		}},
		{"EgressSecrets.Put", "PUT", "/v1/egress-secrets/github", "", `{"header":"Authorization","hosts":["api.github.com"],"value":"Bearer token-0000"}`, `{"name":"github"}`, func(ctx context.Context, c *Client) error {
			_, err := c.EgressSecrets.Put(ctx, "github", EgressSecretPut{Header: Ptr("Authorization"), Hosts: []string{"api.github.com"}, Value: Ptr("Bearer token-0000")})
			return err
		}},
		{"EgressSecrets.List", "GET", "/v1/egress-secrets", "", "", `{"object":"list","has_more":false,"data":[{"name":"github"}]}`, func(ctx context.Context, c *Client) error {
			secrets, err := c.EgressSecrets.List(ctx)
			if err == nil && (len(secrets) != 1 || secrets[0].Name != "github") {
				return fmt.Errorf("secrets %v", secrets)
			}
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status := 200
			if tc.answer == "" {
				status = 204
			}
			f, c := newFakeAPI(t, reply(status, tc.answer))
			if err := tc.call(context.Background(), c); err != nil {
				t.Fatal(err)
			}
			got := f.calls[0]
			if got.Method != tc.method || got.Path != tc.path {
				t.Fatalf("sent %s %s, want %s %s", got.Method, got.Path, tc.method, tc.path)
			}
			if q, _ := url.ParseQuery(got.Query); q.Encode() != tc.query {
				t.Fatalf("query %q, want %q", q.Encode(), tc.query)
			}
			if tc.body != "" && strings.TrimSpace(got.Body) != tc.body {
				t.Fatalf("body %s, want %s", got.Body, tc.body)
			}
		})
	}
}

// TestForkReturnsHandlesAndFailures checks that Fork returns one handle per
// fork, and a *MachineFailedError naming the forks that started when one
// failed.
func TestForkReturnsHandlesAndFailures(t *testing.T) {
	ok := `{"object":"list","source_machine_id":"mch_0000a1","data":[{"index":0,"machine":{"id":"mch_0000b1","status":"running"}},{"index":1,"machine":{"id":"mch_0000b2","status":"creating"}}]}`
	f, c := newFakeAPI(t, reply(202, ok))
	forks, err := c.Machines.Fork(context.Background(), "mch_0000a1", MachineForkCreate{Count: Ptr(2)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(forks) != 2 || forks[0].ID != "mch_0000b1" || forks[1].ID != "mch_0000b2" {
		t.Fatalf("forks %v", forks)
	}
	if f.calls[0].Path != "/v1/machines/mch_0000a1/fork" || f.calls[0].Header.Get("Idempotency-Key") == "" {
		t.Fatalf("sent %s with Idempotency-Key %q", f.calls[0].Path, f.calls[0].Header.Get("Idempotency-Key"))
	}

	failed := `{"object":"list","source_machine_id":"mch_0000a1","data":[{"index":0,"machine":{"id":"mch_0000b1","status":"running"}},{"index":1,"machine":{"id":"mch_0000b2","status":"failed","failure_reason":"provider_lost"}}]}`
	_, c = newFakeAPI(t, reply(202, failed))
	_, err = c.Machines.Fork(context.Background(), "mch_0000a1", MachineForkCreate{Count: Ptr(2)}, nil)
	var mfe *MachineFailedError
	if !errors.As(err, &mfe) || mfe.MachineID != "mch_0000b2" || mfe.Failed != 1 || len(mfe.StartedIDs) != 1 || mfe.StartedIDs[0] != "mch_0000b1" {
		t.Fatalf("error %v", err)
	}
}

// TestMachineCutoverTypesPrintHidden checks that the new request and answer
// types that carry a secret or machine output print it hidden.
func TestMachineCutoverTypesPrintHidden(t *testing.T) {
	const secret = "plain-secret-words"
	values := map[string]any{
		"MachineUpdate":   MachineUpdate{Env: &MachineEnvUpdate{Set: &map[string]string{"TOKEN": secret}}},
		"EgressSecretPut": EgressSecretPut{Hosts: []string{"api.github.com"}, Value: Ptr("Bearer " + secret)},
		"CodeRunResult":   CodeRunResult{Stdout: secret, Stderr: secret, Results: []CodeResult{{Text: Ptr(secret)}}},
		"MachineLogEntry": MachineLogEntry{Message: secret, Fields: &map[string]string{"k": secret}},
		"MachineLogPage":  MachineLogPage{Data: []MachineLogEntry{{Message: secret}, {Message: "x", Fields: &map[string]string{"k": secret}}}},
		"MachineCreate":   MachineCreate{RegistryAuth: &RegistryAuth{AwsSecretAccessKey: Ptr(secret), GcpServiceAccountJSON: Ptr(secret)}},
	}
	for name, v := range values {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
			if out := fmt.Sprintf(verb, v); strings.Contains(out, secret) {
				t.Errorf("%s printed the secret with %s: %s", name, verb, out)
			}
		}
	}
	if out := fmt.Sprint(values["MachineLogPage"]); !strings.Contains(out, `"message":"[18 bytes]"`) {
		t.Errorf("a log page prints each message as its length: %s", out)
	}
}
