package meadow

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

const sbx = "sbx_0000000000000000000000a1"

// sameQuery reports whether two query strings hold the same values, in any
// order.
func sameQuery(a, b string) bool {
	qa, errA := url.ParseQuery(a)
	qb, errB := url.ParseQuery(b)
	return errA == nil && errB == nil && qa.Encode() == qb.Encode()
}

func jsonReply(body string) func(w http.ResponseWriter) { return reply(200, body) }

func sseReply(body string) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, body)
	}
}

// TestProvidersListReadsTheSpecExample decodes the providers list the spec
// documents. The Python SDK raised KeyError on it; this keeps the Go client
// reading the shape the API sends: {"providers": [...], "capabilities": [...]}.
func TestProvidersListReadsTheSpecExample(t *testing.T) {
	body := specExample(t, "get", "/v1/providers", "200", "application/json", "")
	f, c := newFakeAPI(t, jsonReply(body))
	got, err := c.Providers.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if f.calls[0].Method != "GET" || f.calls[0].Path != "/v1/providers" {
		t.Fatalf("sent %s %s", f.calls[0].Method, f.calls[0].Path)
	}
	if len(got.Providers) != 2 || got.Providers[0].ID != "daytona" || got.Providers[0].Access != ProviderAccessDirect ||
		got.Providers[1].ID != "modal" || len(got.Providers[1].Configurations) != 2 ||
		got.Providers[1].Configurations[1].Isolation != "vm" {
		t.Fatalf("providers: %+v", got.Providers)
	}
	caps := got.Providers[0].Configurations[0].Capabilities
	if len(caps) == 0 || caps[0] != "pause" || len(got.Capabilities) != 1 || got.Capabilities[0].Name != "pause" {
		t.Fatalf("capabilities: %v %+v", caps, got.Capabilities)
	}
}

