package meadow

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The fixtures sandbox_paused.json, sandbox_resumed.json,
// snapshot_creating.json, snapshot_ready.json, error_paused.json,
// error_no_eligible_provider.json and error_no_provider_key.json are answers
// recorded from the live API on 2026-12-03, with the ids made up.

const failedSandbox = `{"id":"sbx_0000000000000000000000f1","project_id":"prj_0000000000000000000000p1",
	"created_at":"2026-01-01T00:00:00Z","status":"failed","failure_reason":"image_pull_failed",
	"attempts":[{"provider":"daytona","outcome":"error","reason":"error","detail":"the image was not found","duration_ms":900}]}`

func TestCreateReturnsSandboxFailedError(t *testing.T) {
	f, c := newFakeAPI(t, reply(202, failedSandbox, "X-Request-Id", "req_0000000000000000000000f1"))
	sb, err := c.Sandboxes.Create(context.Background(), SandboxCreate{Image: Ptr("ghcr.io/example/none:none")}, &CreateSandboxParams{Wait: Ptr(true)})
	var failed *SandboxFailedError
	if sb != nil || !errors.As(err, &failed) {
		t.Fatalf("got %v, %v", sb, err)
	}
	if failed.SandboxID != "sbx_0000000000000000000000f1" || failed.Code != "image_pull_failed" ||
		failed.RequestID != "req_0000000000000000000000f1" || len(failed.Attempts) != 1 || failed.Failed != 1 {
		t.Fatalf("fields %#v", failed)
	}
	want := "meadow: sandbox sbx_0000000000000000000000f1 failed: image_pull_failed (request id req_0000000000000000000000f1): daytona: the image was not found"
	if err.Error() != want {
		t.Fatalf("message %q\nwant    %q", err.Error(), want)
	}
	if f.calls[0].Query != "wait=true" {
		t.Fatalf("query %q", f.calls[0].Query)
	}
}

func TestCreateWithNoImageAndEveryRoutingField(t *testing.T) {
	f, c := newFakeAPI(t, reply(202, string(fixture(t, "sandbox_running.json"))))
	body := SandboxCreate{
		Capabilities: &[]string{"pause"},
		SnapshotID:   Ptr("snap_0000000000000000000000s1"),
		Agent:        Ptr(SandboxCreateAgentClaudeCode),
		AgentSignIn:  Ptr("experts"),
		Gpu:          GPU("H100"),
		Isolation:    Ptr(SandboxCreateIsolationVM),
		Os:           Ptr(SandboxCreateOsLinux),
		Provider: &SandboxRouting{
			Order:   &[]SandboxProviderRef{"modal", "daytona:ci"},
			Only:    &[]SandboxProviderRef{"modal", "daytona"},
			Ignore:  &[]SandboxRoutingIgnore{SandboxRoutingIgnoreE2B},
			Options: &map[string]map[string]any{"modal": {"runtime": "vm"}},
		},
		Volumes: &[]VolumeMount{{ID: "vol_0000000000000000000000v1", Path: "/data", ReadOnly: Ptr(true)}},
	}
	if _, err := c.Sandboxes.Create(context.Background(), body, nil); err != nil {
		t.Fatal(err)
	}
	want := `{"agent":"claude-code","agent_sign_in":"experts","capabilities":["pause"],"gpu":"H100","isolation":"vm","os":"linux",
		"provider":{"ignore":["e2b"],"only":["modal","daytona"],"options":{"modal":{"runtime":"vm"}},"order":["modal","daytona:ci"]},
		"snapshot_id":"snap_0000000000000000000000s1","volumes":[{"id":"vol_0000000000000000000000v1","path":"/data","read_only":true}]}`
	if !reflect.DeepEqual(sentJSON(t, f.calls[0].Body), sentJSON(t, want)) {
		t.Fatalf("sent %s", f.calls[0].Body)
	}
	raw, _ := json.Marshal(SandboxCreate{Gpu: GPUs(2, "H100", "A100")})
	if string(raw) != `{"gpu":{"count":2,"type":["H100","A100"]}}` {
		t.Fatalf("GPUs: %s", raw)
	}
	raw, _ = json.Marshal(SandboxCreate{})
	if string(raw) != `{}` {
		t.Fatalf("a create with no image sends no image: %s", raw)
	}
}

