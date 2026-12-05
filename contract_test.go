//go:build contract

package meadow

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// The live contract tests. They run only with the contract build tag and
// both variables set, so scripts/test never calls a live Meadow:
//
//	MEADOW_CONTRACT_TEST=1 MEADOW_API_KEY=mdw_... go test -tags contract -run 'TestQuickstart|TestLive' -v .
//
// The key needs the admin and sandboxes scopes, and its account needs a
// sandbox vendor key. Everything they make is named meadow-test-sdk-go and
// is deleted on every path, a failure included. Each test keeps at most one
// sandbox alive, at 1 CPU and 1024 MB. MEADOW_CONTRACT_LEDGER, when set,
// names a file that gets one line per id the tests make.

const liveName = "meadow-test-sdk-go"

func liveClient(t *testing.T) *Client {
	t.Helper()
	if os.Getenv("MEADOW_CONTRACT_TEST") != "1" || os.Getenv("MEADOW_API_KEY") == "" {
		t.Skip("set MEADOW_CONTRACT_TEST=1 and MEADOW_API_KEY to run the live test")
	}
	client, err := NewClient()
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// ledger records an id the test made, and what became of it.
func ledger(t *testing.T, kind, id, state string) {
	t.Logf("ledger: %s %s %s", kind, id, state)
	path := os.Getenv("MEADOW_CONTRACT_LEDGER")
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Errorf("ledger: %v", err)
		return
	}
	_, werr := fmt.Fprintf(f, "%s %s %s %s\n", time.Now().UTC().Format(time.RFC3339), kind, id, state)
	if err := errors.Join(werr, f.Close()); err != nil {
		t.Errorf("ledger: %v", err)
	}
}

// step runs one live call. It logs the request id of the call's last
// response, on a pass and on a failure.
func step(t *testing.T, name string, fn func(t *testing.T, rid RequestOption)) {
	t.Helper()
	var id string
	ok := t.Run(name, func(t *testing.T) { fn(t, WithRequestID(&id)) })
	if ok {
		t.Logf("PASS %s (request_id %q)", name, id)
	} else {
		t.Logf("FAIL %s (request_id %q)", name, id)
	}
}

// TestQuickstart runs the README Quickstart against a live Meadow, with the
// sandbox renamed meadow-test-sdk-go, then checks the sandbox is ending.
func TestQuickstart(t *testing.T) {
	client := liveClient(t)
	t.Cleanup(func() { deleteLeftovers(t, client) })
	code := readmeQuickstart(t)
	if !strings.Contains(code, `"my-first-sandbox"`) {
		t.Fatal("the Quickstart no longer names its sandbox my-first-sandbox")
	}
	code = strings.Replace(code, `"my-first-sandbox"`, `"`+liveName+`"`, 1)

	sdk, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	gomod := "module quickstart\n\ngo 1.26\n\nrequire github.com/polymath-ai-labs/meadow-go v0.0.0\n\nreplace github.com/polymath-ai-labs/meadow-go => " + sdk + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(gomod), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		cmd := exec.Command("go", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod")
		out, err := cmd.CombinedOutput()
		t.Logf("go %s:\n%s", strings.Join(args, " "), out)
		if err != nil {
			t.Fatalf("go %s: %v", strings.Join(args, " "), err)
		}
		return string(out)
	}
	run("mod", "tidy")
	out := run("run", ".")

	for _, want := range []string{"exit code 0", "hello from the sandbox", "downloaded: hello from my machine"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q", want)
		}
	}
	m := regexp.MustCompile(`sandbox (sbx_[A-Za-z0-9]+) is running`).FindStringSubmatch(out)
	if m == nil {
		t.Fatal("output names no sandbox")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	sb, err := client.Sandboxes.Get(ctx, m[1])
	if err != nil {
		t.Fatal(err)
	}
	ledger(t, "sandbox", sb.ID, string(sb.Status))
	if sb.Status != SandboxStatusTerminating && sb.Status != SandboxStatusTerminated {
		t.Fatalf("the quickstart left %s %s", sb.ID, sb.Status)
	}
	if sb.Resources == nil || sb.Resources.CPU == nil || *sb.Resources.CPU != 1 || sb.Resources.MemoryMb == nil || *sb.Resources.MemoryMb != 1024 {
		t.Errorf("the quickstart sandbox is not the smallest size: %+v", sb.Resources)
	}
}