// TestFileOperationsSendTheSpecRoutes checks the method, path, query and
// body of every file operation.
func TestFileOperationsSendTheSpecRoutes(t *testing.T) {
	ctx := context.Background()
	empty := func(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) }
	obj := jsonReply(`{"object":"list","data":[]}`)
	cases := []struct {
		name                string
		reply               func(http.ResponseWriter)
		run                 func(f *SandboxFiles) error
		method, path, query string
		body                string
	}{
		{"Write", empty, func(f *SandboxFiles) error { return f.Write(ctx, "/a b", []byte("hi")) },
			"PUT", "/files", "path=%2Fa+b", "hi"},
		{"Upload", empty, func(f *SandboxFiles) error { return f.Upload(ctx, "/a", strings.NewReader("streamed")) },
			"PUT", "/files", "path=%2Fa", "streamed"},
		{"UploadTar", empty, func(f *SandboxFiles) error { return f.UploadTar(ctx, "/d", strings.NewReader("tar")) },
			"PUT", "/files", "archive=tar&path=%2Fd", "tar"},
		{"Stat", jsonReply(`{"name":"a"}`), func(f *SandboxFiles) error { _, err := f.Stat(ctx, "/a"); return err },
			"GET", "/files/stat", "path=%2Fa", ""},
		{"Mkdir", empty, func(f *SandboxFiles) error { return f.Mkdir(ctx, "/d") },
			"POST", "/files/mkdir", "path=%2Fd", ""},
		{"Move", empty, func(f *SandboxFiles) error {
			return f.Move(ctx, MoveFileParams{Path: "/a", To: "/b", Overwrite: Ptr(true)})
		}, "POST", "/files/move", "overwrite=true&path=%2Fa&to=%2Fb", ""},
		{"Delete", empty, func(f *SandboxFiles) error { return f.Delete(ctx, DeleteFileParams{Path: "/d", Recursive: Ptr(true)}) },
			"DELETE", "/files", "path=%2Fd&recursive=true", ""},
		{"Chmod", empty, func(f *SandboxFiles) error { return f.Chmod(ctx, ChmodFileParams{Path: "/a", Mode: "0755"}) },
			"POST", "/files/chmod", "mode=0755&path=%2Fa", ""},
		{"SetPermissions", empty, func(f *SandboxFiles) error {
			return f.SetPermissions(ctx, FilePermissionsRequest{Path: "/a", Owner: Ptr("app")})
		}, "POST", "/files/permissions", "", `{"owner":"app","path":"/a"}`},
		{"Symlink", empty, func(f *SandboxFiles) error { return f.Symlink(ctx, FileSymlinkRequest{Path: "/l", Target: "/a"}) },
			"POST", "/files/symlink", "", `{"path":"/l","target":"/a"}`},
		{"Copy", empty, func(f *SandboxFiles) error { return f.Copy(ctx, FileCopyRequest{Path: "/a", To: "/b"}) },
			"POST", "/files/copy", "", `{"path":"/a","to":"/b"}`},
		{"SearchContents", obj, func(f *SandboxFiles) error {
			_, err := f.SearchContents(ctx, SearchFileContentsParams{Path: "/", Query: "TODO"})
			return err
		}, "GET", "/files/search", "path=%2F&query=TODO", ""},
		{"Search", obj, func(f *SandboxFiles) error {
			_, err := f.Search(ctx, FileSearchRequest{Path: "/", Pattern: Ptr("*.go")})
			return err
		}, "POST", "/files/search", "", `{"path":"/","pattern":"*.go"}`},
		{"Find", obj, func(f *SandboxFiles) error {
			_, err := f.Find(ctx, FileFindRequest{Path: "/", Query: "x"})
			return err
		}, "POST", "/files/find", "", `{"path":"/","query":"x"}`},
		{"Replace", obj, func(f *SandboxFiles) error {
			_, err := f.Replace(ctx, FileReplaceRequest{Files: []string{"/a"}, Pattern: "x", NewValue: "y"})
			return err
		}, "POST", "/files/replace", "", `{"files":["/a"],"new_value":"y","pattern":"x"}`},
		{"WriteMany", obj, func(f *SandboxFiles) error {
			_, err := f.WriteMany(ctx, FileBulkWriteRequest{Files: []FileBulkWriteEntry{{Path: "/a", Content: Ptr("x")}}})
			return err
		}, "POST", "/files/bulk-write", "", `{"files":[{"content":"x","path":"/a"}]}`},
		{"ReadMany", obj, func(f *SandboxFiles) error {
			_, err := f.ReadMany(ctx, FileBulkReadRequest{Paths: []string{"/a"}})
			return err
		}, "POST", "/files/bulk-read", "", `{"paths":["/a"]}`},
		{"SignLink", jsonReply(`{"url":"https://x.example/t"}`), func(f *SandboxFiles) error {
			_, err := f.SignLink(ctx, FileLinkRequest{Path: "/a", Operation: FileLinkRequestOperationRead})
			return err
		}, "POST", "/files/sign", "", `{"operation":"read","path":"/a"}`},
		{"RevokeLinks", jsonReply(`{"revoked":2}`), func(f *SandboxFiles) error { _, err := f.RevokeLinks(ctx); return err },
			"DELETE", "/files/sign", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, c := newFakeAPI(t, tc.reply)
			sandbox := c.Sandboxes.handle(SandboxObject{ID: sbx})
			if err := tc.run(sandbox.Files); err != nil {
				t.Fatal(err)
			}
			got := f.calls[0]
			want := "/v1/sandboxes/" + sbx + tc.path
			if got.Method != tc.method || got.Path != want || !sameQuery(got.Query, tc.query) || got.Body != tc.body {
				t.Fatalf("sent %s %s?%s %q, want %s %s?%s %q", got.Method, got.Path, got.Query, got.Body, tc.method, want, tc.query, tc.body)
			}
		})
	}
}

func TestFilesReadAndOldAliasesAgree(t *testing.T) {
	ctx := context.Background()
	file := func(w http.ResponseWriter) { _, _ = io.WriteString(w, "content") }
	f, c := newFakeAPI(t, file, file, file, file)
	sandbox := c.Sandboxes.handle(SandboxObject{ID: sbx})
	a, err1 := sandbox.Files.Read(ctx, "/f")
	b, err2 := sandbox.DownloadFileBytes(ctx, "/f")
	d, err3 := c.Sandboxes.DownloadFileBytes(ctx, sbx, "/f")
	r, err4 := c.Files.DownloadTar(ctx, sbx, "/d")
	if err := errors.Join(err1, err2, err3, err4); err != nil {
		t.Fatal(err)
	}
	tarData, _ := io.ReadAll(r)
	_ = r.Close()
	for _, got := range [][]byte{a, b, d, tarData} {
		if string(got) != "content" {
			t.Fatalf("read %q", got)
		}
	}
	for i, call := range f.calls {
		if call.Method != "GET" || call.Path != "/v1/sandboxes/"+sbx+"/files" {
			t.Fatalf("call %d: %s %s", i, call.Method, call.Path)
		}
	}
	if !sameQuery(f.calls[3].Query, "archive=tar&path=%2Fd") {
		t.Fatalf("tar query %s", f.calls[3].Query)
	}
}