func TestCreateRefusesACount(t *testing.T) {
	f, c := newFakeAPI(t)
	if _, err := c.Sandboxes.Create(context.Background(), SandboxCreate{Count: Ptr(3)}, nil); !errors.Is(err, ErrInvalidParam) || len(f.calls) != 0 {
		t.Fatalf("got %v after %d calls", err, len(f.calls))
	}
}

func TestCreateBatch(t *testing.T) {
	ctx := context.Background()
	running := string(fixture(t, "sandbox_running.json"))
	batch := `{"object":"list","data":[{"index":0,"sandbox":` + running + `},{"index":1,"sandbox":` +
		strings.Replace(running, "sbx_0000000000000000000000a1", "sbx_0000000000000000000000a2", 1) + `}]}`
	f, c := newFakeAPI(t, reply(202, batch, "X-Request-Id", "req_0000000000000000000000b1"))
	got, err := c.Sandboxes.CreateBatch(ctx, 2, SandboxCreate{Labels: &map[string]string{"run": "a"}}, &CreateSandboxParams{Wait: Ptr(true)})
	if err != nil || len(got) != 2 || got[1].ID != "sbx_0000000000000000000000a2" {
		t.Fatalf("got %v, %v", got, err)
	}
	if sentJSON(t, f.calls[0].Body)["count"] != float64(2) || f.calls[0].Header.Get("Idempotency-Key") == "" {
		t.Fatalf("sent %s with headers %v", f.calls[0].Body, f.calls[0].Header)
	}

	// A count of 1 answers one sandbox, not a batch.
	_, c = newFakeAPI(t, reply(202, running))
	if got, err := c.Sandboxes.CreateBatch(ctx, 1, SandboxCreate{}, nil); err != nil || len(got) != 1 || got[0].ID != "sbx_0000000000000000000000a1" {
		t.Fatalf("count 1: %v, %v", got, err)
	}

	// One copy runs, one failed, one was never created.
	mixed := `{"object":"list","data":[{"index":0,"sandbox":` + running + `},{"index":1,"sandbox":` + failedSandbox +
		`},{"index":2,"error":{"type":"invalid_request","code":"provider_capacity","message":"no capacity"}}]}`
	_, c = newFakeAPI(t, reply(202, mixed, "X-Request-Id", "req_0000000000000000000000b2"))
	got, err = c.Sandboxes.CreateBatch(ctx, 3, SandboxCreate{}, &CreateSandboxParams{Wait: Ptr(true)})
	var failed *SandboxFailedError
	if got != nil || !errors.As(err, &failed) {
		t.Fatalf("mixed: %v, %v", got, err)
	}
	if failed.Failed != 2 || failed.SandboxID != "sbx_0000000000000000000000f1" || failed.Code != "image_pull_failed" ||
		failed.RequestID != "req_0000000000000000000000b2" || !reflect.DeepEqual(failed.StartedIDs, []string{"sbx_0000000000000000000000a1"}) {
		t.Fatalf("mixed fields %#v", failed)
	}
	if !strings.Contains(err.Error(), "2 sandboxes of the batch failed") || !strings.Contains(err.Error(), "other copies started: sbx_0000000000000000000000a1") {
		t.Fatalf("mixed message %q", err.Error())
	}

	// Only the per-copy error.
	onlyErr := `{"object":"list","data":[{"index":0,"error":{"type":"invalid_request","code":"provider_capacity","message":"no capacity"}}]}`
	_, c = newFakeAPI(t, reply(202, onlyErr))
	_, err = c.Sandboxes.CreateBatch(ctx, 1, SandboxCreate{}, nil)
	if !errors.As(err, &failed) || failed.Code != "provider_capacity" || failed.Message != "no capacity" || failed.SandboxID != "" {
		t.Fatalf("item error: %#v", err)
	}
}

