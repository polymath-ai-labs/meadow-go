package meadow

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

var validIDs = []string{"mch_0000a1", "a:b", "a.b", "a-b", "a_b", "...", strings.Repeat("a", 256)}

var invalidIDs = []string{
	".", "..",
	"%2e%2e", "%2f", "a/b", `a\b`,
	"a b", " a", "a?b", "a#b",
	"",
	"a\x00b", "a\x1fb", "a\x7fb",
	"․․", "．．",
	strings.Repeat("a", 257),
}

type pathMethod struct {
	name string
	ids  int
	call func(c *Client, ids []string) error
}

func pathMethods() []pathMethod {
	ctx := context.Background()
	cmd := ExecRequest{Command: Shell("true")}
	two := func(name string, f func(c *Client, a, b string) error) pathMethod {
		return pathMethod{name, 2, func(c *Client, ids []string) error { return f(c, ids[0], ids[1]) }}
	}
	one := func(name string, f func(c *Client, a string) error) pathMethod {
		return pathMethod{name, 1, func(c *Client, ids []string) error { return f(c, ids[0]) }}
	}
	ignore := func(_ any, err error) error { return err }
	return []pathMethod{
		one("Machines.Get", func(c *Client, a string) error { return ignore(c.Machines.Get(ctx, a)) }),
		one("Machines.Update", func(c *Client, a string) error { return ignore(c.Machines.Update(ctx, a, MachineUpdate{})) }),
		one("Machines.Delete", func(c *Client, a string) error { return ignore(c.Machines.Delete(ctx, a)) }),
		one("Machines.Exec", func(c *Client, a string) error { return ignore(c.Machines.Exec(ctx, a, cmd)) }),
		one("Machines.ExecStream", func(c *Client, a string) error {
			st, err := c.Machines.ExecStream(ctx, a, cmd)
			if st != nil {
				_ = st.Close()
			}
			return err
		}),
		one("Machines.ExecBackground", func(c *Client, a string) error { return ignore(c.Machines.ExecBackground(ctx, a, cmd)) }),
		two("Machines.GetExec", func(c *Client, a, b string) error { return ignore(c.Machines.GetExec(ctx, a, b, nil)) }),
		two("Machines.KillExec", func(c *Client, a, b string) error { return ignore(c.Machines.KillExec(ctx, a, b)) }),
		two("Machines.WriteStdin", func(c *Client, a, b string) error { return c.Machines.WriteStdin(ctx, a, b, "x", false) }),
		one("Machines.GetPortAccess", func(c *Client, a string) error { return ignore(c.Machines.GetPortAccess(ctx, a, 8080)) }),
		one("Machines.CreateSSHAccess", func(c *Client, a string) error { return ignore(c.Machines.CreateSSHAccess(ctx, a)) }),
		one("Machines.UploadFile", func(c *Client, a string) error { return c.Machines.UploadFile(ctx, a, "/tmp/f", []byte("x")) }),
		one("Machines.DownloadFile", func(c *Client, a string) error {
			r, err := c.Machines.DownloadFile(ctx, a, "/tmp/f")
			if r != nil {
				_ = r.Close()
			}
			return err
		}),
		one("Machines.WaitRunning", func(c *Client, a string) error {
			// The answer has no status, which the wait reads as not running
			// yet: a short wait sends one request.
			_, err := c.Machines.WaitRunning(ctx, a, &WaitRunningParams{Timeout: 50 * time.Millisecond})
			if errors.Is(err, ErrInvalidParam) {
				return err
			}
			return nil
		}),
		one("Machines.Pause", func(c *Client, a string) error { return ignore(c.Machines.Pause(ctx, a)) }),
		one("Machines.Resume", func(c *Client, a string) error { return ignore(c.Machines.Resume(ctx, a)) }),
		one("Machines.Snapshot", func(c *Client, a string) error { return ignore(c.Machines.Snapshot(ctx, a, SnapshotCreate{}, nil)) }),
		one("Machines.GetDesktopScreen", func(c *Client, a string) error { return ignore(c.Machines.GetDesktopScreen(ctx, a)) }),
		one("Machines.GetDesktopStream", func(c *Client, a string) error { return ignore(c.Machines.GetDesktopStream(ctx, a, nil)) }),
		one("Machines.SendDesktopInput", func(c *Client, a string) error {
			return c.Machines.SendDesktopInput(ctx, a, DesktopInput{Type: DesktopInputTypeText, Text: Ptr("x")})
		}),
		one("Machines.AttachMachineSecret", func(c *Client, a string) error {
			return ignore(c.Machines.AttachMachineSecret(ctx, a, AttachMachineSecretRequest{Name: "github"}))
		}),
		one("MachineSecrets.Put", func(c *Client, a string) error {
			return ignore(c.MachineSecrets.Put(ctx, a, MachineSecretPut{Kind: MachineSecretKindEnv, Target: "GH_TOKEN", Value: Ptr("mdw_test_00000000000000000000000000000000")}))
		}),
		one("MachineSecrets.Delete", func(c *Client, a string) error { return c.MachineSecrets.Delete(ctx, a) }),
		one("Snapshots.Get", func(c *Client, a string) error { return ignore(c.Snapshots.Get(ctx, a)) }),
		one("Snapshots.Delete", func(c *Client, a string) error { return ignore(c.Snapshots.Delete(ctx, a)) }),
		one("Snapshots.WaitReady", func(c *Client, a string) error {
			_, err := c.Snapshots.WaitReady(ctx, a, &WaitReadyParams{Timeout: 50 * time.Millisecond})
			if errors.Is(err, ErrInvalidParam) {
				return err
			}
			return nil
		}),
		one("Volumes.Get", func(c *Client, a string) error { return ignore(c.Volumes.Get(ctx, a)) }),
		one("Volumes.Delete", func(c *Client, a string) error { return ignore(c.Volumes.Delete(ctx, a)) }),
		one("Providers.Get", func(c *Client, a string) error { return ignore(c.Providers.Get(ctx, a)) }),
		one("AgentCredentials.Put", func(c *Client, a string) error {
			return ignore(c.AgentCredentials.Put(ctx, Agent(a), "", "sk-ant-oat01-x"))
		}),
		one("AgentCredentials.Delete", func(c *Client, a string) error { return c.AgentCredentials.Delete(ctx, Agent(a), "") }),
		one("Images.Get", func(c *Client, a string) error { return ignore(c.Images.Get(ctx, a)) }),
		one("Images.Delete", func(c *Client, a string) error { return ignore(c.Images.Delete(ctx, a)) }),
		one("Projects.Get", func(c *Client, a string) error { return ignore(c.Projects.Get(ctx, a)) }),
		one("Projects.Update", func(c *Client, a string) error { return ignore(c.Projects.Update(ctx, a, ProjectUpdate{})) }),
		one("Projects.Delete", func(c *Client, a string) error { return c.Projects.Delete(ctx, a) }),
		one("Keys.Get", func(c *Client, a string) error { return ignore(c.Keys.Get(ctx, a)) }),
		one("Keys.Update", func(c *Client, a string) error { return ignore(c.Keys.Update(ctx, a, KeyUpdate{})) }),
		one("Keys.Rotate", func(c *Client, a string) error { return ignore(c.Keys.Rotate(ctx, a, KeyRotate{})) }),
		one("Keys.Revoke", func(c *Client, a string) error { return c.Keys.Revoke(ctx, a) }),
		one("ProviderKeys.Set", func(c *Client, a string) error {
			return ignore(c.ProviderKeys.Set(ctx, ProviderSlug(a), ProviderKeyWrite{}))
		}),
		one("ProviderKeys.Delete", func(c *Client, a string) error { return c.ProviderKeys.Delete(ctx, ProviderSlug(a)) }),
		one("Projects.ListMembers", func(c *Client, a string) error { return ignore(c.Projects.ListMembers(ctx, a)) }),
		two("Projects.AddMember", func(c *Client, a, b string) error { return ignore(c.Projects.AddMember(ctx, a, b)) }),
		two("Projects.RemoveMember", func(c *Client, a, b string) error { return c.Projects.RemoveMember(ctx, a, b) }),
		one("ProviderKeys.Verify", func(c *Client, a string) error { return ignore(c.ProviderKeys.Verify(ctx, ProviderSlug(a))) }),
		one("Members.Update", func(c *Client, a string) error { return ignore(c.Members.Update(ctx, a, MemberUpdate{})) }),
		one("Members.Remove", func(c *Client, a string) error { return c.Members.Remove(ctx, a) }),
		one("Invites.Revoke", func(c *Client, a string) error { return c.Invites.Revoke(ctx, a) }),
		one("Invites.Accept", func(c *Client, a string) error { return ignore(c.Invites.Accept(ctx, a)) }),
		one("Invites.GetLink", func(c *Client, a string) error { return ignore(c.Invites.GetLink(ctx, a)) }),
		one("Budgets.GetProject", func(c *Client, a string) error { return ignore(c.Budgets.GetProject(ctx, a)) }),
		one("Budgets.SetProject", func(c *Client, a string) error { return ignore(c.Budgets.SetProject(ctx, a, BudgetWrite{})) }),
		one("Budgets.DeleteProject", func(c *Client, a string) error { return c.Budgets.DeleteProject(ctx, a) }),
	}
}