func TestFilesUploadOfAStreamIsSentOnce(t *testing.T) {
	f, c := newFakeAPI(t, reply(503, errBody))
	err := c.Files.Upload(context.Background(), sbx, "/f", strings.NewReader("once"))
	if !IsInternalServer(err) && err == nil {
		t.Fatalf("got %v", err)
	}
	if f.callCount() != 1 {
		t.Fatalf("a stream upload was sent %d times", f.callCount())
	}
	if err := c.Files.Upload(context.Background(), sbx, "/f", nil); !errors.Is(err, ErrInvalidParam) {
		t.Fatalf("a nil reader: %v", err)
	}
}

func TestFilesListPagesTheSpecExample(t *testing.T) {
	page1 := specExample(t, "get", "/v1/sandboxes/{sandbox_id}/files/list", "200", "application/json", "")
	f, c := newFakeAPI(t, jsonReply(page1), jsonReply(`{"object":"list","data":[{"name":"z","path":"/tmp/project/z","type":"dir"}],"has_more":false,"next_cursor":null}`))
	var names []string
	page, err := c.Files.List(context.Background(), sbx, ListFilesParams{Path: "/tmp/project", Limit: Ptr(2)})
	if err != nil {
		t.Fatal(err)
	}
	for entry, err := range page.All(context.Background()) {
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, entry.Name)
	}
	if strings.Join(names, ",") != ".env,current,z" {
		t.Fatalf("names %v", names)
	}
	if !sameQuery(f.calls[0].Query, "limit=2&path=%2Ftmp%2Fproject") {
		t.Fatalf("first query %s", f.calls[0].Query)
	}
	q, _ := url.ParseQuery(f.calls[1].Query)
	if q.Get("cursor") != "00009a" || q.Get("path") != "/tmp/project" {
		t.Fatalf("second query %s", f.calls[1].Query)
	}
}

func TestFilesWatchReadsTheSpecExample(t *testing.T) {
	stream := specExample(t, "get", "/v1/sandboxes/{sandbox_id}/files/watch", "200", "text/event-stream", "")
	f, c := newFakeAPI(t, sseReply(stream))
	w, err := c.Files.Watch(context.Background(), sbx, WatchFilesParams{Path: "/tmp/project", IdleTimeoutSeconds: Ptr(30)})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	var got []string
	for w.Next() {
		ev := w.Event()
		switch ev.Event {
		case "ready":
			got = append(got, fmt.Sprintf("ready %s %d", ev.Path, ev.Entries))
		case "end":
			got = append(got, "end "+ev.Reason)
		default:
			got = append(got, ev.Event+" "+ev.Entry.Name)
		}
	}
	if err := w.Err(); err != nil {
		t.Fatal(err)
	}
	want := "ready /tmp/project 2|created out.txt|deleted old.txt|end idle_timeout"
	if strings.Join(got, "|") != want {
		t.Fatalf("events %q, want %q", strings.Join(got, "|"), want)
	}
	if f.calls[0].Header.Get("Accept") != "text/event-stream" || !sameQuery(f.calls[0].Query, "idle_timeout_seconds=30&path=%2Ftmp%2Fproject") {
		t.Fatalf("sent %v ?%s", f.calls[0].Header, f.calls[0].Query)
	}
}