func TestCreateErrorsCarryCodeDetailsAndRequestID(t *testing.T) {
	ctx := context.Background()
	_, c := newFakeAPI(t, reply(400, string(fixture(t, "error_no_eligible_provider.json")), "X-Request-Id", "req_000000000000000000000002"))
	_, err := c.Sandboxes.Create(ctx, SandboxCreate{Isolation: Ptr(SandboxCreateIsolationVM)}, nil)
	var apiErr *Error
	if !errors.As(err, &apiErr) || !IsBadRequest(err) || apiErr.Code != "no_eligible_provider" || apiErr.RequestID != "req_000000000000000000000002" {
		t.Fatalf("got %#v", err)
	}
	excluded, _ := apiErr.Details["excluded"].([]any)
	first, _ := excluded[0].(map[string]any)
	if first["provider"] != "daytona" || first["reason"] != "isolation" {
		t.Fatalf("details %v", apiErr.Details)
	}
	for _, part := range []string{"400 no_eligible_provider: ", `details: {"excluded":[{`, "(request_id: req_000000000000000000000002)"} {
		if !strings.Contains(err.Error(), part) {
			t.Fatalf("message %q has no %q", err.Error(), part)
		}
	}
	marshaled, _ := json.Marshal(apiErr)
	if !strings.Contains(string(marshaled), `"details":{"excluded"`) {
		t.Fatalf("JSON %s", marshaled)
	}

	_, c = newFakeAPI(t, reply(422, string(fixture(t, "error_no_provider_key.json")), "X-Request-Id", "req_000000000000000000000003"))
	_, err = c.Sandboxes.CreateBatch(ctx, 2, SandboxCreate{Provider: &SandboxRouting{Only: &[]SandboxProviderRef{"e2b"}}}, nil)
	if !errors.As(err, &apiErr) || !IsUnprocessable(err) || apiErr.Code != "no_provider_key" || apiErr.RequestID != "req_000000000000000000000003" ||
		!strings.Contains(err.Error(), "422 no_provider_key: ") || !strings.Contains(err.Error(), "(request_id: req_000000000000000000000003)") {
		t.Fatalf("got %#v", err)
	}
}

func TestPauseExecResume(t *testing.T) {
	ctx := context.Background()
	f, c := newFakeAPI(t,
		reply(200, string(fixture(t, "sandbox_paused.json"))),
		reply(409, string(fixture(t, "error_paused.json"))),
		reply(200, string(fixture(t, "sandbox_resumed.json"))),
	)
	h := c.Sandboxes.handle(SandboxObject{ID: "sbx_000000000000000000000001", Status: SandboxStatusRunning})
	if err := h.Pause(ctx); err != nil || h.Status != SandboxStatusPaused || h.PausedAt == nil {
		t.Fatalf("pause: %v %v", h, err)
	}
	_, err := h.Exec(ctx, ExecRequest{Command: Shell("true")})
	if !IsConflict(err) || !strings.Contains(err.Error(), "sandbox is paused; resume it first") {
		t.Fatalf("exec while paused: %v", err)
	}
	if err := h.Resume(ctx); err != nil || h.Status != SandboxStatusRunning || h.PausedAt != nil {
		t.Fatalf("resume: %v %v", h, err)
	}
	paths := []string{f.calls[0].Method + " " + f.calls[0].Path, f.calls[2].Method + " " + f.calls[2].Path}
	if paths[0] != "POST /v1/sandboxes/sbx_000000000000000000000001/pause" || paths[1] != "POST /v1/sandboxes/sbx_000000000000000000000001/resume" {
		t.Fatalf("paths %q", paths)
	}
}

func TestSnapshotAndWaitReady(t *testing.T) {
	ctx := context.Background()
	f, c := newFakeAPI(t,
		reply(202, string(fixture(t, "snapshot_creating.json"))),
		reply(200, string(fixture(t, "snapshot_creating.json"))),
		reply(200, string(fixture(t, "snapshot_ready.json"))),
		reply(204, ""),
	)
	snap, err := c.Sandboxes.Snapshot(ctx, "sbx_000000000000000000000001", SnapshotCreate{Name: Ptr("sdk-probe"), TTLSeconds: Ptr(3600)}, nil)
	if err != nil || snap.Status != "creating" || snap.ID != "snap_000000000000000000000001" {
		t.Fatalf("snapshot: %v %v", snap, err)
	}
	if f.calls[0].Path != "/v1/sandboxes/sbx_000000000000000000000001/snapshot" || f.calls[0].Header.Get("Idempotency-Key") == "" ||
		!reflect.DeepEqual(sentJSON(t, f.calls[0].Body), sentJSON(t, `{"name":"sdk-probe","ttl_seconds":3600}`)) {
		t.Fatalf("sent %s %s", f.calls[0].Path, f.calls[0].Body)
	}
	ready, err := c.Snapshots.WaitReady(ctx, snap.ID, &WaitReadyParams{Interval: time.Millisecond})
	if err != nil || ready.Status != "ready" {
		t.Fatalf("wait: %v %v", ready, err)
	}
	left, err := c.Snapshots.Delete(ctx, snap.ID)
	if err != nil || left != nil {
		t.Fatalf("delete: %v %v", left, err)
	}
}

