package meadow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The features of the API spec at 530b305: key features and account id,
// the live desktop link, always-on machines, network usage and egress caps,
// macOS reservations and spend codes, the machine's timeouts, and the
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
	const secretURL = "https://6080-machine.example/vnc.html?tkn=plain-desktop-token-0001"
	body := `{"object":"desktop_stream","machine_id":"mch_0000000000000000000000a1","provider":"daytona","kind":"novnc_page",
		"url":"` + secretURL + `","websocket_url":"wss://6080-machine.example/websockify?tkn=plain-desktop-token-0001",
		"view_only":true,"bearer":true,"expires_at":"2026-01-01T01:00:00Z"}`
	f, c := newFakeAPI(t, reply(200, body), reply(200, strings.Replace(strings.Replace(body, `"novnc_page"`, `"vnc_websocket"`, 1), `"`+secretURL+`"`, "null", 1)))
	h := c.Machines.handle(MachineObject{ID: "mch_0000000000000000000000a1"})
	st, err := h.GetDesktopStream(ctx, &GetDesktopStreamParams{TTLSeconds: Ptr(600), ViewOnly: Ptr(true)})
	if err != nil {
		t.Fatal(err)
	}
	if f.calls[0].Path != "/v1/machines/mch_0000000000000000000000a1/desktop/stream" || f.calls[0].Query != "ttl_seconds=600&view_only=true" {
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
	st, err = c.Machines.GetDesktopStream(ctx, "mch_0000000000000000000000a1", nil)
	if err != nil || st.Kind != DesktopStreamKindVncWebsocket || st.URL != nil || f.calls[1].Query != "" {
		t.Fatalf("vnc_websocket: %v %v %q", st, err, f.calls[1].Query)
	}
}

