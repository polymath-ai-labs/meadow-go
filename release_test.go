package meadow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// The features of the API spec at 530b305: key features and account id,
// the live desktop link, always-on sandboxes, network usage and egress caps,
// macOS reservations and spend codes, the sandbox's timeouts, and the
// feature_disabled error.

func TestCurrentKeyAndMeCarryFeaturesAndAccountID(t *testing.T) {
	ctx := context.Background()
	f, c := newFakeAPI(t,
		reply(200, `{"id":"key_0000000000000000000000k1","project_id":"prj_1","account_id":"acc_0000000000000000000000a1",
			"features":{"desktop-stream":false,"provider-daytona":true,"brand-new-flag":true},"max_egress_gb":12.5}`),
		reply(200, `{"user_id":"usr_1","account_id":null,"features":{"session-replay":false}}`),
	)
	key, err := c.Keys.GetCurrent(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if *key.AccountID != "acc_0000000000000000000000a1" || (*key.Features)["provider-daytona"] != true ||
		(*key.Features)["desktop-stream"] != false || (*key.Features)["brand-new-flag"] != true || *key.MaxEgressGb != 12.5 {
		t.Fatalf("key %+v", key)
	}
	if f.calls[0].Path != "/v1/key" {
		t.Fatalf("path %s", f.calls[0].Path)
	}
	me, err := c.Me.Get(ctx)
	if err != nil || me.AccountID != nil || me.Features["session-replay"] {
		t.Fatalf("me %+v %v", me, err)
	}
}

func TestGetDesktopStream(t *testing.T) {
	ctx := context.Background()
	const secretURL = "https://6080-sandbox.example/vnc.html?tkn=plain-desktop-token-0001"
	body := `{"object":"desktop_stream","sandbox_id":"sbx_0000000000000000000000a1","provider":"daytona","kind":"novnc_page",
		"url":"` + secretURL + `","websocket_url":"wss://6080-sandbox.example/websockify?tkn=plain-desktop-token-0001",
		"view_only":true,"bearer":true,"expires_at":"2026-01-01T01:00:00Z"}`
	f, c := newFakeAPI(t, reply(200, body), reply(200, strings.Replace(strings.Replace(body, `"novnc_page"`, `"vnc_websocket"`, 1), `"`+secretURL+`"`, "null", 1)))
	h := c.Sandboxes.handle(SandboxObject{ID: "sbx_0000000000000000000000a1"})
	st, err := h.GetDesktopStream(ctx, &GetDesktopStreamParams{TTLSeconds: Ptr(600), ViewOnly: Ptr(true)})
	if err != nil {
		t.Fatal(err)
	}
	if f.calls[0].Path != "/v1/sandboxes/sbx_0000000000000000000000a1/desktop/stream" || f.calls[0].Query != "ttl_seconds=600&view_only=true" {
		t.Fatalf("sent %s?%s", f.calls[0].Path, f.calls[0].Query)
	}
	if st.Kind != DesktopStreamKindNovncPage || *st.URL != secretURL || !st.ViewOnly || !st.Bearer || st.WebsocketURL == "" {
		t.Fatalf("stream %#v", *st)
	}
	for _, out := range []string{fmt.Sprint(st), fmt.Sprintf("%+v", *st), fmt.Sprintf("%#v", st), st.String()} {
		if strings.Contains(out, "plain-desktop-token") || !strings.Contains(out, `"kind":"novnc_page"`) {
			t.Fatalf("the link prints: %s", out)
		}
	}
	st, err = c.Sandboxes.GetDesktopStream(ctx, "sbx_0000000000000000000000a1", nil)
	if err != nil || st.Kind != DesktopStreamKindVncWebsocket || st.URL != nil || f.calls[1].Query != "" {
		t.Fatalf("vnc_websocket: %v %v %q", st, err, f.calls[1].Query)
	}
}

func TestFeatureDisabledError(t *testing.T) {
	ctx := context.Background()
	_, c := newFakeAPI(t, reply(403, string(fixture(t, "error_feature_disabled.json")), "X-Request-Id", "req_000000000000000000000004"))
	_, err := c.Sandboxes.PreviewRoute(ctx, SandboxCreate{Provider: &SandboxRouting{Only: &[]SandboxProviderRef{"blaxel"}}})
	var off *FeatureDisabledError
	if !errors.As(err, &off) || off.Feature != "provider-blaxel" {
		t.Fatalf("got %T %v", err, err)
	}
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 403 || apiErr.Code != "feature_disabled" || !IsPermissionDenied(err) {
		t.Fatalf("the 403 is still an *Error: %#v", err)
	}
	if !strings.HasPrefix(err.Error(), "meadow: feature provider-blaxel is turned off: 403 feature_disabled: ") ||
		!strings.HasSuffix(err.Error(), "(request_id: req_000000000000000000000004)") {
		t.Fatalf("message %q", err.Error())
	}
	raw, _ := json.Marshal(off)
	if !strings.Contains(string(raw), `"feature":"provider-blaxel"`) {
		t.Fatalf("JSON %s", raw)
	}

	// No details: the feature comes from the message.
	_, c = newFakeAPI(t, reply(403, `{"error":{"type":"forbidden","code":"feature_disabled","message":"turned off (feature desktop-stream)"}}`))
	_, err = c.Sandboxes.GetDesktopStream(ctx, "sbx_0000000000000000000000a1", nil)
	if !errors.As(err, &off) || off.Feature != "desktop-stream" {
		t.Fatalf("from the message: %v", err)
	}
	// Another 403 stays a plain *Error.
	_, c = newFakeAPI(t, reply(403, `{"error":{"type":"forbidden","code":"scope_missing","message":"no"}}`))
	_, err = c.Keys.GetCurrent(ctx)
	if errors.As(err, &off) || !IsPermissionDenied(err) {
		t.Fatalf("scope_missing: %T %v", err, err)
	}
}

func TestAlwaysOnMacOSAndEgressFieldsAreSent(t *testing.T) {
	ctx := context.Background()
	f, c := newFakeAPI(t, reply(202, string(fixture(t, "sandbox_running.json"))), reply(200, `{"id":"prj_1","name":"p"}`),
		reply(200, `{"id":"prj_1","name":"p"}`))
	_, err := c.Sandboxes.Create(ctx, SandboxCreate{
		Capabilities: &[]string{"always_on"},
		Os:           Ptr(SandboxCreateOsMacos),
		Reservation:  &SandboxReservation{AcceptMinimumCharge: Ptr(true)},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"capabilities":["always_on"],"os":"macos","reservation":{"accept_minimum_charge":true}}`
	if !reflect.DeepEqual(sentJSON(t, f.calls[0].Body), sentJSON(t, want)) {
		t.Fatalf("sent %s", f.calls[0].Body)
	}
	if _, err := c.Projects.Create(ctx, ProjectCreate{Name: "p", MaxAlwaysOnSandboxes: Ptr(2), MaxEgressGb: NullableValue(50.0)}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(sentJSON(t, f.calls[1].Body), sentJSON(t, `{"name":"p","max_always_on_sandboxes":2,"max_egress_gb":50}`)) {
		t.Fatalf("project create sent %s", f.calls[1].Body)
	}
	if _, err := c.Projects.Update(ctx, "prj_1", ProjectUpdate{MaxEgressGb: Null[float64]()}); err != nil {
		t.Fatal(err)
	}
	if f.calls[2].Body != `{"max_egress_gb":null}` {
		t.Fatalf("project update sent %s", f.calls[2].Body)
	}
	for name, body := range map[string]any{
		"KeyCreate": KeyCreate{ProjectID: "prj_1", MaxEgressGb: NullableValue(1.5)},
		"KeyUpdate": KeyUpdate{MaxEgressGb: Null[float64]()},
	} {
		raw, _ := json.Marshal(body)
		if !strings.Contains(string(raw), `"max_egress_gb":`) {
			t.Errorf("%s: %s", name, raw)
		}
	}
}

func TestSandboxReadsAlwaysOnNetworkUsageAndTimeouts(t *testing.T) {
	body := `{"id":"sbx_0000000000000000000000a1","project_id":"prj_1","created_at":"2026-01-01T00:00:00Z","status":"paused",
		"status_reason":"always_on_budget","always_on":true,
		"always_on_window":{"charged_usd":10,"held_usd":6,"renewals":1,"window_ends_at":"2026-01-02T00:00:00Z","next_renewal_at":null},
		"network_usage":{"egress_bytes":200000000,"ingress_bytes":900000,"status":"measured","read_at":"2026-01-01T00:10:00Z",
			"egress_cap":{"limit_gb":0.1,"reached_at":"2026-01-01T00:09:00Z","action":"network_blocked"}},
		"cost":{"currency":"USD","cost":0.5,"egress_cost":0.0075,"cost_status":"final"},
		"timeout_seconds":3600,"idle_timeout_seconds":null}`
	sb, err := bodyServer(t, body).Sandboxes.Get(context.Background(), "sbx_0000000000000000000000a1")
	if err != nil {
		t.Fatal(err)
	}
	if !*sb.AlwaysOn || *sb.StatusReason != SandboxStatusReasonAlwaysOnBudget || sb.AlwaysOnWindow.Renewals != 1 || sb.AlwaysOnWindow.HeldUsd != 6 {
		t.Fatalf("always on %+v", sb.SandboxObject)
	}
	nu := sb.NetworkUsage
	if *nu.EgressBytes != 200000000 || nu.Status != SandboxNetworkUsageStatusMeasured || *nu.EgressCap.Action != SandboxEgressCapActionNetworkBlocked {
		t.Fatalf("network %+v", nu)
	}
	if *sb.Cost.EgressCost != 0.0075 || *sb.TimeoutSeconds != 3600 || sb.IdleTimeoutSeconds != nil {
		t.Fatalf("cost %+v timeouts %v %v", sb.Cost, sb.TimeoutSeconds, sb.IdleTimeoutSeconds)
	}
}

func TestProviderEgressAndUsageNetwork(t *testing.T) {
	ctx := context.Background()
	providers := `{"providers":[{"id":"modal","access":"direct","egress":{"status":"listed","usd_per_gib":0.04,"checked_on":"2026-12-01",
		"source":"https://modal.com/pricing","free_allowance":null},"configurations":[{"isolation":"gvisor","os":["linux"],"gpus":[],
		"max_timeout_seconds":86400,"capabilities":["snapshot"],"network_usage":"measured"}]},{"id":"primeintellect","access":"unavailable",
		"egress":{"status":"unknown","usd_per_gib":null},"configurations":[]}],"capabilities":[]}`
	list, err := bodyServer(t, providers).Providers.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	modal := list.Providers[0]
	if modal.Egress.Status != ProviderEgressPriceStatusListed || *modal.Egress.UsdPerGib != 0.04 || modal.Egress.CheckedOn.String() != "2026-12-01" ||
		*modal.Configurations[0].NetworkUsage != ProviderConfigurationNetworkUsageMeasured {
		t.Fatalf("modal %+v", modal)
	}
	if list.Providers[1].Egress.UsdPerGib != nil {
		t.Fatalf("unknown egress price %+v", list.Providers[1].Egress)
	}
	usage := `{"object":"usage","currency":"USD","from":"2026-01-01T00:00:00Z","to":"2026-01-02T00:00:00Z","sandboxes":{"by_provider":[
		{"provider":"modal","sandboxes":1,"cost":1,"egress_bytes":1073741824,"ingress_bytes":5,"egress_cost":0.04,"unknown_network_records":0}]}}`
	rep, err := bodyServer(t, usage).Usage.Get(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := rep.Sandboxes.ByProvider[0]
	if *p.EgressBytes != 1073741824 || *p.EgressCost != 0.04 || *p.IngressBytes != 5 || *p.UnknownNetworkRecords != 0 {
		t.Fatalf("usage %+v", p)
	}
}

func TestSpendCodeOnSandboxFailedError(t *testing.T) {
	const envValue = "env-value-plain-0003"
	failed := `{"id":"sbx_0000000000000000000000f3","project_id":"prj_1","created_at":"2026-01-01T00:00:00Z","status":"failed",
		"failure_reason":"no_capacity","attempts":[{"provider":"daytona","outcome":"error","reason":"no_capacity",
		"detail":"no free slot ` + envValue + `","spend_code":"key_spend_limit_exceeded"}]}`
	_, c := newFakeAPI(t, reply(202, failed, "X-Request-Id", "req_0000000000000000000000f3"))
	_, err := c.Sandboxes.Create(context.Background(), SandboxCreate{Os: Ptr(SandboxCreateOsMacos), Env: &map[string]string{"A": envValue}},
		&CreateSandboxParams{Wait: Ptr(true)})
	var sf *SandboxFailedError
	if !errors.As(err, &sf) || sf.SpendCode != "key_spend_limit_exceeded" || *sf.Attempts[0].SpendCode != AttemptSpendCodeKeySpendLimitExceeded {
		t.Fatalf("got %#v", err)
	}
	if !strings.Contains(err.Error(), "no_capacity (spend code key_spend_limit_exceeded) (request id req_0000000000000000000000f3)") ||
		strings.Contains(err.Error(), envValue) {
		t.Fatalf("message %q", err.Error())
	}
}

func TestNewProviderSlugs(t *testing.T) {
	for _, slug := range []ProviderSlug{ProviderSlugBlaxel, ProviderSlugVercel, ProviderSlugInstabox, ProviderSlugPrimeintellect, ProviderSlugBoat} {
		if !slug.Valid() {
			t.Errorf("%s is not a known slug", slug)
		}
	}
	if ProviderSlug("not-yet-a-provider").Valid() {
		t.Fatal("an unknown slug reads as known")
	}
}
