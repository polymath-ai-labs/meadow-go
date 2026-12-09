package meadow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// Meadow adds enum values without notice: its changelog says to accept a
// status it does not know. These tests send responses whose enum fields hold
// values no version of the spec has, through the same decode path a real
// call takes, and check that each call succeeds and keeps the value.

// inventedDoc builds a JSON document for t in which every field of an enum
// type holds a new invented value, and every other field a plain value of
// its type. It returns the document and the invented values.
func inventedDoc(t reflect.Type) (any, []string) {
	var invented []string
	var gen func(t reflect.Type, depth int) (any, bool)
	gen = func(t reflect.Type, depth int) (any, bool) {
		if depth > 8 {
			return nil, false
		}
		if t.Kind() == reflect.Pointer {
			return gen(t.Elem(), depth)
		}
		switch {
		case t == reflect.TypeFor[time.Time]():
			return "2026-01-01T00:00:00Z", true
		case t == reflect.TypeFor[apigen.Date]():
			return "2026-01-01", true
		case t == reflect.TypeFor[json.Number]():
			return 1, true
		case t.Kind() == reflect.String && t.PkgPath() != "" && hasValid(t):
			v := fmt.Sprintf("zz_invented_%d", len(invented))
			invented = append(invented, v)
			return v, true
		case reflect.PointerTo(t).Implements(reflect.TypeFor[json.Unmarshaler]()):
			return nil, false // a union or a Nullable: left out
		}
		switch t.Kind() {
		case reflect.String:
			return "text", true
		case reflect.Bool:
			return true, true
		case reflect.Int, reflect.Int32, reflect.Int64, reflect.Float32, reflect.Float64:
			return 1, true
		case reflect.Slice:
			v, ok := gen(t.Elem(), depth+1)
			if !ok {
				return []any{}, true
			}
			return []any{v}, true
		case reflect.Map:
			v, ok := gen(t.Elem(), depth+1)
			if !ok {
				return map[string]any{}, true
			}
			return map[string]any{"k": v}, true
		case reflect.Struct:
			out := map[string]any{}
			for i := range t.NumField() {
				f := t.Field(i)
				name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
				if !f.IsExported() || name == "" || name == "-" {
					continue
				}
				if v, ok := gen(f.Type, depth+1); ok {
					out[name] = v
				}
			}
			return out, true
		}
		return nil, false
	}
	doc, _ := gen(t, 0)
	return doc, invented
}

func hasValid(t reflect.Type) bool {
	_, ok := t.MethodByName("Valid")
	return ok
}

// enumCall is one public call and the response type it decodes.
type enumCall struct {
	name string
	typ  reflect.Type
	// list wraps the document as {"data": [doc]}.
	list bool
	run  func(ctx context.Context, c *Client) (any, error)
}