func TestFilesWatchErrorEvent(t *testing.T) {
	_, c := newFakeAPI(t, sseReply("event: ready\ndata: {\"path\":\"/d\",\"entries\":0}\n\nevent: error\ndata: {\"error\":{\"type\":\"not_found\",\"code\":\"path_not_found\",\"message\":\"gone\"}}\n\n"))
	w, err := c.Files.Watch(context.Background(), sbx, WatchFilesParams{Path: "/d"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	for w.Next() { //nolint:revive // drain the stream
	}
	var streamErr *StreamError
	if !errors.As(w.Err(), &streamErr) || streamErr.Err == nil || streamErr.Err.Code != "path_not_found" {
		t.Fatalf("got %v", w.Err())
	}
}

func TestFileLinkPrintsHidden(t *testing.T) {
	const secret = "https://files.example/t/plain-ticket-0001"
	link := FileLink{URL: secret, Ticket: Ptr("plain-ticket-0001"), Path: "/a"}
	for _, out := range []string{fmt.Sprint(link), fmt.Sprintf("%+v", &link), fmt.Sprintf("%#v", link)} {
		if strings.Contains(out, "plain-ticket") || !strings.Contains(out, `"/a"`) {
			t.Fatalf("printed %s", out)
		}
	}
	read := FileBulkReadResponse{Data: []FileBulkReadEntry{{Path: "/a", Content: Ptr("secret-file-text")}}}
	if out := fmt.Sprint(read); strings.Contains(out, "secret-file-text") || !strings.Contains(out, "[16 bytes]") {
		t.Fatalf("printed %s", out)
	}
}

func TestModelsListReadsTheSpecExample(t *testing.T) {
	body := specExample(t, "get", "/v1/models", "200", "application/json", "")
	f, c := newFakeAPI(t, jsonReply(body), jsonReply(`{"id":"claude-haiku-4-5-20251001","providers":[]}`),
		jsonReply(`{"models":[{"name":"models/gemini-x"}],"nextPageToken":"t2"}`), jsonReply(`{"name":"models/gemini-x"}`))
	ctx := context.Background()
	list, err := c.Models.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Data) != 1 || list.Data[0].ID != "gemini-3.1-flash-lite-preview" || len(list.Data[0].Providers) != 2 ||
		list.Data[0].Providers[1].Provider != "openrouter" {
		t.Fatalf("list %+v", list)
	}
	if _, err := c.Models.Get(ctx, "claude-haiku-4-5-20251001"); err != nil {
		t.Fatal(err)
	}
	gl, err := c.Models.ListGemini(ctx, &ListGeminiModelsParams{PageSize: Ptr(1)})
	if err != nil || gl.NextPageToken == nil || *gl.NextPageToken != "t2" {
		t.Fatalf("gemini list %v %v", gl, err)
	}
	if _, err := c.Models.GetGemini(ctx, "gemini-x"); err != nil {
		t.Fatal(err)
	}
	want := []string{"/v1/models", "/v1/models/claude-haiku-4-5-20251001", "/v1beta/models", "/v1beta/models/gemini-x"}
	for i, path := range want {
		if f.calls[i].Method != "GET" || f.calls[i].Path != path {
			t.Fatalf("call %d: %s %s, want GET %s", i, f.calls[i].Method, f.calls[i].Path, path)
		}
	}
	if f.calls[2].Query != "pageSize=1" {
		t.Fatalf("gemini query %s", f.calls[2].Query)
	}
	if _, err := c.Models.Get(ctx, "a/../b"); !errors.Is(err, ErrInvalidParam) {
		t.Fatalf("a bad model id: %v", err)
	}
}

func TestProviderSDKBaseURLs(t *testing.T) {
	for _, base := range []string{"https://api.usemeadow.ai", "https://api.usemeadow.ai/"} {
		c, err := NewClient(WithAPIKey(testKey), WithBaseURL(base))
		if err != nil {
			t.Fatal(err)
		}
		if c.OpenAIBaseURL() != "https://api.usemeadow.ai/v1" || c.AnthropicBaseURL() != "https://api.usemeadow.ai" ||
			c.GoogleBaseURL() != "https://api.usemeadow.ai" {
			t.Fatalf("%s: %s %s %s", base, c.OpenAIBaseURL(), c.AnthropicBaseURL(), c.GoogleBaseURL())
		}
	}
}

func TestPorts(t *testing.T) {
	ctx := context.Background()
	f, c := newFakeAPI(t,
		jsonReply(`{"port":8080,"url":"https://p.example","public":true}`),
		func(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) },
		jsonReply(`{"object":"list","exec_id":"exec_0001","pid":7,"ports":[]}`),
		jsonReply(`{"port":8080,"url":"https://p.example"}`))
	sandbox := c.Sandboxes.handle(SandboxObject{ID: sbx})
	access, err := sandbox.Ports.Publish(ctx, 8080, PortPublishRequest{Public: true, TTLSeconds: Ptr(600)})
	if err != nil || access.Port != 8080 {
		t.Fatalf("%v %v", access, err)
	}
	if err := sandbox.Ports.Unpublish(ctx, 8080); err != nil {
		t.Fatal(err)
	}
	if _, err := sandbox.Ports.ListForExec(ctx, "exec_0001"); err != nil {
		t.Fatal(err)
	}
	if _, err := sandbox.Ports.Get(ctx, 8080); err != nil {
		t.Fatal(err)
	}
	want := [][3]string{
		{"POST", "/v1/sandboxes/" + sbx + "/ports/8080", `{"public":true,"ttl_seconds":600}`},
		{"DELETE", "/v1/sandboxes/" + sbx + "/ports/8080", ""},
		{"GET", "/v1/sandboxes/" + sbx + "/execs/exec_0001/ports", ""},
		{"GET", "/v1/sandboxes/" + sbx + "/ports/8080", ""},
	}
	for i, w := range want {
		if f.calls[i].Method != w[0] || f.calls[i].Path != w[1] || f.calls[i].Body != w[2] {
			t.Fatalf("call %d: %s %s %s", i, f.calls[i].Method, f.calls[i].Path, f.calls[i].Body)
		}
	}
	if err := sandbox.Ports.Unpublish(ctx, 0); !errors.Is(err, ErrInvalidParam) {
		t.Fatalf("port 0: %v", err)
	}
}

