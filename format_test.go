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
			if strings.HasSuffix(r.URL.Path, "/code") {
				_, _ = io.WriteString(w, "event: stdout\ndata: \"hi\"\n\nevent: result\ndata: {\"main\":true,\"text\":\"42\"}\n\nevent: error\ndata: {\"name\":\"E\",\"value\":\"v\",\"traceback\":\"t\"}\n\nevent: done\ndata: {\"duration_ms\":5}\n\n")
				return
			}
			if strings.HasSuffix(r.URL.Path, "/files/watch") {
				_, _ = io.WriteString(w, "event: ready\ndata: {\"path\":\"/w\",\"entries\":1}\n\nevent: created\ndata: {\"name\":\"a\",\"path\":\"/w/a\",\"type\":\"file\"}\n\nevent: end\ndata: {\"reason\":\"idle_timeout\"}\n\n")
				return
			}
			_, _ = io.WriteString(w, "event: stdout\ndata: \"hi\"\n\nevent: exit\ndata: {\"exit_code\":0}\n\n")
		case "application/octet-stream":
			_, _ = io.WriteString(w, "file content")
		default:
			if r.URL.Path == "/v1/generation" { // data is one object, not a list
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{"data":{"id":%q,"key_id":%q}}`, fmtID, fmtID)
				return
			}
			if r.Method == http.MethodPost && r.URL.Path == "/v1/sandboxes" && strings.Contains(string(sent), `"count"`) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{"object":"list","data":[{"index":0,"sandbox":{"id":%q,"status":"running"}}]}`, fmtID)
				return
			}
			if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/fork") && strings.HasPrefix(r.URL.Path, "/v1/sandboxes/") {
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{"object":"list","source_sandbox_id":%q,"data":[{"index":0,"sandbox":{"id":%q,"status":"running"}}]}`, fmtID, fmtID)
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

// firstErr returns the first error that is not nil: an errors.Join value
// has no Format of its own.
func firstErr(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func watchAll(w *FileWatch, err error) ([]any, error) {
	if err != nil {
		return nil, err
	}
	vals := []any{w}
	for w.Next() {
		vals = append(vals, w.Event())
	}
	if err := w.Err(); err != nil {
		return vals, err
	}
	return append(vals, w), w.Close()
}

func withHandle(h *Sandbox, err error) ([]any, error) { return []any{h}, err }

func publicCalls() []publicCall { return append(firstPublicCalls(), morePublicCalls()...) }

func firstPublicCalls() []publicCall {
	exec := ExecRequest{Command: Shell("true")}
	handle := func(c *Client) *Sandbox { return c.Sandboxes.handle(SandboxObject{ID: fmtID}) }
	return []publicCall{
		{covers: []string{"NewClient", "Client.BaseURL"}, local: true, run: func(_ context.Context, c *Client) ([]any, error) {
			return []any{c, c.BaseURL(), c.Sandboxes, c.Images, c.Projects, c.Keys, c.ProviderKeys, c.Usage, c.Budgets, c.AuditLogs, c.Members, c.Invites, c.Me, c.AccessRequests,
				c.Snapshots, c.Volumes, c.Providers, c.AgentCredentials, c.Sidecars, c.Code, c.Recordings, c.Accessibility, c.Networks,
				c.EgressSecrets, c.MCPSecrets, c.ProviderTemplates, c.ProviderWebhooks}, nil
		}},
		{covers: []string{"Shell", "Argv", "GPU", "GPUs"}, local: true, run: func(context.Context, *Client) ([]any, error) {
			return []any{Shell("echo hi"), Argv("echo", "hi"), GPU("H100"), GPUs(2, "H100", "A100")}, nil
		}},
		{covers: []string{"SandboxesService.Create"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.Create(ctx, SandboxCreate{}, nil))
		}},
		{covers: []string{"SandboxesService.CreateBatch"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.CreateBatch(ctx, 2, SandboxCreate{}, nil))
		}},
		{covers: []string{"SandboxesService.Pause"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.Pause(ctx, fmtID, &SandboxPauseRequest{Force: Ptr(true)}))
		}},
		{covers: []string{"SandboxesService.Resume"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.Resume(ctx, fmtID, &SandboxResumeRequest{Reboot: Ptr(true)}))
		}},
		{covers: []string{"SandboxesService.Snapshot"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.Snapshot(ctx, fmtID, SnapshotCreate{}, nil))
		}},
		{covers: []string{"SandboxesService.GetDesktopScreen"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.GetDesktopScreen(ctx, fmtID))
		}},
		{covers: []string{"SandboxesService.GetDesktopStream"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.GetDesktopStream(ctx, fmtID, &GetDesktopStreamParams{ViewOnly: Ptr(true)}))
		}},
		{covers: []string{"Sandbox.GetDesktopStream"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).GetDesktopStream(ctx, nil))
		}},
		{covers: []string{"SandboxesService.SendDesktopInput"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Sandboxes.SendDesktopInput(ctx, fmtID, DesktopInput{Type: DesktopInputTypeText, Text: Ptr("hi")}))
		}},
		{covers: []string{"Sandbox.Pause"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			h := handle(c)
			return withHandle(h, h.Pause(ctx, nil))
		}},
		{covers: []string{"Sandbox.Resume"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			h := handle(c)
			return withHandle(h, h.Resume(ctx, nil))
		}},
		{covers: []string{"Sandbox.Snapshot"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Snapshot(ctx, SnapshotCreate{}, nil))
		}},
		{covers: []string{"Sandbox.GetDesktopScreen"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).GetDesktopScreen(ctx))
		}},
		{covers: []string{"Sandbox.SendDesktopInput"}, run: func(ctx context.Context, c *Client) ([]any, error) {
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
		{covers: []string{"SandboxesService.Get"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.Get(ctx, fmtID))
		}},
		{covers: []string{"SandboxesService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.List(ctx, nil))
		}},
		{covers: []string{"SandboxesService.Update"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.Update(ctx, fmtID, SandboxUpdate{}))
		}},
		{covers: []string{"SandboxesService.Delete"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.Delete(ctx, fmtID))
		}},
		{covers: []string{"SandboxesService.Exec"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.Exec(ctx, fmtID, exec))
		}},
		{covers: []string{"SandboxesService.ExecBackground"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.ExecBackground(ctx, fmtID, exec))
		}},
		{covers: []string{"SandboxesService.GetExec"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.GetExec(ctx, fmtID, fmtID, nil))
		}},
		{covers: []string{"SandboxesService.KillExec"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.KillExec(ctx, fmtID, fmtID))
		}},
		{covers: []string{"SandboxesService.WriteStdin"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Sandboxes.WriteStdin(ctx, fmtID, fmtID, "data", true))
		}},
		{covers: []string{"SandboxesService.GetPortAccess"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.GetPortAccess(ctx, fmtID, 8080))
		}},
		{covers: []string{"SandboxesService.CreateSSHAccess"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.CreateSSHAccess(ctx, fmtID, &SSHAccessRequest{TTLSeconds: Ptr(600)}))
		}},
		{covers: []string{"SandboxesService.UploadFile"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Sandboxes.UploadFile(ctx, fmtID, "/tmp/f", []byte("x")))
		}},
		{covers: []string{"SandboxesService.DownloadFile", "limitedBody.Read", "limitedBody.Close"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return download(c.Sandboxes.DownloadFile(ctx, fmtID, "/tmp/f"))
		}},
		{covers: []string{"Client.OpenAIBaseURL", "Client.AnthropicBaseURL", "Client.GoogleBaseURL"}, local: true, run: func(_ context.Context, c *Client) ([]any, error) {
			h := handle(c)
			return []any{c.OpenAIBaseURL(), c.AnthropicBaseURL(), c.GoogleBaseURL(), c.Files, c.Models, h.Files, h.Ports,
				h.Sidecars, h.Code, h.Recordings, h.Accessibility, h.Mounts, h.SSH}, nil
		}},
		{covers: []string{"ExecStream.Wait"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			st, err := c.Sandboxes.ExecStream(ctx, fmtID, exec, WithCheck(), WithStdout(func(string) {}), WithStderr(func(string) {}))
			if err != nil {
				return nil, err
			}
			return one(st.Wait())
		}},
		{covers: []string{"FilesService.Watch", "FileWatch.Next", "FileWatch.Event", "FileWatch.Err", "FileWatch.Close"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return watchAll(c.Files.Watch(ctx, fmtID, WatchFilesParams{Path: "/w"}))
		}},
		{covers: []string{"SandboxFiles.Watch"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return watchAll(handle(c).Files.Watch(ctx, WatchFilesParams{Path: "/w"}))
		}},
		{covers: []string{"FilesService.Write", "FilesService.Upload", "FilesService.UploadTar", "FilesService.Mkdir", "FilesService.Move",
			"FilesService.Delete", "FilesService.Chmod", "FilesService.SetPermissions", "FilesService.Symlink", "FilesService.Copy"},
			run: func(ctx context.Context, c *Client) ([]any, error) {
				return none(firstErr(
					c.Files.Write(ctx, fmtID, "/f", []byte("x")),
					c.Files.Upload(ctx, fmtID, "/f", strings.NewReader("x")),
					c.Files.UploadTar(ctx, fmtID, "/d", strings.NewReader("x")),
					c.Files.Mkdir(ctx, fmtID, "/d"),
					c.Files.Move(ctx, fmtID, MoveFileParams{Path: "/a", To: "/b"}),
					c.Files.Delete(ctx, fmtID, DeleteFileParams{Path: "/a"}),
					c.Files.Chmod(ctx, fmtID, ChmodFileParams{Path: "/a", Mode: "0644"}),
					c.Files.SetPermissions(ctx, fmtID, FilePermissionsRequest{Path: "/a"}),
					c.Files.Symlink(ctx, fmtID, FileSymlinkRequest{Path: "/l", Target: "/a"}),
					c.Files.Copy(ctx, fmtID, FileCopyRequest{Path: "/a", To: "/b"}),
				))
			}},
		{covers: []string{"SandboxFiles.Write", "SandboxFiles.Upload", "SandboxFiles.UploadTar", "SandboxFiles.Mkdir", "SandboxFiles.Move",
			"SandboxFiles.Delete", "SandboxFiles.Chmod", "SandboxFiles.SetPermissions", "SandboxFiles.Symlink", "SandboxFiles.Copy"},
			run: func(ctx context.Context, c *Client) ([]any, error) {
				f := handle(c).Files
				return none(firstErr(
					f.Write(ctx, "/f", []byte("x")),
					f.Upload(ctx, "/f", strings.NewReader("x")),
					f.UploadTar(ctx, "/d", strings.NewReader("x")),
					f.Mkdir(ctx, "/d"),
					f.Move(ctx, MoveFileParams{Path: "/a", To: "/b"}),
					f.Delete(ctx, DeleteFileParams{Path: "/a"}),
					f.Chmod(ctx, ChmodFileParams{Path: "/a", Mode: "0644"}),
					f.SetPermissions(ctx, FilePermissionsRequest{Path: "/a"}),
					f.Symlink(ctx, FileSymlinkRequest{Path: "/l", Target: "/a"}),
					f.Copy(ctx, FileCopyRequest{Path: "/a", To: "/b"}),
				))
			}},
		{covers: []string{"FilesService.Download"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return download(c.Files.Download(ctx, fmtID, "/f"))
		}},
		{covers: []string{"FilesService.DownloadTar"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return download(c.Files.DownloadTar(ctx, fmtID, "/d"))
		}},
		{covers: []string{"SandboxFiles.Download"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return download(handle(c).Files.Download(ctx, "/f"))
		}},
		{covers: []string{"SandboxFiles.DownloadTar"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return download(handle(c).Files.DownloadTar(ctx, "/d"))
		}},
		{covers: []string{"FilesService.Read"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Files.Read(ctx, fmtID, "/f"))
		}},
		{covers: []string{"SandboxFiles.Read"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Files.Read(ctx, "/f"))
		}},
		{covers: []string{"FilesService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Files.List(ctx, fmtID, ListFilesParams{Path: "/"}))
		}},
		{covers: []string{"SandboxFiles.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Files.List(ctx, ListFilesParams{Path: "/"}))
		}},
		{covers: []string{"FilesService.Stat"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Files.Stat(ctx, fmtID, "/f"))
		}},
		{covers: []string{"SandboxFiles.Stat"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Files.Stat(ctx, "/f"))
		}},
		{covers: []string{"FilesService.SearchContents"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Files.SearchContents(ctx, fmtID, SearchFileContentsParams{Path: "/", Query: "x"}))
		}},
		{covers: []string{"SandboxFiles.SearchContents"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Files.SearchContents(ctx, SearchFileContentsParams{Path: "/", Query: "x"}))
		}},
		{covers: []string{"FilesService.Search"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Files.Search(ctx, fmtID, FileSearchRequest{Path: "/", Pattern: Ptr("*.go")}))
		}},
		{covers: []string{"SandboxFiles.Search"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Files.Search(ctx, FileSearchRequest{Path: "/", Pattern: Ptr("*.go")}))
		}},
		{covers: []string{"FilesService.Find"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Files.Find(ctx, fmtID, FileFindRequest{Path: "/", Query: "x"}))
		}},
		{covers: []string{"SandboxFiles.Find"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Files.Find(ctx, FileFindRequest{Path: "/", Query: "x"}))
		}},
		{covers: []string{"FilesService.Replace"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Files.Replace(ctx, fmtID, FileReplaceRequest{Files: []string{"/a"}, Pattern: "x", NewValue: "y"}))
		}},
		{covers: []string{"SandboxFiles.Replace"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Files.Replace(ctx, FileReplaceRequest{Files: []string{"/a"}, Pattern: "x", NewValue: "y"}))
		}},
		{covers: []string{"FilesService.WriteMany"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Files.WriteMany(ctx, fmtID, FileBulkWriteRequest{Files: []FileBulkWriteEntry{{Path: "/a", Content: Ptr("x")}}}))
		}},
		{covers: []string{"SandboxFiles.WriteMany"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Files.WriteMany(ctx, FileBulkWriteRequest{Files: []FileBulkWriteEntry{{Path: "/a", Content: Ptr("x")}}}))
		}},
		{covers: []string{"FilesService.ReadMany"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Files.ReadMany(ctx, fmtID, FileBulkReadRequest{Paths: []string{"/a"}}))
		}},
		{covers: []string{"SandboxFiles.ReadMany"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Files.ReadMany(ctx, FileBulkReadRequest{Paths: []string{"/a"}}))
		}},
		{covers: []string{"FilesService.SignLink"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Files.SignLink(ctx, fmtID, FileLinkRequest{Path: "/a", Operation: FileLinkRequestOperationRead}))
		}},
		{covers: []string{"SandboxFiles.SignLink"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Files.SignLink(ctx, FileLinkRequest{Path: "/a", Operation: FileLinkRequestOperationRead}))
		}},
		{covers: []string{"FilesService.RevokeLinks"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Files.RevokeLinks(ctx, fmtID))
		}},
		{covers: []string{"SandboxFiles.RevokeLinks"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Files.RevokeLinks(ctx))
		}},
		{covers: []string{"ModelsService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Models.List(ctx))
		}},
		{covers: []string{"ModelsService.Get"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Models.Get(ctx, "claude-haiku-4-5"))
		}},
		{covers: []string{"ModelsService.ListGemini"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Models.ListGemini(ctx, nil))
		}},
		{covers: []string{"ModelsService.GetGemini"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Models.GetGemini(ctx, "gemini-3.1-flash-lite-preview"))
		}},
		{covers: []string{"SandboxesService.PublishPort"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.PublishPort(ctx, fmtID, 8080, PortPublishRequest{Public: true}))
		}},
		{covers: []string{"SandboxesService.UnpublishPort"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(c.Sandboxes.UnpublishPort(ctx, fmtID, 8080))
		}},
		{covers: []string{"SandboxesService.ListExecPorts"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.ListExecPorts(ctx, fmtID, fmtID))
		}},
		{covers: []string{"SandboxesService.GetDesktopScreenRegion"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.GetDesktopScreenRegion(ctx, fmtID, GetDesktopScreenParams{X: Ptr(0), Y: Ptr(0), Width: Ptr(10), Height: Ptr(10)}))
		}},
		{covers: []string{"SandboxPorts.Get"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Ports.Get(ctx, 8080))
		}},
		{covers: []string{"SandboxPorts.Publish"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Ports.Publish(ctx, 8080, PortPublishRequest{}))
		}},
		{covers: []string{"SandboxPorts.Unpublish"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return none(handle(c).Ports.Unpublish(ctx, 8080))
		}},
		{covers: []string{"SandboxPorts.ListForExec"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Ports.ListForExec(ctx, fmtID))
		}},
		{covers: []string{"SandboxesService.WaitRunning"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.WaitRunning(ctx, fmtID, nil))
		}},
		{covers: []string{"SandboxesService.ExecStream", "ExecStream.Next", "ExecStream.Event", "ExecStream.Err", "ExecStream.Close"},
			run: func(ctx context.Context, c *Client) ([]any, error) {
				return drain(c.Sandboxes.ExecStream(ctx, fmtID, exec))
			}},
		{covers: []string{"Sandbox.Exec"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).Exec(ctx, exec))
		}},
		{covers: []string{"Sandbox.ExecStream"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return drain(handle(c).ExecStream(ctx, exec))
		}},
		{covers: []string{"Sandbox.ExecBackground"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).ExecBackground(ctx, exec))
		}},
		{covers: []string{"Sandbox.UploadFile"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			h := handle(c)
			return withHandle(h, h.UploadFile(ctx, "/tmp/f", []byte("x")))
		}},
		{covers: []string{"Sandbox.DownloadFile"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return download(handle(c).DownloadFile(ctx, "/tmp/f"))
		}},
		{covers: []string{"SandboxesService.DownloadFileBytes"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.DownloadFileBytes(ctx, fmtID, "/tmp/f"))
		}},
		{covers: []string{"Sandbox.DownloadFileBytes"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(handle(c).DownloadFileBytes(ctx, "/tmp/f"))
		}},
		{covers: []string{"Sandbox.Refresh"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			h := handle(c)
			return withHandle(h, h.Refresh(ctx))
		}},
		{covers: []string{"Sandbox.WaitRunning"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			h := handle(c)
			return withHandle(h, h.WaitRunning(ctx, nil))
		}},
		{covers: []string{"Sandbox.Delete"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			h := handle(c)
			return withHandle(h, h.Delete(ctx))
		}},
		{covers: []string{"Sandbox.Close"}, run: func(_ context.Context, c *Client) ([]any, error) {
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
		{covers: []string{"AuditLogsService.List"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.AuditLogs.List(ctx, nil))
		}},
		{covers: []string{"SandboxesService.PreviewRoute"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			return one(c.Sandboxes.PreviewRoute(ctx, SandboxCreate{}))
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
		{covers: []string{"Page.NextPage", "Page.All", "Page.Pages"}, run: func(ctx context.Context, c *Client) ([]any, error) {
			page := &Page[*Sandbox]{Data: []*Sandbox{c.Sandboxes.handle(SandboxObject{ID: fmtID})}, HasMore: true, NextCursor: Ptr("cur_0000"),
				fetch: func(ctx context.Context, cursor string) (*Page[*Sandbox], error) {
					return c.Sandboxes.List(ctx, &ListSandboxesParams{Cursor: &cursor})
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
	"WithCheck":                   "returns a RequestOption",
	"WithStdout":                  "returns a RequestOption",
	"WithStderr":                  "returns a RequestOption",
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