// TestLiveSandbox covers the sandbox operations on one small sandbox.
func TestLiveSandbox(t *testing.T) {
	client := liveClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	t.Cleanup(func() { deleteLeftovers(t, client) })

	var sandbox *Sandbox
	step(t, "Sandboxes.Create", func(t *testing.T, rid RequestOption) {
		var err error
		sandbox, err = client.Sandboxes.Create(ctx, SandboxCreate{
			Name:           Ptr(liveName),
			Image:          Ptr("python:3.12-slim"),
			Resources:      &Resources{CPU: Ptr(1.0), MemoryMb: Ptr(1024)},
			TimeoutSeconds: Ptr(600),
			SSH:            Ptr(true),
			Ports:          &[]int{8080},
		}, nil, rid)
		if err != nil {
			t.Fatal(err)
		}
		ledger(t, "sandbox", sandbox.ID, "created")
	})
	if sandbox == nil {
		t.FailNow()
	}
	defer func() {
		err := sandbox.Close()
		ledger(t, "sandbox", sandbox.ID, fmt.Sprintf("deleted (%s, err %v)", sandbox.Status, err))
	}()

	step(t, "Sandboxes.WaitRunning", func(t *testing.T, rid RequestOption) {
		wctx, wcancel := context.WithTimeout(ctx, 5*time.Minute)
		defer wcancel()
		sb, err := client.Sandboxes.WaitRunning(wctx, sandbox.ID, nil, rid)
		if err != nil {
			t.Fatal(err)
		}
		if sb.Status != SandboxStatusRunning {
			t.Fatalf("status %s", sb.Status)
		}
		sandbox.SandboxObject = sb.SandboxObject
	})
	if sandbox.Status != SandboxStatusRunning {
		t.FailNow()
	}

	step(t, "Sandboxes.Update (allow list)", func(t *testing.T, rid RequestOption) {
		sb, err := client.Sandboxes.Update(ctx, sandbox.ID, SandboxUpdate{Network: &NetworkRules{AllowDomains: &[]string{"example.com"}}}, rid)
		if err != nil {
			t.Fatal(err)
		}
		if sb.Network == nil || sb.Network.AllowDomains == nil || !slices.Contains(*sb.Network.AllowDomains, "example.com") {
			t.Fatalf("network after update: %+v", sb.Network)
		}
		got, err := client.Sandboxes.Get(ctx, sandbox.ID, rid)
		if err != nil {
			t.Fatal(err)
		}
		if got.Network == nil || got.Network.AllowDomains == nil || !slices.Contains(*got.Network.AllowDomains, "example.com") {
			t.Fatalf("network read back: %+v", got.Network)
		}
	})
	step(t, "Sandboxes.Update (open rules)", func(t *testing.T, rid RequestOption) {
		sb, err := client.Sandboxes.Update(ctx, sandbox.ID, SandboxUpdate{Network: &NetworkRules{}}, rid)
		if err != nil {
			t.Fatal(err)
		}
		if sb.Network != nil && sb.Network.AllowDomains != nil && len(*sb.Network.AllowDomains) > 0 {
			t.Fatalf("allow list kept: %+v", sb.Network)
		}
	})
	step(t, "Sandboxes.CreateSSHAccess", func(t *testing.T, rid RequestOption) {
		access, err := client.Sandboxes.CreateSSHAccess(ctx, sandbox.ID, nil, rid)
		if err != nil {
			t.Fatal(err)
		}
		if access.Host == "" || access.Port == 0 || access.Username == "" {
			t.Fatal("the SSH access lacks host, port or username")
		}
	})
	step(t, "Sandboxes.GetPortAccess", func(t *testing.T, rid RequestOption) {
		port, err := client.Sandboxes.GetPortAccess(ctx, sandbox.ID, 8080, rid)
		if err != nil {
			t.Fatal(err)
		}
		if port.Port != 8080 || port.URL == "" {
			t.Fatalf("port %d, url set %t", port.Port, port.URL != "")
		}
	})
	step(t, "Sandbox.Exec", func(t *testing.T, rid RequestOption) {
		res, err := sandbox.Exec(ctx, ExecRequest{Command: Shell("echo hello")}, rid)
		if err != nil {
			t.Fatal(err)
		}
		if res.ExitCode != 0 || res.Stdout != "hello\n" {
			t.Fatalf("exit %d stdout %q", res.ExitCode, res.Stdout)
		}
	})
	step(t, "Sandbox.ExecStream", func(t *testing.T, rid RequestOption) {
		st, err := sandbox.ExecStream(ctx, ExecRequest{Command: Shell("for i in 1 2 3; do echo line $i; done; echo warn >&2; exit 3")}, rid)
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		var stdout, stderr strings.Builder
		var exit *ExecEvent
		for st.Next() {
			ev := st.Event()
			switch ev.Event {
			case "stdout":
				stdout.WriteString(ev.Data)
			case "stderr":
				stderr.WriteString(ev.Data)
			case "exit":
				exit = &ev
			default:
				t.Errorf("unknown event %q", ev.Event)
			}
		}
		if err := st.Err(); err != nil {
			t.Fatal(err)
		}
		if stdout.String() != "line 1\nline 2\nline 3\n" || stderr.String() != "warn\n" || exit == nil || exit.ExitCode != 3 || exit.TimedOut {
			t.Fatalf("stdout %q stderr %q exit %+v", stdout.String(), stderr.String(), exit)
		}
	})
	step(t, "Sandbox.ExecBackground + GetExec", func(t *testing.T, rid RequestOption) {
		started, err := sandbox.ExecBackground(ctx, ExecRequest{Command: Shell("sleep 1; echo done")}, rid)
		if err != nil {
			t.Fatal(err)
		}
		// wait_seconds holds a call until there is new output or the command
		// ends, so follow it with the offsets until it is no longer running.
		var stdout strings.Builder
		params := GetExecParams{WaitSeconds: Ptr(20), StdoutOffset: Ptr(0), StderrOffset: Ptr(0)}
		var got *Exec
		for range 10 {
			got, err = client.Sandboxes.GetExec(ctx, sandbox.ID, started.ID, &params, rid)
			if err != nil {
				t.Fatal(err)
			}
			if got.Stdout != nil {
				stdout.WriteString(*got.Stdout)
			}
			params.StdoutOffset, params.StderrOffset = got.StdoutOffset, got.StderrOffset
			if got.Status != ExecStatusRunning {
				break
			}
		}
		if got.Status != ExecStatusExited || got.ExitCode == nil || *got.ExitCode != 0 || stdout.String() != "done\n" {
			t.Fatalf("status %s exit %v stdout %q", got.Status, got.ExitCode, stdout.String())
		}
	})
	step(t, "Sandbox.UploadFile + DownloadFile", func(t *testing.T, rid RequestOption) {
		if err := sandbox.UploadFile(ctx, "/tmp/live.txt", []byte("live\n"), rid); err != nil {
			t.Fatal(err)
		}
		body, err := sandbox.DownloadFile(ctx, "/tmp/live.txt", rid)
		if err != nil {
			t.Fatal(err)
		}
		defer body.Close()
		var buf bytes.Buffer
		if _, err := buf.ReadFrom(body); err != nil {
			t.Fatal(err)
		}
		if buf.String() != "live\n" {
			t.Fatalf("downloaded %q", buf.String())
		}
	})
	step(t, "Sandbox.Delete", func(t *testing.T, rid RequestOption) {
		if err := sandbox.Delete(ctx, rid); err != nil {
			t.Fatal(err)
		}
		ledger(t, "sandbox", sandbox.ID, "deleted ("+string(sandbox.Status)+")")
		if sandbox.Status != SandboxStatusTerminating && sandbox.Status != SandboxStatusTerminated {
			t.Fatalf("status after delete %s", sandbox.Status)
		}
	})
}