func TestFeatureDisabledError(t *testing.T) {
	ctx := context.Background()
	_, c := newFakeAPI(t, reply(403, string(fixture(t, "error_feature_disabled.json")), "X-Request-Id", "req_000000000000000000000004"))
	_, err := c.Machines.PreviewRoute(ctx, MachineCreate{Provider: &MachineRouting{Only: &[]MachineProviderRef{"blaxel"}}})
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
	_, err = c.Machines.GetDesktopStream(ctx, "mch_0000000000000000000000a1", nil)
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
	f, c := newFakeAPI(t, reply(202, string(fixture(t, "machine_running.json"))), reply(200, `{"id":"prj_1","name":"p"}`),
		reply(200, `{"id":"prj_1","name":"p"}`))
	_, err := c.Machines.Create(ctx, MachineCreate{
		Capabilities: &[]string{"always_on"},
		Os:           Ptr(MachineCreateOsMacos),
		Reservation:  &MachineReservation{AcceptMinimumCharge: Ptr(true)},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"capabilities":["always_on"],"os":"macos","reservation":{"accept_minimum_charge":true}}`
	if !reflect.DeepEqual(sentJSON(t, f.calls[0].Body), sentJSON(t, want)) {
		t.Fatalf("sent %s", f.calls[0].Body)
	}
	if _, err := c.Projects.Create(ctx, ProjectCreate{Name: "p", MaxAlwaysOnMachines: Ptr(2), MaxEgressGb: NullableValue(50.0)}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(sentJSON(t, f.calls[1].Body), sentJSON(t, `{"name":"p","max_always_on_machines":2,"max_egress_gb":50}`)) {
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

func TestMachineReadsAlwaysOnNetworkUsageAndTimeouts(t *testing.T) {
	body := `{"id":"mch_0000000000000000000000a1","project_id":"prj_1","created_at":"2026-01-01T00:00:00Z","status":"paused",
		"status_reason":"always_on_budget","always_on":true,
		"always_on_window":{"charged_usd":10,"held_usd":6,"renewals":1,"window_ends_at":"2026-01-02T00:00:00Z","next_renewal_at":null},
		"network_usage":{"egress_bytes":200000000,"ingress_bytes":900000,"status":"measured","read_at":"2026-01-01T00:10:00Z",
			"egress_cap":{"limit_gb":0.1,"reached_at":"2026-01-01T00:09:00Z","action":"network_blocked"}},
		"cost":{"currency":"USD","cost":0.5,"egress_cost":0.0075,"cost_status":"final"},
		"timeout_seconds":3600,"idle_timeout_seconds":null}`
	sb, err := bodyServer(t, body).Machines.Get(context.Background(), "mch_0000000000000000000000a1")
	if err != nil {
		t.Fatal(err)
	}
	if !*sb.AlwaysOn || *sb.StatusReason != MachineStatusReasonAlwaysOnBudget || sb.AlwaysOnWindow.Renewals != 1 || sb.AlwaysOnWindow.HeldUsd != 6 {
		t.Fatalf("always on %+v", sb.MachineObject)
	}
	nu := sb.NetworkUsage
	if *nu.EgressBytes != 200000000 || nu.Status != MachineNetworkUsageStatusMeasured || *nu.EgressCap.Action != MachineEgressCapActionNetworkBlocked {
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
	usage := `{"object":"usage","currency":"USD","from":"2026-01-01T00:00:00Z","to":"2026-01-02T00:00:00Z","machines":{"by_provider":[
		{"provider":"modal","machines":1,"cost":1,"egress_bytes":1073741824,"ingress_bytes":5,"egress_cost":0.04,"unknown_network_records":0}]}}`
	rep, err := bodyServer(t, usage).Usage.Get(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := rep.Machines.ByProvider[0]
	if *p.EgressBytes != 1073741824 || *p.EgressCost != 0.04 || *p.IngressBytes != 5 || *p.UnknownNetworkRecords != 0 {
		t.Fatalf("usage %+v", p)
	}
}

func TestSpendCodeOnMachineFailedError(t *testing.T) {
	const envValue = "env-value-plain-0003"
	failed := `{"id":"mch_0000000000000000000000f3","project_id":"prj_1","created_at":"2026-01-01T00:00:00Z","status":"failed",
		"failure_reason":"no_capacity","attempts":[{"provider":"daytona","outcome":"error","reason":"no_capacity",
		"detail":"no free slot ` + envValue + `","spend_code":"key_spend_limit_exceeded"}]}`
	_, c := newFakeAPI(t, reply(202, failed, "X-Request-Id", "req_0000000000000000000000f3"))
	_, err := c.Machines.Create(context.Background(), MachineCreate{Os: Ptr(MachineCreateOsMacos), Env: &map[string]string{"A": envValue}},
		&CreateMachineParams{Wait: Ptr(true)})
	var sf *MachineFailedError
	if !errors.As(err, &sf) || sf.SpendCode != "key_spend_limit_exceeded" || *sf.Attempts[0].SpendCode != AttemptSpendCodeKeySpendLimitExceeded {
		t.Fatalf("got %#v", err)
	}
	if !strings.Contains(err.Error(), "no_capacity (spend code key_spend_limit_exceeded) (request id req_0000000000000000000000f3)") ||
		strings.Contains(err.Error(), envValue) {
		t.Fatalf("message %q", err.Error())
	}
}

func TestNewProviderSlugs(t *testing.T) {
	for _, slug := range []ProviderSlug{
		ProviderSlugBlaxel, ProviderSlugVercel, ProviderSlugInstabox,
		ProviderSlugPrimeintellect, ProviderSlugBoat,
		ProviderSlugBoxd, ProviderSlugByoc, ProviderSlugDigitalocean,
		ProviderSlugAws, ProviderSlugGcp, ProviderSlugRunpod,
		ProviderSlugLambda, ProviderSlugBeam, ProviderSlugModalmodelapis,
	} {
		if !slug.Valid() {
			t.Errorf("%s is not a known slug", slug)
		}
	}
	if ProviderSlug("not-yet-a-provider").Valid() {
		t.Fatal("an unknown slug reads as known")
	}
}

func TestV050MachineCreateFieldsAndQueuedPolling(t *testing.T) {
	ctx := context.Background()
	queued := `{"object":"machine","id":"mch_0000000000000000000000q1","project_id":"prj_1","created_at":"2026-01-01T00:00:00Z","status":"queued",
		"model_access_key_id":"key_0000000000000000000000m1","environment_id":"env_0000000000000000000000e1","no_env":false,
		"auto_extend_on_prompt":true,"private_owner_only":true,"owner_user_id":"usr_0000000000000000000000u1",
		"queue_expires_at":"2026-01-01T01:00:00Z","queue_reason":"capacity","poll_after_seconds":5}`
	running := `{"object":"machine","id":"mch_0000000000000000000000q1","project_id":"prj_1","created_at":"2026-01-01T00:00:00Z","status":"running"}`
	srv, c := newFakeAPI(t, reply(202, queued), reply(200, running))
	m, err := c.Machines.Create(ctx, MachineCreate{
		Resources:           &Resources{Size: Ptr(ResourcesSizeS)},
		Provider:            &MachineRouting{Only: &[]MachineProviderRef{"digitalocean"}, AllEnabled: Ptr(true)},
		ModelAccess:         &MachineModelAccess{},
		TTLSeconds:          Ptr(1800),
		Environment:         Ptr("default"),
		NoEnv:               Ptr(false),
		AutoExtendOnPrompt:  Ptr(true),
		QueueTimeoutSeconds: Ptr(120),
		PrivateOwnerOnly:    Ptr(true),
		AllowReservedLease:  Ptr(false),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	body := srv.calls[0].Body
	for _, want := range []string{
		`"size":"s"`, `"all_enabled":true`, `"model_access":{}`,
		`"ttl_seconds":1800`, `"environment":"default"`, `"queue_timeout_seconds":120`,
		`"private_owner_only":true`, `"allow_reserved_lease":false`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("request body missing %s: %s", want, body)
		}
	}
	if m.Status != MachineStatusQueued || m.ModelAccessKeyID == nil || *m.ModelAccessKeyID != "key_0000000000000000000000m1" ||
		m.EnvironmentID == nil || *m.EnvironmentID != "env_0000000000000000000000e1" ||
		m.QueueReason == nil || *m.QueueReason != "capacity" ||
		m.PollAfterSeconds == nil || *m.PollAfterSeconds != 5 {
		t.Fatalf("unexpected queued machine %+v", m.MachineObject)
	}
	if err := m.WaitRunning(ctx, &WaitRunningParams{Timeout: 5 * time.Second, Interval: 10 * time.Millisecond}); err != nil {
		t.Fatal(err)
	}
	if m.Status != MachineStatusRunning {
		t.Fatalf("expected running after poll, got %s", m.Status)
	}
}

func TestV051PassiveStatusResourcePressureAndKeyFields(t *testing.T) {
	ctx := context.Background()
	snapshot := `{"object":"machine_status","id":"mch_0000000000000000000000s1","status":"running","provider":"runpod",
		"created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z","expires_at":"2026-01-01T01:00:00Z",
		"stale_reconcile_notice":"stored control-plane state without live provider reconciliation"}`
	running := `{"object":"machine","id":"mch_0000000000000000000000s1","project_id":"prj_1","created_at":"2026-01-01T00:00:00Z","status":"running"}`
	metrics := `{"object":"machine_metrics","machine_id":"mch_0000000000000000000000s1","provider":"aws","source":"guest",
		"sampled_at":"2026-01-01T00:00:00Z","cpu":{"count":2,"used_percent":42},"memory":{"used_bytes":100,"total_bytes":200},
		"disk":{"used_bytes":100,"total_bytes":200},
		"resource_pressure":{"level":"warning","memory_pressure_pct":85,"disk_pressure_pct":60,"reasons":["memory_high"],"advisory_only":true}}`
	createdKey := `{"id":"key_0000000000000000000000k1","project_id":"prj_1","created_at":"2026-01-01T00:00:00Z","secret":"mdw_test_00000000000000000000000000000000"}`

	srv, c := newFakeAPI(t, reply(200, snapshot), reply(200, running), reply(200, snapshot), reply(200, metrics), reply(201, createdKey))
	got, err := c.Machines.Status(ctx, "mch_0000000000000000000000s1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != MachineStatusRunning || got.Provider == nil || *got.Provider != "runpod" || got.StaleReconcileNotice == "" {
		t.Fatalf("unexpected status snapshot %+v", got)
	}
	if srv.calls[0].Method != "GET" || srv.calls[0].Path != "/v1/machines/mch_0000000000000000000000s1/status" {
		t.Fatalf("unexpected request %+v", srv.calls[0])
	}

	m, err := c.Machines.Get(ctx, "mch_0000000000000000000000s1")
	if err != nil {
		t.Fatal(err)
	}
	viaHandle, err := m.GetStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if viaHandle.ID != "mch_0000000000000000000000s1" || srv.calls[2].Path != "/v1/machines/mch_0000000000000000000000s1/status" {
		t.Fatalf("unexpected handle status %+v", viaHandle)
	}

	mm, err := c.Machines.Metrics(ctx, "mch_0000000000000000000000s1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if mm.ResourcePressure == nil || mm.ResourcePressure.Level != MachineResourcePressureLevelWarning || !mm.ResourcePressure.AdvisoryOnly {
		t.Fatalf("unexpected resource pressure %+v", mm.ResourcePressure)
	}

	_, err = c.Keys.Create(ctx, KeyCreate{
		ProjectID:               "prj_1",
		ModelLimit:              NullableValue(10.0),
		MachineLimit:            NullableValue(20.0),
		LimitAction:             NullableValue(KeyCreateLimitActionPauseMachines),
		ToolHold:                Ptr(KeyCreateToolHoldEstimated),
		SpendHeaders:            Ptr(true),
		AllowedMachineProviders: &[]KeyCreateAllowedMachineProviders{KeyCreateAllowedMachineProvidersAws, KeyCreateAllowedMachineProvidersGcp, KeyCreateAllowedMachineProvidersRunpod},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"tool_hold":"estimated"`, `"spend_headers":true`, `"aws"`, `"gcp"`, `"runpod"`} {
		if !strings.Contains(srv.calls[4].Body, want) {
			t.Errorf("key create body missing %s: %s", want, srv.calls[4].Body)
		}
	}
}