func TestVolumes(t *testing.T) {
	ctx := context.Background()
	vol := `{"id":"vol_0000000000000000000000v1","name":"cache","status":"unbound","created_at":"2026-01-01T00:00:00Z"}`
	f, c := newFakeAPI(t,
		reply(201, vol),
		reply(409, `{"error":{"type":"conflict","code":"conflict","message":"a sandbox mounts this volume"}}`),
		reply(202, strings.Replace(vol, "unbound", "deleting", 1)),
		reply(204, ""),
	)
	got, err := c.Volumes.Create(ctx, VolumeCreate{Name: "cache"}, nil)
	if err != nil || got.Status != "unbound" || f.calls[0].Header.Get("Idempotency-Key") == "" || f.calls[0].Body != `{"name":"cache"}` {
		t.Fatalf("create: %v %v %s", got, err, f.calls[0].Body)
	}
	if _, err := c.Volumes.Delete(ctx, got.ID); !IsConflict(err) {
		t.Fatalf("delete while mounted: %v", err)
	}
	if left, err := c.Volumes.Delete(ctx, got.ID); err != nil || left == nil || left.Status != "deleting" {
		t.Fatalf("delete 202: %v %v", left, err)
	}
	if left, err := c.Volumes.Delete(ctx, got.ID); err != nil || left != nil {
		t.Fatalf("delete 204: %v %v", left, err)
	}
}

func TestDesktop(t *testing.T) {
	ctx := context.Background()
	png := "\x89PNG\r\n\x1a\n0000"
	f, c := newFakeAPI(t,
		func(w http.ResponseWriter) {
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte(png))
		},
		reply(500, errBody),
	)
	got, err := c.Sandboxes.GetDesktopScreen(ctx, "sbx_0000000000000000000000a1")
	if err != nil || string(got) != png || f.calls[0].Header.Get("Accept") != "image/png" || f.calls[0].Path != "/v1/sandboxes/sbx_0000000000000000000000a1/desktop/screen" {
		t.Fatalf("screen: %q %v", got, err)
	}
	// A 500 is not retried: a click must never be sent twice.
	err = c.Sandboxes.SendDesktopInput(ctx, "sbx_0000000000000000000000a1", DesktopInput{Type: DesktopInputTypeClick, X: Ptr(10), Y: Ptr(20)})
	if !IsInternalServer(err) || len(f.calls) != 2 || f.calls[1].Body != `{"type":"click","x":10,"y":20}` {
		t.Fatalf("input: %v after %d calls, sent %s", err, len(f.calls), f.calls[1].Body)
	}
}

func TestProvidersRegisterAndModalEnvironments(t *testing.T) {
	ctx := context.Background()
	providers := `{"providers":[{"id":"daytona","access":"direct","configurations":[{"isolation":"container","os":["linux"],"gpus":[],
		"max_timeout_seconds":86400,"capabilities":["pause","snapshot","desktop"]}]}],"capabilities":[{"name":"pause","meaning":"Pause keeps the files."}]}`
	image := `{"id":"img_0000000000000000000000i1","builds":[{"provider":"daytona","status":"ready","registered":true}]}`
	f, c := newFakeAPI(t,
		reply(200, providers),
		reply(200, image),
		reply(200, `{"object":"list","has_more":false,"data":[{"name":"main","default":true,"role":"contributor"}]}`),
	)
	list, err := c.Providers.List(ctx)
	if err != nil || list.Providers[0].ID != "daytona" || list.Providers[0].Configurations[0].Capabilities[0] != "pause" || list.Capabilities[0].Name != "pause" {
		t.Fatalf("providers: %v %v", list, err)
	}
	img, err := c.Images.Register(ctx, []ImageRegistration{{Provider: ImageRegistrationProviderDaytona, ProviderImageRef: "my-snapshot"}}, ImageCreate{Name: Ptr("mine")})
	if err != nil || img.ID != "img_0000000000000000000000i1" {
		t.Fatalf("register: %v %v", img, err)
	}
	if !reflect.DeepEqual(sentJSON(t, f.calls[1].Body), sentJSON(t, `{"builds":[{"provider":"daytona","provider_image_ref":"my-snapshot"}],"name":"mine"}`)) {
		t.Fatalf("register sent %s", f.calls[1].Body)
	}
	envs, err := c.ProviderKeys.ListModalEnvironments(ctx, ModalEnvironmentsRequest{TokenID: Ptr("ak-0000000000"), TokenSecret: Ptr("as-0000000000")})
	if err != nil || len(envs) != 1 || !envs[0].Default || f.calls[2].Path != "/v1/provider-keys/modal/environments" {
		t.Fatalf("environments: %v %v", envs, err)
	}
}