// TestLiveAccount covers keys, projects, project members, budgets, usage,
// pricing, retention, the audit log, provider keys, images, build contexts,
// the sandbox route preview, the invite link, and the error text. It makes no
// sandbox and never changes the key it calls with. It never verifies a stored
// provider key, never asks for access and sends no people write: those need a
// session token or change state the test cannot undo.
// MEADOW_CONTRACT_USER_ID, when set, names a person of the account to add to
// and remove from the test project; without it the test checks the 404 of an
// unknown person.
func TestLiveAccount(t *testing.T) {
	client := liveClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	var current *Key
	step(t, "Keys.GetCurrent", func(t *testing.T, rid RequestOption) {
		var err error
		current, err = client.Keys.GetCurrent(ctx, rid)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(current.ID, "key_") {
			t.Fatal("the current key has no key_ id")
		}
	})

	var project *Project
	step(t, "Projects.Create", func(t *testing.T, rid RequestOption) {
		var err error
		project, err = client.Projects.Create(ctx, ProjectCreate{Name: liveName}, rid)
		if err != nil {
			t.Fatal(err)
		}
		ledger(t, "project", project.ID, "created")
	})
	if project == nil {
		t.FailNow()
	}
	t.Cleanup(func() {
		cctx, ccancel := context.WithTimeout(context.Background(), time.Minute)
		defer ccancel()
		err := client.Projects.Delete(cctx, project.ID)
		if IsNotFound(err) {
			err = nil
		}
		ledger(t, "project", project.ID, fmt.Sprintf("cleanup delete (err %v)", err))
	})

	step(t, "Projects.Update + Get", func(t *testing.T, rid RequestOption) {
		up, err := client.Projects.Update(ctx, project.ID, ProjectUpdate{Name: Ptr(liveName + "-renamed")}, rid)
		if err != nil {
			t.Fatal(err)
		}
		got, err := client.Projects.Get(ctx, project.ID, rid)
		if err != nil {
			t.Fatal(err)
		}
		if up.Name != liveName+"-renamed" || got.Name != up.Name {
			t.Fatalf("names %q %q", up.Name, got.Name)
		}
	})
	step(t, "Projects.List", func(t *testing.T, rid RequestOption) {
		list, err := client.Projects.List(ctx, rid)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(list, func(p Project) bool { return p.ID == project.ID }) {
			t.Fatal("the new project is not listed")
		}
	})

	step(t, "Budgets.SetProject + GetProject + DeleteProject", func(t *testing.T, rid RequestOption) {
		put, err := client.Budgets.SetProject(ctx, project.ID, BudgetWrite{LimitUsd: 5, ResetInterval: BudgetWriteResetIntervalMonthly}, rid)
		if err != nil {
			t.Fatal(err)
		}
		got, err := client.Budgets.GetProject(ctx, project.ID, rid)
		if err != nil {
			t.Fatal(err)
		}
		if put.LimitUsd != 5 || got.LimitUsd != 5 || got.ProjectID == nil || *got.ProjectID != project.ID {
			t.Fatalf("budget %v %v", put.LimitUsd, got.LimitUsd)
		}
		if err := client.Budgets.DeleteProject(ctx, project.ID, rid); err != nil {
			t.Fatal(err)
		}
		if _, err := client.Budgets.GetProject(ctx, project.ID, rid); !IsNotFound(err) {
			t.Fatalf("after delete: %v", err)
		}
	})

	step(t, "Projects.ListMembers", func(t *testing.T, rid RequestOption) {
		members, err := client.Projects.ListMembers(ctx, project.ID, rid)
		if err != nil {
			t.Fatal(err)
		}
		if len(members) != 0 {
			t.Fatalf("a new project has %d members", len(members))
		}
	})
	if userID := os.Getenv("MEADOW_CONTRACT_USER_ID"); userID != "" {
		step(t, "Projects.AddMember + RemoveMember", func(t *testing.T, rid RequestOption) {
			added, err := client.Projects.AddMember(ctx, project.ID, userID, rid)
			if err != nil {
				t.Fatal(err)
			}
			if added.UserID != userID {
				t.Fatal("the added member has another user id")
			}
			members, err := client.Projects.ListMembers(ctx, project.ID, rid)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.ContainsFunc(members, func(m ProjectMember) bool { return m.UserID == userID }) {
				t.Fatal("the added member is not listed")
			}
			if err := client.Projects.RemoveMember(ctx, project.ID, userID, rid); err != nil {
				t.Fatal(err)
			}
			members, err = client.Projects.ListMembers(ctx, project.ID, rid)
			if err != nil || len(members) != 0 {
				t.Fatalf("after remove: %d members, %v", len(members), err)
			}
		})
	} else {
		step(t, "Projects.AddMember of an unknown person", func(t *testing.T, rid RequestOption) {
			_, err := client.Projects.AddMember(ctx, project.ID, "00000000-0000-0000-0000-000000000000", rid)
			var apiErr *Error
			if !errors.As(err, &apiErr) || apiErr.StatusCode != 404 || apiErr.Code != "member_not_found" {
				t.Fatalf("got %v", err)
			}
		})
	}

	step(t, "Sandboxes.PreviewRoute", func(t *testing.T, rid RequestOption) {
		route, err := client.Sandboxes.PreviewRoute(ctx, SandboxCreate{
			Image:     Ptr("python:3.12-slim"),
			Resources: &Resources{CPU: Ptr(1.0), MemoryMb: Ptr(1024)},
		}, rid)
		if err != nil {
			t.Fatal(err)
		}
		if route.Object != "sandbox_route" || route.Candidates == nil {
			t.Fatalf("route %v", route)
		}
		t.Logf("route: source %s, %d candidates, %d excluded", route.RouteSource, len(route.Candidates), len(route.Excluded))
	})
	step(t, "Usage.GetPricing + GetRetention", func(t *testing.T, rid RequestOption) {
		prices, err := client.Usage.GetPricing(ctx, rid)
		if err != nil {
			t.Fatal(err)
		}
		if prices.Version == "" {
			t.Fatal("the price table has no version")
		}
		retention, err := client.Usage.GetRetention(ctx, rid)
		if err != nil {
			t.Fatal(err)
		}
		if retention.Object != "retention" {
			t.Fatalf("retention object %q", retention.Object)
		}
	})
	step(t, "Invites.GetLink of an unknown token", func(t *testing.T, rid RequestOption) {
		_, err := client.Invites.GetLink(ctx, "inv_"+strings.Repeat("0", 26), rid)
		var apiErr *Error
		if !errors.As(err, &apiErr) || apiErr.StatusCode != 404 || apiErr.Code != "invite_not_found" {
			t.Fatalf("got %v", err)
		}
	})
	step(t, "ProviderKeys.Verify of a provider with no stored key", func(t *testing.T, rid RequestOption) {
		stored, err := client.ProviderKeys.List(ctx, rid)
		if err != nil {
			t.Fatal(err)
		}
		var unused ProviderSlug
		for _, slug := range []ProviderSlug{ProviderSlugXai, ProviderSlugDeepseek, ProviderSlugFireworks, ProviderSlugAzure, ProviderSlugBedrock} {
			if !slices.ContainsFunc(stored, func(k ProviderKey) bool { return k.Provider == slug }) {
				unused = slug
				break
			}
		}
		if unused == "" {
			t.Skip("every candidate provider has a stored key; the test never verifies a stored key")
		}
		_, err = client.ProviderKeys.Verify(ctx, unused, rid)
		var apiErr *Error
		if !errors.As(err, &apiErr) || apiErr.StatusCode != 404 {
			t.Fatalf("verify %s: got %v", unused, err)
		}
		t.Logf("verify %s: %s", unused, apiErr.Error())
	})
	step(t, "Members.List with an API key (wiring check)", func(t *testing.T, rid RequestOption) {
		_, err := client.Members.List(ctx, rid)
		var apiErr *Error
		if !errors.As(err, &apiErr) || apiErr.StatusCode != 403 || apiErr.Code != "scope_missing" {
			t.Fatalf("got %v", err)
		}
	})

	var key *CreatedKey
	revoked := false
	step(t, "Keys.Create", func(t *testing.T, rid RequestOption) {
		var err error
		key, err = client.Keys.Create(ctx, KeyCreate{
			Name:      Ptr(liveName),
			ProjectID: project.ID,
			Scopes:    &[]KeyCreateScopes{KeyCreateScopesSandboxes},
		}, rid)
		if err != nil {
			t.Fatal(err)
		}
		ledger(t, "key", key.ID, "created")
		if key.Secret == nil || !strings.HasPrefix(*key.Secret, "mdw_") {
			t.Fatal("the new key has no mdw_ secret")
		}
		if current != nil && key.ID == current.ID {
			t.Fatal("the new key is the current key")
		}
	})
	if key != nil && (current == nil || key.ID != current.ID) {
		keyID := key.ID
		t.Cleanup(func() {
			if revoked {
				return
			}
			cctx, ccancel := context.WithTimeout(context.Background(), time.Minute)
			defer ccancel()
			err := client.Keys.Revoke(cctx, keyID)
			ledger(t, "key", keyID, fmt.Sprintf("cleanup revoke (err %v)", err))
		})
		step(t, "Keys.Get + Update + Rotate + List", func(t *testing.T, rid RequestOption) {
			if _, err := client.Keys.Get(ctx, keyID, rid); err != nil {
				t.Fatal(err)
			}
			up, err := client.Keys.Update(ctx, keyID, KeyUpdate{Name: NullableValue(liveName + "-renamed")}, rid)
			if err != nil {
				t.Fatal(err)
			}
			if up.Name == nil || *up.Name != liveName+"-renamed" {
				t.Fatalf("name after update %v", up.Name)
			}
			rotated, err := client.Keys.Rotate(ctx, keyID, KeyRotate{}, rid)
			if err != nil {
				t.Fatal(err)
			}
			if rotated.Secret == nil || *rotated.Secret == *key.Secret {
				t.Fatal("the rotation returned no new secret")
			}
			page, err := client.Keys.List(ctx, &ListKeysParams{Limit: Ptr(1)}, rid)
			if err != nil {
				t.Fatal(err)
			}
			if len(page.Data) > 1 {
				t.Fatalf("limit 1 gave %d keys", len(page.Data))
			}
		})
	}

	step(t, "Usage.Get + ListRequests", func(t *testing.T, rid RequestOption) {
		if _, err := client.Usage.Get(ctx, nil, rid); err != nil {
			t.Fatal(err)
		}
		if _, err := client.Usage.ListRequests(ctx, &ListUsageRequestsParams{Limit: Ptr(1)}, rid); err != nil {
			t.Fatal(err)
		}
	})
	step(t, "AuditLogs.List", func(t *testing.T, rid RequestOption) {
		page, err := client.AuditLogs.List(ctx, &ListAuditLogsParams{Limit: Ptr(1)}, rid)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Data) > 1 {
			t.Fatalf("limit 1 gave %d entries", len(page.Data))
		}
	})
	step(t, "ProviderKeys.List", func(t *testing.T, rid RequestOption) {
		if _, err := client.ProviderKeys.List(ctx, rid); err != nil {
			t.Fatal(err)
		}
	})
	step(t, "Images.List", func(t *testing.T, rid RequestOption) {
		if _, err := client.Images.List(ctx, &ListImagesParams{Limit: Ptr(1)}, rid); err != nil {
			t.Fatal(err)
		}
	})
	step(t, "Images.CreateBuildContext", func(t *testing.T, rid RequestOption) {
		// Uploaded with the calling key, so into its project, never the
		// test project: a build context cannot be deleted, and a project
		// with one cannot be deleted until it expires 24 hours later.
		bc, err := client.Images.CreateBuildContext(ctx, buildContextArchive(t), rid)
		if err != nil {
			t.Fatal(err)
		}
		ledger(t, "build_context", bc.ID, "expires "+bc.ExpiresAt.Format(time.RFC3339))
		if bc.ID == "" || bc.SizeBytes == 0 {
			t.Fatalf("build context %+v", bc)
		}
	})
	step(t, "error text of a real 404", func(t *testing.T, rid RequestOption) {
		_, err := client.Sandboxes.Get(ctx, "sbx_"+strings.Repeat("0", 24), rid)
		var apiErr *Error
		if !errors.As(err, &apiErr) || apiErr.StatusCode != 404 {
			t.Fatalf("got %v", err)
		}
		if apiErr.RequestID == "" {
			t.Fatal("the 404 has no request id")
		}
		want := fmt.Sprintf("404 %s: %s (request_id: %s)", apiErr.Code, apiErr.Message, apiErr.RequestID)
		if apiErr.Code == "" {
			want = fmt.Sprintf("404: %s (request_id: %s)", apiErr.Message, apiErr.RequestID)
		}
		if apiErr.Error() != want {
			t.Fatalf("error text %q, want %q", apiErr.Error(), want)
		}
		t.Logf("404 text: %s", apiErr.Error())
	})

	step(t, "Projects.Delete", func(t *testing.T, rid RequestOption) {
		if key != nil {
			if err := client.Keys.Revoke(ctx, key.ID, rid); err != nil {
				t.Fatal(err)
			}
			revoked = true
			ledger(t, "key", key.ID, "revoked")
		}
		if err := client.Projects.Delete(ctx, project.ID, rid); err != nil {
			t.Fatal(err)
		}
		ledger(t, "project", project.ID, "deleted")
	})
}

// buildContextArchive is a gzipped tar with one Dockerfile.
func buildContextArchive(t *testing.T) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	body := []byte("FROM python:3.12-slim\n")
	if err := tw.WriteHeader(&tar.Header{Name: "Dockerfile", Mode: 0o644, Size: int64(len(body)), ModTime: time.Unix(0, 0)}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func deleteLeftovers(t *testing.T, client *Client) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	for _, status := range []SandboxStatus{SandboxStatusCreating, SandboxStatusRunning} {
		page, err := client.Sandboxes.List(ctx, &ListSandboxesParams{Status: Ptr(status), Limit: Ptr(200)})
		if err != nil {
			t.Errorf("cleanup: listing %s sandboxes: %v", status, err)
			continue
		}
		for _, sb := range page.Data {
			if sb.Name == nil || *sb.Name != liveName {
				continue
			}
			if _, err := client.Sandboxes.Delete(ctx, sb.ID); err != nil && !IsNotFound(err) {
				t.Errorf("cleanup: deleting %s: %v", sb.ID, err)
				continue
			}
			ledger(t, "sandbox", sb.ID, "cleanup deleted, was "+string(sb.Status))
		}
	}
}