func TestExecCheck(t *testing.T) {
	ctx := context.Background()
	failed := `{"exit_code":2,"stdout":"partial","stderr":"no such file: secret-path-0001"}`
	_, c := newFakeAPI(t, jsonReply(failed), jsonReply(failed), jsonReply(`{"exit_code":0,"stdout":"ok","stderr":""}`))
	sandbox := c.Sandboxes.handle(SandboxObject{ID: sbx})
	req := ExecRequest{Command: Shell("cat /missing")}

	// Without WithCheck a nonzero exit is a result, not an error.
	res, err := sandbox.Exec(ctx, req)
	if err != nil || res.ExitCode != 2 {
		t.Fatalf("%v %v", res, err)
	}
	res, err = sandbox.Exec(ctx, req, WithCheck())
	var exitErr *ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode != 2 || exitErr.Stdout != "partial" ||
		exitErr.Stderr != "no such file: secret-path-0001" || res == nil || res.ExitCode != 2 {
		t.Fatalf("got %v %#v", res, err)
	}
	// The message names the exit code and output sizes, never the output.
	for _, out := range []string{err.Error(), fmt.Sprintf("%+v", err), fmt.Sprintf("%#v", exitErr)} {
		if strings.Contains(out, "secret-path") || strings.Contains(out, "cat /missing") || !strings.Contains(out, "code 2") {
			t.Fatalf("printed %s", out)
		}
	}
	raw, _ := json.Marshal(exitErr)
	if bytes.Contains(raw, []byte("secret-path")) {
		t.Fatalf("marshalled %s", raw)
	}
	if _, err := sandbox.Exec(ctx, req, WithCheck()); err != nil {
		t.Fatalf("exit 0 with WithCheck: %v", err)
	}
}

func TestExecStreamCallbacksAndCheck(t *testing.T) {
	ctx := context.Background()
	stream := "event: stdout\ndata: \"a\"\n\nevent: stderr\ndata: \"warn\"\n\nevent: stdout\ndata: \"b\"\n\nevent: exit\ndata: {\"exit_code\":3}\n\n"
	_, c := newFakeAPI(t, sseReply(stream), sseReply(stream))
	sandbox := c.Sandboxes.handle(SandboxObject{ID: sbx})
	var out, errOut strings.Builder
	st, err := sandbox.ExecStream(ctx, ExecRequest{Command: Shell("x")}, WithCheck(),
		WithStdout(func(s string) { out.WriteString(s) }), WithStderr(func(s string) { errOut.WriteString(s) }))
	if err != nil {
		t.Fatal(err)
	}
	exit, err := st.Wait()
	var exitErr *ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode != 3 || exitErr.Stdout != "ab" || exitErr.Stderr != "warn" {
		t.Fatalf("got %v", err)
	}
	if exit == nil || exit.ExitCode != 3 || out.String() != "ab" || errOut.String() != "warn" {
		t.Fatalf("exit %v, stdout %q, stderr %q", exit, out.String(), errOut.String())
	}

	// Without WithCheck, Wait returns the exit event and no error.
	st, err = sandbox.ExecStream(ctx, ExecRequest{Command: Shell("x")})
	if err != nil {
		t.Fatal(err)
	}
	if exit, err := st.Wait(); err != nil || exit.ExitCode != 3 {
		t.Fatalf("%v %v", exit, err)
	}
}