func enumCalls() []enumCall {
	of := reflect.TypeFor[MachineObject]
	exec := ExecRequest{Command: Shell("true")}
	return []enumCall{
		{"Machines.Get", of(), false, func(ctx context.Context, c *Client) (any, error) { return c.Machines.Get(ctx, "mch_1") }},
		{"Machines.List", of(), true, func(ctx context.Context, c *Client) (any, error) { return c.Machines.List(ctx, nil) }},
		{"Machines.Pause", of(), false, func(ctx context.Context, c *Client) (any, error) { return c.Machines.Pause(ctx, "mch_1") }},
		{"Machines.Resume", of(), false, func(ctx context.Context, c *Client) (any, error) { return c.Machines.Resume(ctx, "mch_1") }},
		{"Machines.PreviewRoute", reflect.TypeFor[MachineRoute](), false, func(ctx context.Context, c *Client) (any, error) {
			return c.Machines.PreviewRoute(ctx, MachineCreate{})
		}},
		{"Machines.Exec", reflect.TypeFor[ExecResult](), false, func(ctx context.Context, c *Client) (any, error) { return c.Machines.Exec(ctx, "mch_1", exec) }},
		{"Machines.ExecBackground", reflect.TypeFor[Exec](), false, func(ctx context.Context, c *Client) (any, error) {
			return c.Machines.ExecBackground(ctx, "mch_1", exec)
		}},
		{"Machines.GetPortAccess", reflect.TypeFor[PortAccess](), false, func(ctx context.Context, c *Client) (any, error) {
			return c.Machines.GetPortAccess(ctx, "mch_1", 8000)
		}},
		{"Machines.CreateSSHAccess", reflect.TypeFor[SSHAccess](), false, func(ctx context.Context, c *Client) (any, error) {
			return c.Machines.CreateSSHAccess(ctx, "mch_1")
		}},
		{"Machines.Snapshot", reflect.TypeFor[Snapshot](), false, func(ctx context.Context, c *Client) (any, error) {
			return c.Machines.Snapshot(ctx, "mch_1", SnapshotCreate{}, nil)
		}},
		{"Snapshots.Get", reflect.TypeFor[Snapshot](), false, func(ctx context.Context, c *Client) (any, error) { return c.Snapshots.Get(ctx, "snap_1") }},
		{"Snapshots.List", reflect.TypeFor[Snapshot](), true, func(ctx context.Context, c *Client) (any, error) { return c.Snapshots.List(ctx, nil) }},
		{"Volumes.Get", reflect.TypeFor[Volume](), false, func(ctx context.Context, c *Client) (any, error) { return c.Volumes.Get(ctx, "vol_1") }},
		{"Volumes.List", reflect.TypeFor[Volume](), true, func(ctx context.Context, c *Client) (any, error) { return c.Volumes.List(ctx, nil) }},
		{"Providers.List", reflect.TypeFor[ProviderList](), false, func(ctx context.Context, c *Client) (any, error) { return c.Providers.List(ctx) }},
		{"Providers.Get", reflect.TypeFor[Provider](), false, func(ctx context.Context, c *Client) (any, error) { return c.Providers.Get(ctx, "daytona") }},
		{"AgentCredentials.List", reflect.TypeFor[AgentCredential](), true, func(ctx context.Context, c *Client) (any, error) { return c.AgentCredentials.List(ctx) }},
		{"ProviderKeys.List", reflect.TypeFor[ProviderKey](), true, func(ctx context.Context, c *Client) (any, error) { return c.ProviderKeys.List(ctx) }},
		{"ProviderKeys.ListModalEnvironments", reflect.TypeFor[ModalEnvironment](), true, func(ctx context.Context, c *Client) (any, error) {
			return c.ProviderKeys.ListModalEnvironments(ctx, ModalEnvironmentsRequest{})
		}},
		{"Images.Get", reflect.TypeFor[Image](), false, func(ctx context.Context, c *Client) (any, error) { return c.Images.Get(ctx, "img_1") }},
		{"Images.CreateBuildContext", reflect.TypeFor[BuildContext](), false, func(ctx context.Context, c *Client) (any, error) {
			return c.Images.CreateBuildContext(ctx, []byte("x"))
		}},
		{"Keys.GetCurrent", reflect.TypeFor[Key](), false, func(ctx context.Context, c *Client) (any, error) { return c.Keys.GetCurrent(ctx) }},
		{"Machines.GetDesktopStream", reflect.TypeFor[DesktopStream](), false, func(ctx context.Context, c *Client) (any, error) {
			return c.Machines.GetDesktopStream(ctx, "mch_1", nil)
		}},
		{"Keys.Get", reflect.TypeFor[Key](), false, func(ctx context.Context, c *Client) (any, error) { return c.Keys.Get(ctx, "key_1") }},
		{"Projects.Get", reflect.TypeFor[Project](), false, func(ctx context.Context, c *Client) (any, error) { return c.Projects.Get(ctx, "prj_1") }},
		{"Projects.ListMembers", reflect.TypeFor[ProjectMember](), true, func(ctx context.Context, c *Client) (any, error) {
			return c.Projects.ListMembers(ctx, "prj_1")
		}},
		{"Usage.Get", reflect.TypeFor[UsageReport](), false, func(ctx context.Context, c *Client) (any, error) { return c.Usage.Get(ctx, nil) }},
		{"Usage.ListRequests", reflect.TypeFor[UsageRequest](), true, func(ctx context.Context, c *Client) (any, error) { return c.Usage.ListRequests(ctx, nil) }},
		{"Usage.GetPricing", reflect.TypeFor[PricingTable](), false, func(ctx context.Context, c *Client) (any, error) { return c.Usage.GetPricing(ctx) }},
		{"Usage.GetRetention", reflect.TypeFor[Retention](), false, func(ctx context.Context, c *Client) (any, error) { return c.Usage.GetRetention(ctx) }},
		{"Budgets.Get", reflect.TypeFor[Budget](), false, func(ctx context.Context, c *Client) (any, error) { return c.Budgets.Get(ctx) }},
		{"AuditLogs.List", reflect.TypeFor[AuditLog](), true, func(ctx context.Context, c *Client) (any, error) { return c.AuditLogs.List(ctx, nil) }},
		{"Members.List", reflect.TypeFor[Member](), true, func(ctx context.Context, c *Client) (any, error) { return c.Members.List(ctx) }},
		{"Invites.List", reflect.TypeFor[Invite](), true, func(ctx context.Context, c *Client) (any, error) { return c.Invites.List(ctx) }},
		{"Invites.Accept", reflect.TypeFor[Membership](), false, func(ctx context.Context, c *Client) (any, error) { return c.Invites.Accept(ctx, "inv_1") }},
		{"Invites.GetLink", reflect.TypeFor[InviteLink](), false, func(ctx context.Context, c *Client) (any, error) { return c.Invites.GetLink(ctx, "tok_1") }},
		{"Me.Get", reflect.TypeFor[Me](), false, func(ctx context.Context, c *Client) (any, error) { return c.Me.Get(ctx) }},
		{"Me.GetPreferences", reflect.TypeFor[UserPreferences](), false, func(ctx context.Context, c *Client) (any, error) { return c.Me.GetPreferences(ctx) }},
		{"AccessRequests.Create", reflect.TypeFor[AccessRequestReceived](), false, func(ctx context.Context, c *Client) (any, error) {
			return c.AccessRequests.Create(ctx, AccessRequestCreate{})
		}},
		{"MachineSecrets.List", reflect.TypeFor[MachineSecret](), true, func(ctx context.Context, c *Client) (any, error) {
			return c.MachineSecrets.List(ctx)
		}},
	}
}