func TestDefaultOutputCapCanBeCleared(t *testing.T) {
	for name, body := range map[string]any{
		"KeyUpdate":     KeyUpdate{DefaultOutputCap: Null[int]()},
		"ProjectUpdate": ProjectUpdate{DefaultOutputCap: Null[int]()},
	} {
		raw, _ := json.Marshal(body)
		if string(raw) != `{"default_output_cap":null}` {
			t.Errorf("%s: %s", name, raw)
		}
	}
	raw, _ := json.Marshal(KeyCreate{ProjectID: "prj_1", DefaultOutputCap: NullableValue(4096)})
	if !strings.Contains(string(raw), `"default_output_cap":4096`) {
		t.Errorf("KeyCreate: %s", raw)
	}
}

// TestSandboxFailedErrorHidesWhatTheCreateSent checks that a provider that
// echoes an env value, the registry password or the client's key in the
// failure reason, an attempt detail or a batch copy's message does not put
// it in the error's text or fields.
func TestSandboxFailedErrorHidesWhatTheCreateSent(t *testing.T) {
	ctx := context.Background()
	const envValue, password = "env-value-plain-0001", "registry-pass-0002"
	body := SandboxCreate{
		Image:        Ptr("ghcr.io/example/app:1"),
		Env:          &map[string]string{"TOKEN": envValue},
		RegistryAuth: &struct {
			Password *string `json:"password,omitempty"`
			Username *string `json:"username,omitempty"`
		}{Password: Ptr(password), Username: Ptr("me")},
	}
	echoed := `{"id":"sbx_0000000000000000000000f2","project_id":"prj_0000000000000000000000p1","created_at":"2026-01-01T00:00:00Z",
		"status":"failed","failure_reason":"bad_` + envValue + `",
		"attempts":[{"provider":"daytona","outcome":"error","detail":"pull with ` + password + ` and ` + envValue + ` and mdw_test_0000000000000000 failed"}]}`
	check := func(name string, err error) {
		t.Helper()
		var failed *SandboxFailedError
		if !errors.As(err, &failed) {
			t.Fatalf("%s: got %v", name, err)
		}
		raw, _ := json.Marshal(failed)
		fields := failed.Code + failed.Message + string(raw)
		for _, a := range failed.Attempts {
			if a.Detail != nil {
				fields += *a.Detail
			}
		}
		for _, secret := range []string{envValue, password, "mdw_test_0000000000000000"} {
			if strings.Contains(err.Error(), secret) || strings.Contains(fields, secret) {
				t.Fatalf("%s: %q leaked: %s / %s", name, secret, err.Error(), fields)
			}
		}
		if !strings.Contains(err.Error(), redacted) {
			t.Fatalf("%s: nothing was hidden: %s", name, err.Error())
		}
	}

	_, c := newFakeAPI(t, reply(202, echoed))
	_, err := c.Sandboxes.Create(ctx, body, &CreateSandboxParams{Wait: Ptr(true)})
	check("Create", err)

	batch := `{"object":"list","data":[{"index":0,"sandbox":` + echoed + `},{"index":1,"error":{"type":"invalid_request","code":"x","message":"saw ` + envValue + `"}}]}`
	_, c = newFakeAPI(t, reply(202, batch))
	_, err = c.Sandboxes.CreateBatch(ctx, 2, body, nil)
	check("CreateBatch", err)
	onlyItem := `{"object":"list","data":[{"index":0,"error":{"type":"invalid_request","code":"x","message":"saw ` + envValue + `"}}]}`
	_, c = newFakeAPI(t, reply(202, onlyItem))
	_, err = c.Sandboxes.CreateBatch(ctx, 1, body, nil)
	check("CreateBatch item", err)

	// The handle a create returns remembers what it sent, for its own wait.
	creating := strings.Replace(strings.Replace(echoed, `"status":"failed"`, `"status":"creating"`, 1), `"failure_reason":"bad_`+envValue+`"`, `"failure_reason":null`, 1)
	_, c = newFakeAPI(t, reply(202, creating), reply(200, echoed))
	sb, err := c.Sandboxes.Create(ctx, body, nil)
	if err != nil {
		t.Fatal(err)
	}
	check("Sandbox.WaitRunning", sb.WaitRunning(ctx, &WaitRunningParams{Interval: time.Millisecond}))
}