func TestExecOptionsAreRefusedElsewhere(t *testing.T) {
	_, c := newFakeAPI(t)
	ctx := context.Background()
	if _, err := c.Sandboxes.Get(ctx, sbx, WithCheck()); err == nil {
		t.Fatal("WithCheck on Get sent a request")
	}
	if _, err := c.Sandboxes.Exec(ctx, sbx, ExecRequest{Command: Shell("x")}, WithStdout(func(string) {})); err == nil {
		t.Fatal("WithStdout on Exec sent a request")
	}
}

func TestErrorHintAndDocsURL(t *testing.T) {
	const withHint = `{"error":{"type":"invalid_request","code":"image_missing","message":"no image",` +
		`"hint":"Set image or image_id.","docs_url":"https://docs.usemeadow.ai/errors#image_missing"},"request_id":"req_0001"}`
	_, c := newFakeAPI(t, reply(400, withHint), reply(400, errBody),
		reply(400, `{"error":{"code":"x","message":"m","hint":"send mdw_abcdefghijklmnop again","docs_url":"javascript:alert(1)"}}`))
	ctx := context.Background()
	var apiErr *Error
	_, err := c.Sandboxes.Get(ctx, sbx)
	if !errors.As(err, &apiErr) || apiErr.Hint != "Set image or image_id." || apiErr.DocsURL != "https://docs.usemeadow.ai/errors#image_missing" {
		t.Fatalf("got %#v", err)
	}
	msg := err.Error()
	if !strings.Contains(msg, "hint: Set image or image_id.") || !strings.Contains(msg, "docs: https://docs.usemeadow.ai/errors#image_missing") {
		t.Fatalf("message %s", msg)
	}
	raw, _ := json.Marshal(apiErr)
	if !bytes.Contains(raw, []byte(`"hint":"Set image or image_id."`)) || !bytes.Contains(raw, []byte(`"docs_url":`)) {
		t.Fatalf("json %s", raw)
	}

	// Absent today: no hint, no docs link, and the message is as before.
	_, err = c.Sandboxes.Get(ctx, sbx)
	if !errors.As(err, &apiErr) || apiErr.Hint != "" || apiErr.DocsURL != "" || strings.Contains(err.Error(), "hint:") || strings.Contains(err.Error(), "docs:") {
		t.Fatalf("got %v", err)
	}

	// A credential in a hint is hidden, and a link that is not http(s) is dropped.
	_, err = c.Sandboxes.Get(ctx, sbx)
	if !errors.As(err, &apiErr) || strings.Contains(apiErr.Hint, "mdw_abcdefghijklmnop") || apiErr.DocsURL != "" {
		t.Fatalf("got %#v", err)
	}
}

func TestErrorMessageNeverHoldsTheRequestBody(t *testing.T) {
	const secret = "file-content-secret-0001"
	f, c := newFakeAPI(t, func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(400)
		_, _ = io.WriteString(w, `{"error":{"code":"bad","message":"refused `+secret+`","hint":"do not send `+secret+`"}}`)
	})
	err := c.Files.Write(context.Background(), sbx, "/f", []byte(secret))
	if err == nil || strings.Contains(err.Error(), secret) || strings.Contains(fmt.Sprintf("%+v", err), testKey) {
		t.Fatalf("got %v", err)
	}
	_ = f
}

func TestSandboxJSONHasNoHandleFields(t *testing.T) {
	_, c := newFakeAPI(t)
	raw, err := json.Marshal(c.Sandboxes.handle(SandboxObject{ID: sbx}))
	if err != nil || bytes.Contains(raw, []byte("Files")) || bytes.Contains(raw, []byte("Ports")) || !bytes.Contains(raw, []byte(sbx)) {
		t.Fatalf("%s %v", raw, err)
	}
}