func TestV052AlertPreferencesCachedOnlyAndProviders(t *testing.T) {
	ctx := context.Background()
	prefs := `{"object":"project_alert_preferences","project_id":"prj_1","revision":"r1.c1","updated_at":"2026-01-01T00:00:00Z","can_edit":true,
		"channels":{"email":true,"webhook":true},"destinations":{"email_ready":true,"webhook_configured":true,"budget_email_configured":false},
		"events":[{"event_type":"budget.threshold_crossed","category":"budgets","stage":"live","label":"Budget threshold reached",
		"description":"Triggers when spend crosses a threshold.","defaults":{"email":true,"webhook":true},"email":true,"webhook":false,
		"email_state":"active","webhook_state":"off"}]}`
	metrics := `{"object":"machine_metrics","machine_id":"mch_0000000000000000000000s1","provider":"e2b","source":"control_plane","sampled_at":"2026-01-01T00:00:00Z"}`
	createdKey := `{"id":"key_0000000000000000000000k1","project_id":"prj_1","created_at":"2026-01-01T00:00:00Z","secret":"mdw_test_00000000000000000000000000000000"}`

	srv, c := newFakeAPI(t, reply(200, prefs), reply(200, prefs), reply(200, metrics), reply(201, createdKey))
	got, err := c.Projects.GetAlertPreferences(ctx, "prj_1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Revision != "r1.c1" || len(got.Events) != 1 || got.Events[0].WebhookState != AlertDeliveryStateAlertDeliveryStateOff {
		t.Fatalf("unexpected alert preferences %+v", got)
	}
	if srv.calls[0].Method != "GET" || srv.calls[0].Path != "/v1/projects/prj_1/alert-preferences" {
		t.Fatalf("unexpected request %+v", srv.calls[0])
	}

	saved, err := c.Projects.SetAlertPreferences(ctx, "prj_1", ProjectAlertPreferencesWrite{
		Revision:  "r1.c1",
		Channels:  AlertChannels{Email: true, Webhook: true},
		Overrides: []AlertOverride{{EventType: AlertEventTypeAlertEventBudgetThresholdCrossed, Email: true, Webhook: false}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.ProjectID != "prj_1" || srv.calls[1].Method != "PUT" || !strings.Contains(srv.calls[1].Body, `"budget.threshold_crossed"`) {
		t.Fatalf("unexpected put alert preferences %+v body=%s", saved, srv.calls[1].Body)
	}

	_, err = c.Machines.Metrics(ctx, "mch_0000000000000000000000s1", &GetMachineMetricsParams{CachedOnly: Ptr(true)})
	if err != nil {
		t.Fatal(err)
	}
	if srv.calls[2].Query != "cached_only=true" {
		t.Fatalf("expected cached_only=true, got %q", srv.calls[2].Query)
	}

	_, err = c.Keys.Create(ctx, KeyCreate{
		ProjectID:               "prj_1",
		AllowedProviders:        &[]KeyCreateAllowedProviders{KeyCreateAllowedProvidersModalmodelapis},
		AllowedMachineProviders: &[]KeyCreateAllowedMachineProviders{KeyCreateAllowedMachineProvidersLambda, KeyCreateAllowedMachineProvidersBeam},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"modalmodelapis"`, `"lambda"`, `"beam"`} {
		if !strings.Contains(srv.calls[3].Body, want) {
			t.Errorf("key create body missing %s: %s", want, srv.calls[3].Body)
		}
	}
}

func TestV053BudgetNotificationChannelAndAlertUnavailable(t *testing.T) {
	ctx := context.Background()
	budgetJSON := string(fixture(t, "budget.json"))
	prefs := `{"object":"project_alert_preferences","project_id":"prj_1","revision":"r1.c1","updated_at":"2026-01-01T00:00:00Z","can_edit":true,
		"channels":{"email":true,"webhook":true},"destinations":{"email_ready":true,"webhook_configured":false,"budget_email_configured":true},
		"events":[{"event_type":"budget.threshold_crossed","category":"budgets","stage":"live","label":"Budget threshold reached",
		"description":"Triggers when spend crosses a threshold.","defaults":{"email":true,"webhook":true},"email":true,"webhook":true,
		"email_state":"unavailable","webhook_state":"missing_destination","unavailable_reason":"Email delivery is not configured on this deployment."}]}`

	srv, c := newFakeAPI(t, reply(200, budgetJSON), reply(200, budgetJSON), reply(200, prefs))
	ts := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	updated, err := c.Budgets.UpdateProjectNotificationChannel(ctx, "prj_1", BudgetNotificationChannelPatch{
		ExpectedUpdatedAt: ts,
		NotificationChannel: NullableValue(struct {
			Recipients []string                                              `json:"recipients"`
			Type       BudgetNotificationChannelPatchNotificationChannelType `json:"type"`
		}{
			Type:       BudgetNotificationChannelPatchNotificationChannelTypeEmail,
			Recipients: []string{"ops@example.com"},
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.LimitUsd != 100 || srv.calls[0].Method != "PATCH" || srv.calls[0].Path != "/v1/projects/prj_1/budget/notification-channel" {
		t.Fatalf("unexpected patch call %+v budget=%+v", srv.calls[0], updated)
	}
	for _, want := range []string{`"expected_updated_at":"2026-01-01T00:00:00Z"`, `"ops@example.com"`} {
		if !strings.Contains(srv.calls[0].Body, want) {
			t.Errorf("patch body missing %s: %s", want, srv.calls[0].Body)
		}
	}

	_, err = c.Budgets.UpdateProjectNotificationChannel(ctx, "prj_1", BudgetNotificationChannelPatch{
		ExpectedUpdatedAt: ts,
		NotificationChannel: Null[struct {
			Recipients []string                                              `json:"recipients"`
			Type       BudgetNotificationChannelPatchNotificationChannelType `json:"type"`
		}](),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(srv.calls[1].Body, `"notification_channel":null`) {
		t.Errorf("expected null notification_channel, got %s", srv.calls[1].Body)
	}

	gotPrefs, err := c.Projects.GetAlertPreferences(ctx, "prj_1")
	if err != nil {
		t.Fatal(err)
	}
	if len(gotPrefs.Events) != 1 ||
		gotPrefs.Events[0].EmailState != AlertDeliveryStateAlertDeliveryStateUnavailable ||
		gotPrefs.Events[0].UnavailableReason == nil ||
		*gotPrefs.Events[0].UnavailableReason != "Email delivery is not configured on this deployment." {
		t.Fatalf("unexpected alert preferences %+v", gotPrefs)
	}
}

func TestV054MachineResumedAtAndBYOCPlacement(t *testing.T) {
	ctx := context.Background()
	pausedAt := time.Date(2026, 12, 16, 1, 0, 0, 0, time.UTC)
	resumedAt := time.Date(2026, 12, 16, 2, 30, 45, 0, time.UTC)

	// JSON round-trip preserves both paused_at and resumed_at on MachineObject and Machine.
	raw := `{"id":"mch_0000000000000000000000r1","object":"machine","status":"paused","paused_at":"2026-12-16T01:00:00Z","resumed_at":"2026-12-16T02:30:45Z"}`
	var obj MachineObject
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		t.Fatal(err)
	}
	if obj.PausedAt == nil || !obj.PausedAt.Equal(pausedAt) {
		t.Fatalf("MachineObject.PausedAt = %v, want %v", obj.PausedAt, pausedAt)
	}
	if obj.ResumedAt == nil || !obj.ResumedAt.Equal(resumedAt) {
		t.Fatalf("MachineObject.ResumedAt = %v, want %v", obj.ResumedAt, resumedAt)
	}
	encodedObj, err := json.Marshal(obj)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"paused_at":"2026-12-16T01:00:00Z"`, `"resumed_at":"2026-12-16T02:30:45Z"`} {
		if !strings.Contains(string(encodedObj), want) {
			t.Errorf("MachineObject round-trip JSON missing %s: %s", want, encodedObj)
		}
	}

	var handle Machine
	if err := json.Unmarshal([]byte(raw), &handle); err != nil {
		t.Fatal(err)
	}
	if handle.PausedAt == nil || !handle.PausedAt.Equal(pausedAt) {
		t.Fatalf("Machine.PausedAt = %v, want %v", handle.PausedAt, pausedAt)
	}
	if handle.ResumedAt == nil || !handle.ResumedAt.Equal(resumedAt) {
		t.Fatalf("Machine.ResumedAt = %v, want %v", handle.ResumedAt, resumedAt)
	}
	encodedHandle, err := json.Marshal(handle)
	if err != nil {
		t.Fatal(err)
	}
	var roundTripped Machine
	if err := json.Unmarshal(encodedHandle, &roundTripped); err != nil {
		t.Fatal(err)
	}
	if roundTripped.PausedAt == nil || !roundTripped.PausedAt.Equal(pausedAt) ||
		roundTripped.ResumedAt == nil || !roundTripped.ResumedAt.Equal(resumedAt) {
		t.Fatalf("Machine round-trip lost timestamps: paused_at=%v resumed_at=%v raw=%s", roundTripped.PausedAt, roundTripped.ResumedAt, encodedHandle)
	}

	// Resume updates Machine.ResumedAt and clears PausedAt; BYOC create sends isolation + provider.only.
	resumedJSON := `{"id":"mch_0000000000000000000000r1","object":"machine","status":"running","paused_at":null,"resumed_at":"2026-12-16T02:30:45Z"}`
	byocCreatedJSON := `{"id":"mch_0000000000000000000000b1","object":"machine","status":"running","provider":"byoc","isolation":"host"}`
	srv, c := newFakeAPI(t, reply(200, resumedJSON), reply(201, byocCreatedJSON))

	m := c.Machines.handle(obj)
	if err := m.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	if m.Status != MachineStatusRunning || m.PausedAt != nil || m.ResumedAt == nil || !m.ResumedAt.Equal(resumedAt) {
		t.Fatalf("after Resume: status=%s paused_at=%v resumed_at=%v", m.Status, m.PausedAt, m.ResumedAt)
	}

	byocMachine, err := c.Machines.Create(ctx, MachineCreate{
		Isolation: Ptr(MachineCreateIsolationHost),
		Provider: &MachineRouting{
			Only: &[]MachineProviderRef{"byoc"},
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if byocMachine.ID != "mch_0000000000000000000000b1" {
		t.Fatalf("unexpected BYOC machine %+v", byocMachine)
	}
	for _, want := range []string{`"isolation":"host"`, `"only":["byoc"]`} {
		if !strings.Contains(srv.calls[1].Body, want) {
			t.Errorf("BYOC create body missing %s: %s", want, srv.calls[1].Body)
		}
	}
}

func TestV055MachineLifetimeAndPriceCap(t *testing.T) {
	ctx := context.Background()
	srv, c := newFakeAPI(t,
		reply(201, `{"id":"mch_0001","status":"running","auto_extend_while_active":true}`),
		reply(200, `{"id":"mch_0001","status":"running","expires_at":"2026-12-17T12:01:00Z"}`))
	m, err := c.Machines.Create(ctx, MachineCreate{
		AutoExtendWhileActive: Ptr(true),
		Provider:              &MachineRouting{MaxUSDPerHour: Ptr(json.Number("0.50"))},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if m.AutoExtendWhileActive == nil || !*m.AutoExtendWhileActive {
		t.Fatal("missing activity extension setting")
	}
	for _, field := range []string{`"auto_extend_while_active":true`, `"max_usd_per_hour":0.50`} {
		if !strings.Contains(srv.calls[0].Body, field) {
			t.Errorf("create omitted %s", field)
		}
	}
	updated, err := c.Machines.Update(ctx, m.ID, MachineUpdate{ExtendBySeconds: Ptr(60)})
	if err != nil {
		t.Fatal(err)
	}
	if srv.calls[1].Body != `{"extend_by_seconds":60}` || updated.ExpiresAt == nil || updated.ExpiresAt.Format(time.RFC3339) != "2026-12-17T12:01:00Z" {
		t.Fatal("unexpected lifetime extension request or expiry")
	}
}

func TestV055InboxDelivery(t *testing.T) {
	srv, c := newFakeAPI(t, reply(201, `{"id":"msg_0001"}`), reply(200, `{"data":[{"id":"msg_0001","body":"ready"}]}`))
	ctx := context.Background()
	sent, err := c.Machines.SendInboxMessage(ctx, "mch_0001", SendMachineInboxMessageRequest{Body: "ready", IdempotencyKey: Ptr("delivery-0001")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if srv.calls[0].Header.Get("Idempotency-Key") != "delivery-0001" {
		t.Fatal("inbox header must match the body key")
	}
	messages, err := c.Machines.ListInboxMessages(ctx, "mch_0001", &ListMachineInboxMessagesParams{IncludeAcked: Ptr(true)})
	if err != nil {
		t.Fatal(err)
	}
	if srv.calls[1].Query != "include_acked=true" || len(messages) != 1 || messages[0].ID != sent.ID || messages[0].Body != "ready" {
		t.Fatal("unexpected inbox query or message")
	}
}

func TestV056DeleteBusChannelAndListFilters(t *testing.T) {
	ctx := context.Background()
	srv, c := newFakeAPI(t,
		reply(204, ``),
		reply(200, `{"object":"list","has_more":true,"next_cursor":"cur_1","data":[{"id":"mch_0001","status":"running"}]}`),
		reply(200, `{"object":"list","has_more":false,"data":[{"id":"mch_0002","status":"paused"}]}`),
		reply(200, `{"object":"list","has_more":false,"data":[{"id":"key_0001","project_id":"prj_0001"}]}`))

	if err := c.Bus.DeleteChannel(ctx, "alerts"); err != nil {
		t.Fatal(err)
	}
	if srv.calls[0].Method != http.MethodDelete || srv.calls[0].Path != "/v1/bus/channels/alerts" {
		t.Fatalf("unexpected delete channel call: %+v", srv.calls[0])
	}

	page, err := c.Machines.List(ctx, &ListMachinesParams{ActiveOnly: Ptr(true)})
	if err != nil {
		t.Fatal(err)
	}
	var machineIDs []string
	for m, err := range page.All(ctx) {
		if err != nil {
			t.Fatal(err)
		}
		machineIDs = append(machineIDs, m.ID)
	}
	if len(machineIDs) != 2 || machineIDs[0] != "mch_0001" || machineIDs[1] != "mch_0002" {
		t.Fatalf("unexpected machines: %v", machineIDs)
	}
	if srv.calls[1].Query != "active_only=true" || !strings.Contains(srv.calls[2].Query, "active_only=true") || !strings.Contains(srv.calls[2].Query, "cursor=cur_1") {
		t.Fatalf("active_only not sent across pages: %q, %q", srv.calls[1].Query, srv.calls[2].Query)
	}

	keysPage, err := c.Keys.List(ctx, &ListKeysParams{ProjectID: Ptr("prj_0001")})
	if err != nil {
		t.Fatal(err)
	}
	if srv.calls[3].Query != "project_id=prj_0001" || len(keysPage.Data) != 1 || keysPage.Data[0].ID != "key_0001" {
		t.Fatalf("unexpected keys list call %q or data %+v", srv.calls[3].Query, keysPage.Data)
	}
}

func TestV056AgentCredentialRenameAndUserAgentLogins(t *testing.T) {
	ctx := context.Background()
	srv, c := newFakeAPI(t,
		reply(200, `{"id":"ac_0001","agent":"claude-code","name":"work-claude","last4":"0000","created_at":"2026-12-22T00:00:00Z","updated_at":"2026-12-22T00:01:00Z"}`),
		reply(201, `{"id":"login_0001","agent":"claude-code","name":"work","status":"pending","interval_seconds":5,"expires_at":"2026-12-22T00:10:00Z"}`),
		reply(200, `{"id":"login_0001","agent":"claude-code","name":"work","status":"pending","interval_seconds":5,"expires_at":"2026-12-22T00:10:00Z"}`),
		reply(200, `{"id":"login_0001","agent":"claude-code","name":"work","status":"connected","interval_seconds":5,"expires_at":"2026-12-22T00:10:00Z"}`),
		reply(200, `{"id":"login_0001","agent":"claude-code","name":"work","status":"cancelled","interval_seconds":5,"expires_at":"2026-12-22T00:10:00Z"}`))

	ts := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	renamed, err := c.AgentCredentials.Rename(ctx, AgentClaudeCode, "personal", AgentCredentialPatch{
		Name:              "work-claude",
		ExpectedUpdatedAt: &ts,
	})
	if err != nil {
		t.Fatal(err)
	}
	if srv.calls[0].Method != http.MethodPatch || srv.calls[0].Path != "/v1/agent-credentials/claude-code/personal" || renamed.Name != "work-claude" {
		t.Fatalf("unexpected rename call %+v or result %+v", srv.calls[0], renamed)
	}
	if !strings.Contains(srv.calls[0].Body, `"name":"work-claude"`) || !strings.Contains(srv.calls[0].Body, `"expected_updated_at":"2026-12-22T00:00:00Z"`) {
		t.Fatalf("unexpected rename body: %s", srv.calls[0].Body)
	}

	started, err := c.UserAgentLogins.Start(ctx, StartProjectAgentLoginRequest{Agent: "claude-code", Name: "work"})
	if err != nil {
		t.Fatal(err)
	}
	if srv.calls[1].Method != http.MethodPost || srv.calls[1].Path != "/v1/agent-logins" || started.ID != "login_0001" {
		t.Fatalf("unexpected start login call %+v", srv.calls[1])
	}
	if _, err := c.UserAgentLogins.Get(ctx, started.ID); err != nil {
		t.Fatal(err)
	}
	if srv.calls[2].Method != http.MethodGet || srv.calls[2].Path != "/v1/agent-logins/login_0001" {
		t.Fatalf("unexpected get login call %+v", srv.calls[2])
	}
	submitted, err := c.UserAgentLogins.SubmitCode(ctx, started.ID, SubmitProjectAgentLoginCodeRequest{Code: Ptr("code-0001")})
	if err != nil {
		t.Fatal(err)
	}
	if srv.calls[3].Method != http.MethodPost || srv.calls[3].Path != "/v1/agent-logins/login_0001/code" || submitted.Status != "connected" {
		t.Fatalf("unexpected submit code call %+v", srv.calls[3])
	}
	cancelled, err := c.UserAgentLogins.Cancel(ctx, started.ID)
	if err != nil {
		t.Fatal(err)
	}
	if srv.calls[4].Method != http.MethodDelete || srv.calls[4].Path != "/v1/agent-logins/login_0001" || cancelled.Status != "cancelled" {
		t.Fatalf("unexpected cancel login call %+v", srv.calls[4])
	}
}

func TestV056AgentProfilesAndUserAPIKeys(t *testing.T) {
	ctx := context.Background()
	srv, c := newFakeAPI(t,
		reply(201, `{"id":"apf_0001","name":"work","is_default":true,"harnesses":{"codex":{"auth_mode":"project_relay"}},"created_by_user_id":"usr_1","created_at":"2026-12-22T00:00:00Z","updated_at":"2026-12-22T00:00:00Z"}`),
		reply(200, `{"object":"list","has_more":false,"data":[{"id":"apf_0001","name":"work","is_default":true,"harnesses":{"codex":{"auth_mode":"project_relay"}},"created_by_user_id":"usr_1","created_at":"2026-12-22T00:00:00Z","updated_at":"2026-12-22T00:00:00Z"}]}`),
		reply(200, `{"id":"apf_0001","name":"work","is_default":true,"harnesses":{"codex":{"auth_mode":"project_relay"}},"created_by_user_id":"usr_1","created_at":"2026-12-22T00:00:00Z","updated_at":"2026-12-22T00:00:00Z"}`),
		reply(200, `{"id":"apf_0001","name":"work","is_default":false,"harnesses":{"codex":{"auth_mode":"project_relay"}},"created_by_user_id":"usr_1","created_at":"2026-12-22T00:00:00Z","updated_at":"2026-12-22T00:01:00Z"}`),
		reply(204, ``),
		reply(200, `{"id":"uak_0001","provider":"anthropic","name":"default","last4":"0000","created_by_user_id":"usr_1","created_at":"2026-12-22T00:00:00Z","updated_at":"2026-12-22T00:00:00Z"}`),
		reply(200, `{"id":"uak_0002","provider":"azure","name":"work","last4":"0000","created_by_user_id":"usr_1","created_at":"2026-12-22T00:00:00Z","updated_at":"2026-12-22T00:00:00Z"}`),
		reply(200, `{"object":"list","has_more":false,"data":[{"id":"uak_0001","provider":"anthropic","name":"default","last4":"0000","created_by_user_id":"usr_1","created_at":"2026-12-22T00:00:00Z","updated_at":"2026-12-22T00:00:00Z"}]}`),
		reply(204, ``),
		reply(204, ``),
		reply(201, `{"id":"mch_0001","status":"running"}`))

	prof, err := c.AgentProfiles.Create(ctx, AgentProfileCreate{
		Name:      "work",
		IsDefault: Ptr(true),
		Harnesses: map[string]AgentHarnessConfig{
			"codex": {AuthMode: AgentAuthModeProjectRelay},
		},
	})
	if err != nil || prof.ID != "apf_0001" || srv.calls[0].Path != "/v1/agent-profiles" {
		t.Fatalf("create profile: %v %+v %+v", err, prof, srv.calls[0])
	}
	profs, err := c.AgentProfiles.List(ctx)
	if err != nil || len(profs) != 1 || profs[0].Name != "work" {
		t.Fatalf("list profiles: %v %+v", err, profs)
	}
	got, err := c.AgentProfiles.Get(ctx, "work")
	if err != nil || got.ID != "apf_0001" || srv.calls[2].Path != "/v1/agent-profiles/work" {
		t.Fatalf("get profile: %v %+v", err, got)
	}
	updated, err := c.AgentProfiles.Update(ctx, "work", AgentProfilePatch{IsDefault: Ptr(false)})
	if err != nil || updated.IsDefault || srv.calls[3].Method != http.MethodPatch || srv.calls[3].Body != `{"is_default":false}` {
		t.Fatalf("update profile: %v %+v %+v", err, updated, srv.calls[3])
	}
	if err := c.AgentProfiles.Delete(ctx, "work"); err != nil || srv.calls[4].Method != http.MethodDelete || srv.calls[4].Path != "/v1/agent-profiles/work" {
		t.Fatalf("delete profile: %v %+v", err, srv.calls[4])
	}

	var strCreds UserAPIKeyCredentials
	if err := strCreds.FromUserAPIKeyString("sk-test-plain-0000"); err != nil {
		t.Fatal(err)
	}
	k1, err := c.UserAPIKeys.Put(ctx, PersonalAPIKeyProviderAnthropic, "", UserAPIKeyPut{Credentials: &strCreds})
	if err != nil || k1.ID != "uak_0001" || srv.calls[5].Path != "/v1/user-api-keys/anthropic" || srv.calls[5].Body != `{"credentials":"sk-test-plain-0000"}` {
		t.Fatalf("put default user api key: %v %+v %+v", err, k1, srv.calls[5])
	}
	var objCreds UserAPIKeyCredentials
	if err := objCreds.FromUserAPIKeyObject(UserAPIKeyObject{"api_key": "az-test-0000", "endpoint": "https://res.openai.azure.com"}); err != nil {
		t.Fatal(err)
	}
	k2, err := c.UserAPIKeys.Put(ctx, PersonalAPIKeyProviderAzure, "work", UserAPIKeyPut{Credentials: &objCreds, CreateOnly: Ptr(true)})
	if err != nil || k2.ID != "uak_0002" || srv.calls[6].Path != "/v1/user-api-keys/azure/work" || !strings.Contains(srv.calls[6].Body, `"create_only":true`) {
		t.Fatalf("put named user api key: %v %+v %+v", err, k2, srv.calls[6])
	}
	list, err := c.UserAPIKeys.List(ctx)
	if err != nil || len(list) != 1 || list[0].ID != "uak_0001" {
		t.Fatalf("list user api keys: %v %+v", err, list)
	}
	if err := c.UserAPIKeys.Delete(ctx, PersonalAPIKeyProviderAnthropic, ""); err != nil || srv.calls[8].Path != "/v1/user-api-keys/anthropic" {
		t.Fatalf("delete default user api key: %v %+v", err, srv.calls[8])
	}
	if err := c.UserAPIKeys.Delete(ctx, PersonalAPIKeyProviderAzure, "work"); err != nil || srv.calls[9].Path != "/v1/user-api-keys/azure/work" {
		t.Fatalf("delete named user api key: %v %+v", err, srv.calls[9])
	}
	if _, err := c.Machines.Create(ctx, MachineCreate{Profile: Ptr("work")}, nil); err != nil || !strings.Contains(srv.calls[10].Body, `"profile":"work"`) {
		t.Fatalf("create machine with profile: %v %+v", err, srv.calls[10])
	}
}