// countingClient answers every request with 200 and an empty JSON object,
// and records the decoded paths it was asked for.
func countingClient(t *testing.T) (*Client, *[]string) {
	t.Helper()
	var paths []string
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		paths = append(paths, r.URL.Path)
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader("{}")),
			Request:    r,
		}, nil
	})
	c, err := NewClient(WithAPIKey(testKey), WithHTTPClient(&http.Client{Transport: rt}), WithMaxRetries(0))
	if err != nil {
		t.Fatal(err)
	}
	return c, &paths
}

func TestEveryPathParameterIsChecked(t *testing.T) {
	const good = "mch_0000000000000000000000a1"
	for _, m := range pathMethods() {
		for pos := range m.ids {
			for _, bad := range invalidIDs {
				ids := make([]string, m.ids)
				for i := range ids {
					ids[i] = good
				}
				ids[pos] = bad
				c, paths := countingClient(t)
				err := m.call(c, ids)
				if !errors.Is(err, ErrInvalidParam) {
					t.Errorf("%s argument %d %q: got %v, want ErrInvalidParam", m.name, pos+1, bad, err)
				}
				if len(*paths) != 0 {
					t.Errorf("%s argument %d %q: %d requests were sent", m.name, pos+1, bad, len(*paths))
				}
			}
		}
	}
}