// bodyServer answers every request with body.
func bodyServer(t *testing.T, body string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Request-Id", "req_000000000000000000000e01")
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	c, err := NewClient(WithAPIKey(testKey), WithBaseURL(srv.URL), WithMaxRetries(0))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestEveryResponseEnumAcceptsAnInventedValue(t *testing.T) {
	ctx := context.Background()
	total := 0
	for _, call := range enumCalls() {
		doc, invented := inventedDoc(call.typ)
		if call.list {
			doc = map[string]any{"object": "list", "data": []any{doc}, "has_more": false}
		}
		raw, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		got, err := call.run(ctx, bodyServer(t, string(raw)))
		if err != nil {
			t.Errorf("%s: %v", call.name, err)
			continue
		}
		back, err := json.Marshal(got)
		if err != nil {
			t.Fatalf("%s: %v", call.name, err)
		}
		for _, v := range invented {
			if !strings.Contains(string(back), `"`+v+`"`) {
				t.Errorf("%s: the invented value %s was not kept: %s", call.name, v, back)
			}
		}
		total += len(invented)
	}
	// Every call above whose type has an enum field took part.
	if total < 40 {
		t.Fatalf("only %d invented values were sent; the generator lost the enum fields", total)
	}
}

// TestNamedUnknownValuesDecode sends, through Machines.Get, a machine whose
// status, provider, failure reason, attempt outcome and reason, and the
// nested provider of a skipped provider, no version of the spec has.
func TestNamedUnknownValuesDecode(t *testing.T) {
	body := `{"id":"mch_0000000000000000000000u1","project_id":"prj_0000000000000000000000p1","created_at":"2026-01-01T00:00:00Z",
		"status":"hibernating","provider":"newcloud","failure_reason":"new_reason",
		"attempts":[{"provider":"newcloud","outcome":"teleported","reason":"new_attempt_reason","duration_ms":1}],
		"skipped_providers":[{"provider":"othercloud","reason":"cooling_down"}],
		"agent":"new-agent","cost":{"currency":"USD","cost_status":"new_cost_status","cost_reason":"new_cost_reason"}}`
	sb, err := bodyServer(t, body).Machines.Get(context.Background(), "mch_0000000000000000000000u1")
	if err != nil {
		t.Fatal(err)
	}
	if sb.Status != "hibernating" || *sb.Provider != "newcloud" || *sb.FailureReason != "new_reason" {
		t.Fatalf("status %q provider %v reason %v", sb.Status, sb.Provider, sb.FailureReason)
	}
	attempts := *sb.Attempts
	if attempts[0].Outcome != "teleported" || *attempts[0].Reason != "new_attempt_reason" || attempts[0].Provider != "newcloud" {
		t.Fatalf("attempt %+v", attempts[0])
	}
	if (*sb.SkippedProviders)[0].Provider != "othercloud" {
		t.Fatalf("skipped %+v", *sb.SkippedProviders)
	}

	snap, err := bodyServer(t, `{"id":"snap_1","machine_id":"mch_1","provider":"newcloud","status":"thawing","memory":false,"created_at":"2026-01-01T00:00:00Z"}`).
		Snapshots.Get(context.Background(), "snap_1")
	if err != nil || snap.Status != "thawing" {
		t.Fatalf("snapshot %v %v", snap, err)
	}
	vol, err := bodyServer(t, `{"id":"vol_1","name":"cache","status":"archived","created_at":"2026-01-01T00:00:00Z"}`).
		Volumes.Get(context.Background(), "vol_1")
	if err != nil || vol.Status != "archived" {
		t.Fatalf("volume %v %v", vol, err)
	}
}

// statusServer answers every read with a machine, or a snapshot, whose
// status is the next of statuses, and the last one after that.
func statusServer(t *testing.T, statuses ...string) (*Client, *int) {
	t.Helper()
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		status := statuses[min(calls, len(statuses)-1)]
		calls++
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Request-Id", fmt.Sprintf("req_00000000000000000000000%d", calls))
		_, _ = fmt.Fprintf(w, `{"id":"obj_1","project_id":"prj_1","machine_id":"mch_1","provider":"daytona","memory":false,
			"created_at":"2026-01-01T00:00:00Z","status":%q,"failure_reason":"image_pull_failed","error":"disk full",
			"attempts":[{"provider":"daytona","outcome":"error","detail":"no such image"}]}`, status)
	}))
	t.Cleanup(srv.Close)
	c, err := NewClient(WithAPIKey(testKey), WithBaseURL(srv.URL), WithMaxRetries(0))
	if err != nil {
		t.Fatal(err)
	}
	return c, &calls
}

