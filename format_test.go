package meadow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// This file calls every public function and method against a fake server and
// prints everything they return with every verb, by value and by pointer.
// The client's key must never appear. TestPublicCallsCoverEveryResult reads
// the source, so a new function that returns a value fails until it is added
// to publicCalls or to resultSkips.

const fmtID = "obj_0000"

// formatClient answers every call. When failing is set, every answer is a
// 400 whose message echoes the client's key. Otherwise it is an SSE stream, a
// file, or one JSON object that decodes into every response type.
func formatClient(t *testing.T, failing bool) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent, _ := io.ReadAll(r.Body)
		if failing {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"type":"invalid_request","code":"bad_request","message":"refused `+testKey+`"}}`)
			return
		}
		switch r.Header.Get("Accept") {
		case "text/event-stream":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "event: stdout\ndata: \"hi\"\n\nevent: exit\ndata: {\"exit_code\":0}\n\n")
		case "application/octet-stream":
			_, _ = io.WriteString(w, "file content")
		default:
			if r.URL.Path == "/v1/generation" { // data is one object, not a list
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{"data":{"id":%q,"key_id":%q}}`, fmtID, fmtID)
				return
			}
			if r.Method == http.MethodPost && (r.URL.Path == "/v1/machines" && strings.Contains(string(sent), `"count"`) || strings.HasSuffix(r.URL.Path, "/fork")) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{"object":"list","data":[{"index":0,"machine":{"id":%q,"status":"running"}}]}`, fmtID)
				return
			}
			if strings.HasPrefix(r.URL.Path, "/v1/snapshots/") {
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{"id":%q,"status":"ready"}`, fmtID)
				return
			}
			more := r.URL.Query().Get("cursor") == ""
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"id":%q,"status":"running","data":[{"id":"obj_0001"}],"has_more":%t,"next_cursor":"cur_0000"}`, fmtID, more)
		}
	}))
	t.Cleanup(srv.Close)
	c, err := NewClient(WithAPIKey(testKey), WithBaseURL(srv.URL), WithMaxRetries(0))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// publicCall runs one or more public functions and returns what they
// returned. covers names them as Receiver.Method or Func. A local call sends
// no request, so it succeeds against the failing server too.
type publicCall struct {
	covers []string
	local  bool
	run    func(ctx context.Context, c *Client) ([]any, error)
}

func one[T any](v T, err error) ([]any, error) { return []any{v}, err }

func none(err error) ([]any, error) { return nil, err }

func download(r io.ReadCloser, err error) ([]any, error) {
	if err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(r)
	closeErr := r.Close()
	return []any{r, string(data)}, errors.Join(readErr, closeErr)
}

func drain(st *ExecStream, err error) ([]any, error) {
	if err != nil {
		return nil, err
	}
	vals := []any{st}
	for st.Next() {
		vals = append(vals, st.Event())
	}
	if err := st.Err(); err != nil {
		return vals, err
	}
	return append(vals, st), st.Close()
}

func withHandle(h *Machine, err error) ([]any, error) { return []any{h}, err }

func publicCalls() []publicCall {
	exec := ExecRequest{Command: Shell("true")}
	handle := func(c *Client) *Machine { return c.Machines.handle(MachineObject{ID: fmtID}) }
	return []publicCall{
		{covers: []string{"NewClient", "Client.BaseURL"}, local: true, run: func(_ context.Context, c *Client) ([]any, error) {
			return []any{c, c.BaseURL(), c.Machines, c.Images, c.Projects, c.Keys, c.ProviderKeys, c.Usage, c.Budgets, c.AuditLogs, c.Members, c.Invites, c.Me, c.AccessRequests,
				c.Bus, c.Snapshots, c.Volumes, c.Providers, c.AgentCredentials, c.AgentProfiles, c.UserAPIKeys, c.UserAgentLogins, c.Networks, c.EgressSecrets, c.MachineSecrets}, nil
		}},
		{covers: []string{"Shell", "Argv", "GPU", "GPUs"}, local: true, run: func(context.Context, *Client) ([]any, error) {
			return []any{Shell("echo hi"), Argv("echo", "hi"), GPU("H100"), GPUs(2, "H100", "A100")}, nil
		}},
		{covers: []string{"MachinesService.Create"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.Create(ctx, MachineCreate{}, nil))
		}},
		{covers: []string{"MachinesService.CreateBatch"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.CreateBatch(ctx, 2, MachineCreate{}, nil))
		}},
		{covers: []string{"MachinesService.Pause"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.Pause(ctx, fmtID))
		}},
		{covers: []string{"MachinesService.Resume"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.Resume(ctx, fmtID))
		}},
		{covers: []string{"MachinesService.Snapshot"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.Snapshot(ctx, fmtID, SnapshotCreate{}, nil))
		}},
		{covers: []string{"MachinesService.GetDesktopScreen"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.GetDesktopScreen(ctx, fmtID))
		}},
		{covers: []string{"MachinesService.GetDesktopStream"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.GetDesktopStream(ctx, fmtID, &GetDesktopStreamParams{ViewOnly: Ptr(true)}))
		}},
		{covers: []string{"Machine.GetDesktopStream"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).GetDesktopStream(ctx, nil))
		}},
		{covers: []string{"MachinesService.SendDesktopInput"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Machines.SendDesktopInput(ctx, fmtID, DesktopInput{Type: DesktopInputTypeText, Text: Ptr("hi")}))
		}},
		{covers: []string{"Machine.Pause"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			h := handle(c)
			return withHandle(h, h.Pause(ctx))
		}},
		{covers: []string{"Machine.Resume"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			h := handle(c)
			return withHandle(h, h.Resume(ctx))
		}},
		{covers: []string{"Machine.Snapshot"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Snapshot(ctx, SnapshotCreate{}, nil))
		}},
		{covers: []string{"Machine.GetDesktopScreen"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).GetDesktopScreen(ctx))
		}},
		{covers: []string{"Machine.SendDesktopInput"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			h := handle(c)
			return withHandle(h, h.SendDesktopInput(ctx, DesktopInput{Type: DesktopInputTypeKey, Keys: &[]string{"Enter"}}))
		}},
		{covers: []string{"SnapshotsService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Snapshots.List(ctx, nil))
		}},
		{covers: []string{"SnapshotsService.Get"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Snapshots.Get(ctx, fmtID))
		}},
		{covers: []string{"SnapshotsService.Delete"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Snapshots.Delete(ctx, fmtID))
		}},
		{covers: []string{"SnapshotsService.WaitReady"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Snapshots.WaitReady(ctx, fmtID, nil))
		}},
		{covers: []string{"VolumesService.Create"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Volumes.Create(ctx, VolumeCreate{Name: "cache"}, nil))
		}},
		{covers: []string{"VolumesService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Volumes.List(ctx, nil))
		}},
		{covers: []string{"VolumesService.Get"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Volumes.Get(ctx, fmtID))
		}},
		{covers: []string{"VolumesService.Delete"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Volumes.Delete(ctx, fmtID))
		}},
		{covers: []string{"ProvidersService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Providers.List(ctx))
		}},
		{covers: []string{"ProvidersService.Get"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Providers.Get(ctx, "daytona"))
		}},
		{covers: []string{"BusService.CreateChannel"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Bus.CreateChannel(ctx, CreateBusChannelRequest{}))
		}},
		{covers: []string{"BusService.ListChannels"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Bus.ListChannels(ctx, nil))
		}},
		{covers: []string{"BusService.DeleteChannel"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Bus.DeleteChannel(ctx, fmtID))
		}},
		{covers: []string{"AgentCredentialsService.Rename"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.AgentCredentials.Rename(ctx, AgentClaudeCode, "experts", AgentCredentialPatch{Name: "work"}))
		}},
		{covers: []string{"UserAgentLoginsService.Start"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.UserAgentLogins.Start(ctx, StartProjectAgentLoginRequest{Agent: "codex", Name: "default"}))
		}},
		{covers: []string{"UserAgentLoginsService.Get"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.UserAgentLogins.Get(ctx, fmtID))
		}},
		{covers: []string{"UserAgentLoginsService.Cancel"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.UserAgentLogins.Cancel(ctx, fmtID))
		}},
		{covers: []string{"UserAgentLoginsService.SubmitCode"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.UserAgentLogins.SubmitCode(ctx, fmtID, SubmitProjectAgentLoginCodeRequest{}))
		}},
		{covers: []string{"AgentProfilesService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.AgentProfiles.List(ctx))
		}},
		{covers: []string{"AgentProfilesService.Create"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.AgentProfiles.Create(ctx, AgentProfileCreate{Name: "work", Harnesses: map[string]AgentHarnessConfig{"codex": {AuthMode: AgentAuthModeProjectRelay}}}))
		}},
		{covers: []string{"AgentProfilesService.Get"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.AgentProfiles.Get(ctx, fmtID))
		}},
		{covers: []string{"AgentProfilesService.Update"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.AgentProfiles.Update(ctx, fmtID, AgentProfilePatch{IsDefault: Ptr(true)}))
		}},
		{covers: []string{"AgentProfilesService.Delete"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.AgentProfiles.Delete(ctx, fmtID))
		}},
		{covers: []string{"UserAPIKeysService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.UserAPIKeys.List(ctx))
		}},
		{covers: []string{"UserAPIKeysService.Put"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			var creds UserAPIKeyCredentials
			_ = creds.FromUserAPIKeyString("sk-test-0000")
			return one(c.UserAPIKeys.Put(ctx, PersonalAPIKeyProviderAnthropic, "", UserAPIKeyPut{Credentials: &creds}))
		}},
		{covers: []string{"UserAPIKeysService.Delete"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.UserAPIKeys.Delete(ctx, PersonalAPIKeyProviderAnthropic, ""))
		}},
		{covers: []string{"BusService.PostMessage"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Bus.PostMessage(ctx, fmtID, PostBusChannelMessageRequest{}, nil))
		}},
		{covers: []string{"BusService.ListMessages"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Bus.ListMessages(ctx, fmtID, nil))
		}},
		{covers: []string{"MachinesService.SendInboxMessage"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.SendInboxMessage(ctx, fmtID, SendMachineInboxMessageRequest{}, nil))
		}},
		{covers: []string{"MachinesService.ListInboxMessages"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.ListInboxMessages(ctx, fmtID, nil))
		}},
		{covers: []string{"MachinesService.AckInboxMessage"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.AckInboxMessage(ctx, fmtID, fmtID))
		}},
		{covers: []string{"MachinesService.DetachAgentSignIn"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.DetachAgentSignIn(ctx, fmtID, AgentCodex))
		}},
		{covers: []string{"MachinesService.RotateAgentSignIn"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.RotateAgentSignIn(ctx, fmtID, RotateMachineAgentSignInRequest{}, nil))
		}},
		{covers: []string{"AgentCredentialsService.Verify"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.AgentCredentials.Verify(ctx, fmtID, AgentCredentialVerifyRequest{}))
		}},
		{covers: []string{"ProjectsService.CopyAgentCredentials"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Projects.CopyAgentCredentials(ctx, fmtID, CopyAgentCredentialsRequest{}))
		}},
		{covers: []string{"ProjectsService.StartAgentLogin"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Projects.StartAgentLogin(ctx, fmtID, StartProjectAgentLoginRequest{}))
		}},
		{covers: []string{"ProjectsService.GetAgentLogin"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Projects.GetAgentLogin(ctx, fmtID, fmtID))
		}},
		{covers: []string{"ProjectsService.CancelAgentLogin"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Projects.CancelAgentLogin(ctx, fmtID, fmtID))
		}},
		{covers: []string{"ProjectsService.SubmitAgentLoginCode"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Projects.SubmitAgentLoginCode(ctx, fmtID, fmtID, SubmitProjectAgentLoginCodeRequest{}))
		}},
		{covers: []string{"AgentCredentialsService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.AgentCredentials.List(ctx))
		}},
		{covers: []string{"AgentCredentialsService.Put"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.AgentCredentials.Put(ctx, AgentClaudeCode, "experts", "sk-ant-oat01-plain-test-token"))
		}},
		{covers: []string{"AgentCredentialsService.Delete"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.AgentCredentials.Delete(ctx, AgentCodex, ""))
		}},
		{covers: []string{"ProviderKeysService.ListModalEnvironments"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.ProviderKeys.ListModalEnvironments(ctx, ModalEnvironmentsRequest{TokenID: Ptr("ak-0000"), TokenSecret: Ptr("as-0000")}))
		}},
		{covers: []string{"ImagesService.Register"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Images.Register(ctx, []ImageRegistration{{Provider: ImageRegistrationProviderDaytona, ProviderImageRef: "snap"}}, ImageCreate{}))
		}},
		{covers: []string{"MachinesService.Get"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.Get(ctx, fmtID))
		}},
		{covers: []string{"MachinesService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.List(ctx, nil))
		}},
		{covers: []string{"MachinesService.Update"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.Update(ctx, fmtID, MachineUpdate{}))
		}},
		{covers: []string{"MachinesService.Delete"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.Delete(ctx, fmtID))
		}},
		{covers: []string{"MachinesService.Exec"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.Exec(ctx, fmtID, exec))
		}},
		{covers: []string{"MachinesService.ExecBackground"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.ExecBackground(ctx, fmtID, exec))
		}},
		{covers: []string{"MachinesService.GetExec"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.GetExec(ctx, fmtID, fmtID, nil))
		}},
		{covers: []string{"MachinesService.KillExec"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.KillExec(ctx, fmtID, fmtID))
		}},
		{covers: []string{"MachinesService.WriteStdin"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Machines.WriteStdin(ctx, fmtID, fmtID, "data", true))
		}},
		{covers: []string{"MachinesService.GetPortAccess"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.GetPortAccess(ctx, fmtID, 8080))
		}},
		{covers: []string{"MachinesService.CreateSSHAccess"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.CreateSSHAccess(ctx, fmtID))
		}},
		{covers: []string{"MachinesService.UploadFile"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Machines.UploadFile(ctx, fmtID, "/tmp/f", []byte("x")))
		}},
		{covers: []string{"MachinesService.DownloadFile", "limitedBody.Read", "limitedBody.Close"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return download(c.Machines.DownloadFile(ctx, fmtID, "/tmp/f"))
		}},
		{covers: []string{"MachinesService.WaitRunning"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.WaitRunning(ctx, fmtID, nil))
		}},
		{covers: []string{"MachinesService.ExecStream", "ExecStream.Next", "ExecStream.Event", "ExecStream.Err", "ExecStream.Close"},
			run: func(ctx context.Context, c *Client) ([]any, error) {
				return drain(c.Machines.ExecStream(ctx, fmtID, exec))
			}},
		{covers: []string{"Machine.Exec"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Exec(ctx, exec))
		}},
		{covers: []string{"Machine.ExecStream"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return drain(handle(c).ExecStream(ctx, exec))
		}},
		{covers: []string{"Machine.ExecBackground"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).ExecBackground(ctx, exec))
		}},
		{covers: []string{"Machine.UploadFile"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			h := handle(c)
			return withHandle(h, h.UploadFile(ctx, "/tmp/f", []byte("x")))
		}},
		{covers: []string{"Machine.DownloadFile"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return download(handle(c).DownloadFile(ctx, "/tmp/f"))
		}},
		{covers: []string{"MachinesService.DownloadFileBytes"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.DownloadFileBytes(ctx, fmtID, "/tmp/f"))
		}},
		{covers: []string{"Machine.DownloadFileBytes"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).DownloadFileBytes(ctx, "/tmp/f"))
		}},
		{covers: []string{"Machine.Refresh"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			h := handle(c)
			return withHandle(h, h.Refresh(ctx))
		}},
		{covers: []string{"Machine.WaitRunning"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			h := handle(c)
			return withHandle(h, h.WaitRunning(ctx, nil))
		}},
		{covers: []string{"Machine.Delete"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			h := handle(c)
			return withHandle(h, h.Delete(ctx))
		}},
		{covers: []string{"Machine.Close"}, run: func(_ context.Context, c *Client) ([]any, error) {
			h := handle(c)
			return withHandle(h, h.Close())
		}},
		{covers: []string{"ImagesService.Create"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Images.Create(ctx, ImageCreate{}, nil))
		}},
		{covers: []string{"ImagesService.Get"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Images.Get(ctx, fmtID))
		}},
		{covers: []string{"ImagesService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Images.List(ctx, nil))
		}},
		{covers: []string{"ImagesService.Delete"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Images.Delete(ctx, fmtID))
		}},
		{covers: []string{"ImagesService.CreateBuildContext"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Images.CreateBuildContext(ctx, []byte("x")))
		}},
		{covers: []string{"ProjectsService.Create"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Projects.Create(ctx, ProjectCreate{}))
		}},
		{covers: []string{"ProjectsService.Get"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Projects.Get(ctx, fmtID))
		}},
		{covers: []string{"ProjectsService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Projects.List(ctx))
		}},
		{covers: []string{"ProjectsService.Update"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Projects.Update(ctx, fmtID, ProjectUpdate{}))
		}},
		{covers: []string{"ProjectsService.Delete"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Projects.Delete(ctx, fmtID))
		}},
		{covers: []string{"KeysService.Create"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Keys.Create(ctx, KeyCreate{}))
		}},
		{covers: []string{"KeysService.Get"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Keys.Get(ctx, fmtID))
		}},
		{covers: []string{"KeysService.GetCurrent"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Keys.GetCurrent(ctx))
		}},
		{covers: []string{"KeysService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Keys.List(ctx, nil))
		}},
		{covers: []string{"KeysService.Update"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Keys.Update(ctx, fmtID, KeyUpdate{}))
		}},
		{covers: []string{"KeysService.Revoke"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Keys.Revoke(ctx, fmtID))
		}},
		{covers: []string{"KeysService.Rotate"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Keys.Rotate(ctx, fmtID, KeyRotate{}))
		}},
		{covers: []string{"ProviderKeysService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.ProviderKeys.List(ctx))
		}},
		{covers: []string{"ProviderKeysService.Set"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.ProviderKeys.Set(ctx, ProviderSlug("modal"), ProviderKeyWrite{}))
		}},
		{covers: []string{"ProviderKeysService.Delete"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.ProviderKeys.Delete(ctx, ProviderSlug("modal")))
		}},
		{covers: []string{"ProviderKeysService.SetKey"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.ProviderKeys.SetKey(ctx, ProviderSlugAnthropic, "batch", NamedProviderKeyWrite{}))
		}},
		{covers: []string{"ProviderKeysService.UpdateKey"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.ProviderKeys.UpdateKey(ctx, ProviderSlugAnthropic, "batch", ProviderKeyUpdate{}))
		}},
		{covers: []string{"ProviderKeysService.DeleteKey"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.ProviderKeys.DeleteKey(ctx, ProviderSlugAnthropic, "batch"))
		}},
		{covers: []string{"ProviderKeysService.VerifyKey"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.ProviderKeys.VerifyKey(ctx, ProviderSlugAnthropic, "batch"))
		}},
		{covers: []string{"ProviderKeysService.Reorder"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.ProviderKeys.Reorder(ctx, ProviderSlugAnthropic, []string{"batch", "default"}))
		}},
		{covers: []string{"UsageService.Get"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Usage.Get(ctx, nil))
		}},
		{covers: []string{"UsageService.ListRequests"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Usage.ListRequests(ctx, nil))
		}},
		{covers: []string{"BudgetsService.Get"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Budgets.Get(ctx))
		}},
		{covers: []string{"BudgetsService.Set"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Budgets.Set(ctx, BudgetWrite{}))
		}},
		{covers: []string{"BudgetsService.Delete"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Budgets.Delete(ctx))
		}},
		{covers: []string{"BudgetsService.GetProject"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Budgets.GetProject(ctx, fmtID))
		}},
		{covers: []string{"BudgetsService.SetProject"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Budgets.SetProject(ctx, fmtID, BudgetWrite{}))
		}},
		{covers: []string{"BudgetsService.DeleteProject"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Budgets.DeleteProject(ctx, fmtID))
		}},
		{covers: []string{"BudgetsService.UpdateProjectNotificationChannel"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Budgets.UpdateProjectNotificationChannel(ctx, fmtID, BudgetNotificationChannelPatch{}))
		}},
		{covers: []string{"AuditLogsService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.AuditLogs.List(ctx, nil))
		}},
		{covers: []string{"MachinesService.PreviewRoute"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.PreviewRoute(ctx, MachineCreate{}))
		}},
		{covers: []string{"ProviderKeysService.Verify"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.ProviderKeys.Verify(ctx, ProviderSlugModal))
		}},
		{covers: []string{"UsageService.GetPricing"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Usage.GetPricing(ctx))
		}},
		{covers: []string{"UsageService.GetRetention"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Usage.GetRetention(ctx))
		}},
		{covers: []string{"UsageService.GetGeneration"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Usage.GetGeneration(ctx, fmtID))
		}},
		{covers: []string{"ProjectsService.ListMembers"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Projects.ListMembers(ctx, fmtID))
		}},
		{covers: []string{"ProjectsService.AddMember"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Projects.AddMember(ctx, fmtID, fmtID))
		}},
		{covers: []string{"ProjectsService.RemoveMember"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Projects.RemoveMember(ctx, fmtID, fmtID))
		}},
		{covers: []string{"ProjectsService.GetAlertPreferences"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Projects.GetAlertPreferences(ctx, fmtID))
		}},
		{covers: []string{"ProjectsService.SetAlertPreferences"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Projects.SetAlertPreferences(ctx, fmtID, ProjectAlertPreferencesWrite{Revision: "r0.c1", Overrides: []AlertOverride{}}))
		}},
		{covers: []string{"MembersService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Members.List(ctx))
		}},
		{covers: []string{"MembersService.Update"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Members.Update(ctx, fmtID, MemberUpdate{Role: RoleAdmin}))
		}},
		{covers: []string{"MembersService.Remove"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Members.Remove(ctx, fmtID))
		}},
		{covers: []string{"InvitesService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Invites.List(ctx))
		}},
		{covers: []string{"InvitesService.Create"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Invites.Create(ctx, InviteCreate{Email: "grace@example.com", Role: RoleMember}))
		}},
		{covers: []string{"InvitesService.Revoke"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Invites.Revoke(ctx, fmtID))
		}},
		{covers: []string{"InvitesService.Accept"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Invites.Accept(ctx, fmtID))
		}},
		{covers: []string{"InvitesService.Resend"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Invites.Resend(ctx, fmtID))
		}},
		{covers: []string{"InvitesService.GetLink"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Invites.GetLink(ctx, fmtID))
		}},
		{covers: []string{"MeService.Get"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Me.Get(ctx))
		}},
		{covers: []string{"MeService.GetPreferences"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Me.GetPreferences(ctx))
		}},
		{covers: []string{"MeService.SetPreferences"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Me.SetPreferences(ctx, UserPreferencesWrite{HomeLayout: map[string]any{}}))
		}},
		{covers: []string{"AccessRequestsService.Create"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.AccessRequests.Create(ctx, AccessRequestCreate{}))
		}},
		{covers: []string{"MachinesService.Fork"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.Fork(ctx, fmtID, MachineForkCreate{}, nil))
		}},
		{covers: []string{"Machine.Fork"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Fork(ctx, MachineForkCreate{}, nil))
		}},
		{covers: []string{"MachinesService.Recover"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.Recover(ctx, fmtID))
		}},
		{covers: []string{"Machine.Recover"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			h := handle(c)
			return withHandle(h, h.Recover(ctx))
		}},
		{covers: []string{"MachinesService.AttachAgentSignIn"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.AttachAgentSignIn(ctx, fmtID, AttachMachineAgentSignInRequest{Agent: AgentCodex}))
		}},
		{covers: []string{"Machine.AttachAgentSignIn"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			h := handle(c)
			return withHandle(h, h.AttachAgentSignIn(ctx, AttachMachineAgentSignInRequest{Agent: AgentCodex}))
		}},
		{covers: []string{"MachinesService.AttachMachineSecret"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.AttachMachineSecret(ctx, fmtID, AttachMachineSecretRequest{Name: "github"}))
		}},
		{covers: []string{"Machine.AttachMachineSecret"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			h := handle(c)
			return withHandle(h, h.AttachMachineSecret(ctx, AttachMachineSecretRequest{Name: "github"}))
		}},
		{covers: []string{"MachinesService.Logs"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.Logs(ctx, fmtID, nil))
		}},
		{covers: []string{"Machine.Logs"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Logs(ctx, nil))
		}},
		{covers: []string{"MachinesService.Metrics"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.Metrics(ctx, fmtID, nil))
		}},
		{covers: []string{"Machine.Metrics"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Metrics(ctx, nil))
		}},
		{covers: []string{"MachinesService.Status"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.Status(ctx, fmtID))
		}},
		{covers: []string{"Machine.GetStatus"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).GetStatus(ctx))
		}},
		{covers: []string{"MachinesService.ReloadVolumes"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Machines.ReloadVolumes(ctx, fmtID))
		}},
		{covers: []string{"Machine.ReloadVolumes"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(handle(c).ReloadVolumes(ctx))
		}},
		{covers: []string{"MachinesService.PublishPort"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.PublishPort(ctx, fmtID, 3000, PortPublishRequest{Public: true}))
		}},
		{covers: []string{"Machine.PublishPort"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).PublishPort(ctx, 3000, PortPublishRequest{Public: true}))
		}},
		{covers: []string{"MachinesService.UnpublishPort"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Machines.UnpublishPort(ctx, fmtID, 3000))
		}},
		{covers: []string{"Machine.UnpublishPort"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(handle(c).UnpublishPort(ctx, 3000))
		}},
		{covers: []string{"MachinesService.RevokeSSHAccess"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Machines.RevokeSSHAccess(ctx, fmtID))
		}},
		{covers: []string{"Machine.RevokeSSHAccess"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(handle(c).RevokeSSHAccess(ctx))
		}},
		{covers: []string{"MachinesService.ListFiles"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.ListFiles(ctx, fmtID, ListFilesParams{Path: "/tmp"}))
		}},
		{covers: []string{"Machine.ListFiles"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).ListFiles(ctx, ListFilesParams{Path: "/tmp"}))
		}},
		{covers: []string{"MachinesService.StatFile"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.StatFile(ctx, fmtID, "/tmp/f"))
		}},
		{covers: []string{"Machine.StatFile"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).StatFile(ctx, "/tmp/f"))
		}},
		{covers: []string{"MachinesService.DeleteFile"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Machines.DeleteFile(ctx, fmtID, "/tmp/d", true))
		}},
		{covers: []string{"Machine.DeleteFile"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(handle(c).DeleteFile(ctx, "/tmp/f", false))
		}},
		{covers: []string{"MachinesService.MoveFile"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Machines.MoveFile(ctx, fmtID, "/tmp/a", "/tmp/b", true))
		}},
		{covers: []string{"Machine.MoveFile"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(handle(c).MoveFile(ctx, "/tmp/a", "/tmp/b", false))
		}},
		{covers: []string{"MachinesService.CopyFile"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Machines.CopyFile(ctx, fmtID, "/tmp/a", "/tmp/b", true))
		}},
		{covers: []string{"Machine.CopyFile"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(handle(c).CopyFile(ctx, "/tmp/a", "/tmp/b", false))
		}},
		{covers: []string{"MachinesService.MakeDirectory"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Machines.MakeDirectory(ctx, fmtID, "/tmp/d"))
		}},
		{covers: []string{"Machine.MakeDirectory"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(handle(c).MakeDirectory(ctx, "/tmp/d"))
		}},
		{covers: []string{"MachinesService.RunCode"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.RunCode(ctx, fmtID, CodeRunRequest{Code: "print(1)", Language: CodeRunRequestLanguagePython}))
		}},
		{covers: []string{"Machine.RunCode"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).RunCode(ctx, CodeRunRequest{Code: "print(1)", Language: CodeRunRequestLanguagePython}))
		}},
		{covers: []string{"MachinesService.DesktopActions"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Machines.DesktopActions(ctx, fmtID, DesktopActionsRequest{Actions: []DesktopInput{{Type: DesktopInputTypeText, Text: Ptr("hi")}}}))
		}},
		{covers: []string{"Machine.DesktopActions"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).DesktopActions(ctx, DesktopActionsRequest{Actions: []DesktopInput{{Type: DesktopInputTypeKey, Keys: &[]string{"Enter"}}}}))
		}},
		{covers: []string{"NetworksService.Create"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Networks.Create(ctx, MachineNetworkCreate{Name: "mesh", Provider: MachineNetworkCreateProviderPrimeintellect}))
		}},
		{covers: []string{"NetworksService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Networks.List(ctx))
		}},
		{covers: []string{"NetworksService.Get"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Networks.Get(ctx, fmtID))
		}},
		{covers: []string{"NetworksService.Delete"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Networks.Delete(ctx, fmtID))
		}},
		{covers: []string{"EgressSecretsService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.EgressSecrets.List(ctx))
		}},
		{covers: []string{"EgressSecretsService.Put"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.EgressSecrets.Put(ctx, "github", EgressSecretPut{Hosts: []string{"api.github.com"}, Value: Ptr("Bearer plain-test-token")}))
		}},
		{covers: []string{"EgressSecretsService.Delete"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.EgressSecrets.Delete(ctx, "github"))
		}},
		{covers: []string{"MachineSecretsService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.MachineSecrets.List(ctx))
		}},
		{covers: []string{"MachineSecretsService.Put"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.MachineSecrets.Put(ctx, "github", MachineSecretPut{Kind: MachineSecretKindEnv, Target: "GH_TOKEN", Value: Ptr("mdw_test_00000000000000000000000000000000")}))
		}},
		{covers: []string{"MachineSecretsService.Delete"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.MachineSecrets.Delete(ctx, "github"))
		}},
		{covers: []string{"Page.NextPage", "Page.All", "Page.Pages"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			page := &Page[*Machine]{Data: []*Machine{c.Machines.handle(MachineObject{ID: fmtID})}, HasMore: true, NextCursor: Ptr("cur_0000"),
				fetch: func(ctx context.Context, cursor string) (*Page[*Machine], error) {
					return c.Machines.List(ctx, &ListMachinesParams{Cursor: &cursor})
				}}
			next, err := page.NextPage(ctx)
			vals := []any{page, next}
			for item, itemErr := range page.All(ctx) {
				vals = append(vals, item)
				if itemErr != nil {
					err = itemErr
				}
			}
			for p, pageErr := range page.Pages(ctx) {
				if p != nil {
					vals = append(vals, p)
				}
				if pageErr != nil {
					err = pageErr
				}
			}
			return vals, err
		}},
	}
}

func TestAuditLogValuesPrintHidden(t *testing.T) {
	var entry AuditLog
	raw := `{"id":"obj_0000","type":"project.updated","details":{"fields":["webhook_url"],"values":{"webhook_url":"hidden-plain-words"}}}`
	if err := json.Unmarshal([]byte(raw), &entry); err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{fmt.Sprint(entry), fmt.Sprintf("%+v", &entry), fmt.Sprintf("%#v", entry)} {
		if strings.Contains(out, "hidden-plain-words") || !strings.Contains(out, `"webhook_url":"[redacted]"`) {
			t.Fatalf("the values of details print hidden, with their keys: %s", out)
		}
	}
}

// resultSkips are the exported functions and methods that return a value and
// are not in publicCalls, each with the reason. Formatters (Error, String,
// GoString, Format, MarshalJSON) are left out by name: the sinks lint lists
// and checks each one.
var resultSkips = map[string]string{
	"Ptr":                         "returns a pointer to the caller's own value",
	"NullableValue":               "returns the caller's own value as a Nullable",
	"Null":                        "returns a Nullable that is null",
	"IsBadRequest":                "returns a bool",
	"IsAuthentication":            "returns a bool",
	"IsPermissionDenied":          "returns a bool",
	"IsNotFound":                  "returns a bool",
	"IsConflict":                  "returns a bool",
	"IsUnprocessable":             "returns a bool",
	"IsRateLimited":               "returns a bool",
	"IsInternalServer":            "returns a bool",
	"WithAPIKey":                  "returns an Option, a func that fmt prints as an address",
	"WithBaseURL":                 "returns an Option",
	"WithAllowInsecureHTTP":       "returns an Option",
	"WithHTTPClient":              "returns an Option",
	"WithMaxRetries":              "returns an Option",
	"WithTimeout":                 "returns an Option",
	"WithMaxResponseBytes":        "returns an Option",
	"WithMaxDownloadBytes":        "returns an Option",
	"WithSessionToken":            "returns an Option",
	"WithDefaultHeader":           "returns an Option",
	"ConnectionError.Unwrap":      "returns the raw cause on purpose; the README says not to log it",
	"TimeoutError.Unwrap":         "returns the raw cause on purpose; the README says not to log it",
	"StreamError.Unwrap":          "returns the sanitized *Error; TestEveryErrorTypePrintsAndMarshalsSafely prints it",
	"FeatureDisabledError.Unwrap": "returns the sanitized *Error of the 403",
	"buildError.Unwrap":           "returns the builder's error, which holds no request value",
	"cancelOnClose.Close":         "inside limitedBody and ExecStream, which translate its error",
	"cancelOnClose.Read":          "inside limitedBody, ExecStream and readBounded, which translate its error",
	"WithIdempotencyKey":          "returns a RequestOption, a func that fmt prints as an address",
	"WithHeader":                  "returns a RequestOption",
	"WithRequestTimeout":          "returns a RequestOption",
	"WithRequestMaxRetries":       "returns a RequestOption",
	"WithRequestID":               "returns a RequestOption",
	"WithArchive":                 "returns a RequestOption",
	"Page.HasNextPage":            "returns a bool",
	"redirectGuard.RoundTrip":     "inside the client's own http.Client; no caller receives it",
}

func TestEveryPublicResultPrintsWithoutTheKey(t *testing.T) {
	ctx := context.Background()
	for _, failing := range []bool{false, true} {
		c := formatClient(t, failing)
		for _, call := range publicCalls() {
			name := fmt.Sprintf("%s (failing %t)", call.covers[0], failing)
			vals, err := call.run(ctx, c)
			switch {
			case failing && !call.local && err == nil:
				t.Errorf("%s: no error from a 400", name)
			case (!failing || call.local) && err != nil:
				t.Errorf("%s: %v", name, err)
			}
			for i, v := range vals {
				checkFormats(t, fmt.Sprintf("%s result %d", name, i), v)
			}
			if err != nil {
				checkFormats(t, name+" error", err)
			}
		}
	}
}

// checkFormats prints v, and the value or pointer form of it, with every
// verb. Each form must have a Format, unless it is a plain string, bool or
// number, or an error from the standard library that wraps an SDK error.
func checkFormats(t *testing.T, name string, v any) {
	t.Helper()
	rv := reflect.ValueOf(v)
	if !rv.IsValid() {
		return
	}
	switch rv.Kind() {
	case reflect.Pointer:
		if rv.IsNil() {
			return
		}
		checkOne(t, name, v)
		checkOne(t, name+" by value", rv.Elem().Interface())
	case reflect.Slice:
		checkOne(t, name, v)
		if rv.Type().Elem().Kind() == reflect.Uint8 {
			return // file content, checked whole above
		}
		for i := 0; i < rv.Len(); i++ {
			checkFormats(t, fmt.Sprintf("%s[%d]", name, i), rv.Index(i).Interface())
		}
	case reflect.Interface, reflect.Func:
		t.Errorf("%s: unexpected %T", name, v)
	default:
		checkOne(t, name, v)
		ptr := reflect.New(rv.Type())
		ptr.Elem().Set(rv)
		checkOne(t, name+" by pointer", ptr.Interface())
	}
}

func checkOne(t *testing.T, name string, v any) {
	t.Helper()
	if _, ok := v.(fmt.Formatter); !ok && !plainValue(v) {
		t.Errorf("%s: %T has no Format", name, v)
	}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
		if out := fmt.Sprintf(verb, v); strings.Contains(out, testKey) {
			t.Errorf("%s printed the key with %s: %s", name, verb, out)
		}
	}
}

func plainValue(v any) bool {
	switch reflect.Indirect(reflect.ValueOf(v)).Kind() {
	case reflect.String, reflect.Bool, reflect.Int, reflect.Int64, reflect.Float64, reflect.Slice:
		return true
	}
	if err, ok := v.(error); ok {
		var formatted fmt.Formatter
		return errors.As(err, &formatted) || errors.Is(err, ErrInvalidParam) || errors.Is(err, ErrResponseTooLarge)
	}
	return false
}

// TestPublicCallsCoverEveryResult lists every exported function and method of
// the package that returns a value, by reading the source, and checks it
// against publicCalls and resultSkips, both ways.
func TestPublicCallsCoverEveryResult(t *testing.T) {
	s := newScanner(t, ".")
	found := map[string]bool{}
	for _, rel := range s.order {
		f := s.files[rel]
		if strings.Contains(rel, "/") || f.Name.Name != "meadow" {
			continue
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !fn.Name.IsExported() || fn.Type.Results == nil || (fn.Recv != nil && formatterNames[fn.Name.Name]) {
				continue
			}
			name := fn.Name.Name
			if r := recvName(fn); r != "" {
				name = r + "." + name
			}
			found[name] = true
		}
	}
	listed := map[string]bool{}
	for _, call := range publicCalls() {
		for _, name := range call.covers {
			listed[name] = true
		}
	}
	var missing, stale []string
	for name := range found {
		if !listed[name] && resultSkips[name] == "" {
			missing = append(missing, name)
		}
	}
	for name := range listed {
		if !found[name] {
			stale = append(stale, name)
		}
	}
	for name := range resultSkips {
		if !found[name] || listed[name] {
			stale = append(stale, name)
		}
	}
	sort.Strings(missing)
	sort.Strings(stale)
	for _, name := range missing {
		t.Errorf("%s returns a value and is not in publicCalls or resultSkips", name)
	}
	for _, name := range stale {
		t.Errorf("%s is listed in publicCalls or resultSkips but is not an exported function that returns a value, or is in both", name)
	}
}