func TestValidPathParametersAreEncodedOnce(t *testing.T) {
	for _, m := range pathMethods() {
		for pos := range m.ids {
			for _, id := range validIDs {
				ids := []string{"mch_0000000000000000000000a1", "exe_0000000000000000000000e1"}[:m.ids]
				ids = append([]string(nil), ids...)
				ids[pos] = id
				c, paths := countingClient(t)
				if err := m.call(c, ids); errors.Is(err, ErrInvalidParam) {
					t.Errorf("%s argument %d %q was refused: %v", m.name, pos+1, id, err)
					continue
				}
				if len(*paths) != 1 || !strings.Contains((*paths)[0]+"/", "/"+id+"/") {
					t.Errorf("%s argument %d %q: paths %q", m.name, pos+1, id, *paths)
				}
			}
		}
	}
}

func TestPortIsChecked(t *testing.T) {
	for _, port := range []int{0, -1, 65536} {
		c, paths := countingClient(t)
		if _, err := c.Machines.GetPortAccess(context.Background(), "mch_0000000000000000000000a1", port); !errors.Is(err, ErrInvalidParam) || len(*paths) != 0 {
			t.Errorf("port %d: %v after %d requests", port, err, len(*paths))
		}
	}
	for _, port := range []int{1, 65535} {
		c, paths := countingClient(t)
		if _, err := c.Machines.GetPortAccess(context.Background(), "mch_0000000000000000000000a1", port); errors.Is(err, ErrInvalidParam) || len(*paths) != 1 {
			t.Errorf("port %d: %v after %d requests", port, err, len(*paths))
		}
	}
}

// TestAgentCredentialNameChoosesRoute checks that an empty name sends the
// unnamed route, that a name sends the named one, and that a name that is
// not a valid id is refused before any request.
func TestAgentCredentialNameChoosesRoute(t *testing.T) {
	ctx := context.Background()
	c, paths := countingClient(t)
	if _, err := c.AgentCredentials.Put(ctx, AgentCodex, "", "{}"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.AgentCredentials.Put(ctx, AgentClaudeCode, "experts", "sk-ant-oat01-x"); err != nil {
		t.Fatal(err)
	}
	if err := c.AgentCredentials.Delete(ctx, AgentCodex, ""); err != nil {
		t.Fatal(err)
	}
	if err := c.AgentCredentials.Delete(ctx, AgentClaudeCode, "experts"); err != nil {
		t.Fatal(err)
	}
	want := []string{"/v1/agent-credentials/codex", "/v1/agent-credentials/claude-code/experts",
		"/v1/agent-credentials/codex", "/v1/agent-credentials/claude-code/experts"}
	if strings.Join(*paths, " ") != strings.Join(want, " ") {
		t.Fatalf("paths %q, want %q", *paths, want)
	}
	for _, bad := range invalidIDs {
		if bad == "" {
			continue // the unnamed route
		}
		c, paths := countingClient(t)
		_, putErr := c.AgentCredentials.Put(ctx, AgentClaudeCode, bad, "sk-ant-oat01-x")
		deleteErr := c.AgentCredentials.Delete(ctx, AgentClaudeCode, bad)
		if !errors.Is(putErr, ErrInvalidParam) || !errors.Is(deleteErr, ErrInvalidParam) || len(*paths) != 0 {
			t.Errorf("name %q: %v, %v after %d requests", bad, putErr, deleteErr, len(*paths))
		}
	}
}