func TestWaitRunningKeepsPollingAnUnknownStatus(t *testing.T) {
	ctx := context.Background()
	fast := &WaitRunningParams{Timeout: 5 * time.Second, Interval: time.Millisecond}

	c, calls := statusServer(t, "hibernating", "hibernating", "running")
	sb, err := c.Machines.WaitRunning(ctx, "mch_1", fast)
	if err != nil || sb.Status != MachineStatusRunning || *calls != 3 {
		t.Fatalf("unknown then running: %v %v after %d reads", sb, err, *calls)
	}

	c, _ = statusServer(t, "hibernating")
	sb, err = c.Machines.WaitRunning(ctx, "mch_1", &WaitRunningParams{Timeout: 50 * time.Millisecond, Interval: time.Millisecond})
	if err == nil || sb != nil || !strings.Contains(err.Error(), "still creating when the wait ended") {
		t.Fatalf("an unknown status to the end is a timeout, never a success: %v %v", sb, err)
	}

	c, _ = statusServer(t, "creating", "failed")
	sb, err = c.Machines.WaitRunning(ctx, "mch_1", fast)
	var failed *MachineFailedError
	if !errors.As(err, &failed) || failed.Code != "image_pull_failed" || failed.RequestID != "req_000000000000000000000002" || sb == nil {
		t.Fatalf("failed: %v %#v", sb, err)
	}

	c, _ = statusServer(t, "paused")
	if _, err := c.Machines.WaitRunning(ctx, "mch_1", fast); err == nil || !strings.Contains(err.Error(), "the machine is paused") {
		t.Fatalf("paused: %v", err)
	}
}

func TestWaitReadyKeepsPollingAnUnknownStatus(t *testing.T) {
	ctx := context.Background()
	fast := &WaitReadyParams{Timeout: 5 * time.Second, Interval: time.Millisecond}

	c, calls := statusServer(t, "creating", "thawing", "ready")
	snap, err := c.Snapshots.WaitReady(ctx, "snap_1", fast)
	if err != nil || snap.Status != "ready" || *calls != 3 {
		t.Fatalf("ready: %v %v after %d reads", snap, err, *calls)
	}

	c, _ = statusServer(t, "thawing")
	snap, err = c.Snapshots.WaitReady(ctx, "snap_1", &WaitReadyParams{Timeout: 50 * time.Millisecond, Interval: time.Millisecond})
	if err == nil || snap != nil || !strings.Contains(err.Error(), "not ready when the wait ended") {
		t.Fatalf("an unknown status to the end is a timeout, never a success: %v %v", snap, err)
	}

	for _, status := range []string{"failed", "expired", "deleting", "deleted"} {
		c, _ = statusServer(t, "creating", status)
		snap, err = c.Snapshots.WaitReady(ctx, "snap_1", fast)
		if err == nil || snap == nil || !strings.Contains(err.Error(), "the snapshot is "+status) {
			t.Fatalf("%s: %v %v", status, snap, err)
		}
	}
	if !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("a failed snapshot's error says why: %v", err)
	}
}
