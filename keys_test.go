package meadow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestKeysListSourceFilterAndFields(t *testing.T) {
	const listBody = `{"object":"list","data":[{` +
		`"id":"key_0000000000000000000000k1","project_id":"prj_0000000000000000000000p1",` +
		`"created_at":"2026-01-01T00:00:00Z","source":"api","spend_headers":true,` +
		`"limit":10.0,"usage":2.5,"limit_remaining":7.5,"limit_reserved":1.25,"limit_available":6.25,` +
		`"limit_action":"pause_sandboxes","tool_hold":"estimated","tool_hold_effect":"holds estimated tool spend",` +
		`"zdr_stored_objects":{"files":1,"batches":2,"message_batches":0,"cached_contents":3,"responses":4,"interactions":0,"unreachable":0}` +
		`}],"has_more":false}`
	f, c := newFakeAPI(t, reply(200, listBody), reply(200, `{"object":"list","data":[],"has_more":false}`))
	ctx := context.Background()

	page, err := c.Keys.List(ctx, &ListKeysParams{Source: Ptr(ListKeysParamsSourceAPI)})
	if err != nil {
		t.Fatal(err)
	}
	if f.calls[0].Query != "source=api" {
		t.Fatalf("query = %q, want source=api", f.calls[0].Query)
	}
	if len(page.Data) != 1 {
		t.Fatalf("got %d keys", len(page.Data))
	}
	k := page.Data[0]
	if k.Source == nil || *k.Source != KeySourceAPI {
		t.Fatalf("source = %v, want api", k.Source)
	}
	if k.SpendHeaders == nil || !*k.SpendHeaders {
		t.Fatalf("spend_headers = %v, want true", k.SpendHeaders)
	}
	if k.LimitAction == nil || *k.LimitAction != KeyLimitActionPauseSandboxes {
		t.Fatalf("limit_action = %v, want pause_sandboxes", k.LimitAction)
	}
	if k.LimitReserved == nil || *k.LimitReserved != 1.25 {
		t.Fatalf("limit_reserved = %v, want 1.25", k.LimitReserved)
	}
	if k.LimitAvailable == nil || *k.LimitAvailable != 6.25 {
		t.Fatalf("limit_available = %v, want 6.25", k.LimitAvailable)
	}
	if k.ToolHold == nil || *k.ToolHold != KeyToolHoldEstimated {
		t.Fatalf("tool_hold = %v, want estimated", k.ToolHold)
	}
	if k.ToolHoldEffect == nil || *k.ToolHoldEffect != "holds estimated tool spend" {
		t.Fatalf("tool_hold_effect = %v", k.ToolHoldEffect)
	}
	if k.ZdrStoredObjects == nil || k.ZdrStoredObjects.Files != 1 || k.ZdrStoredObjects.CachedContents != 3 || k.ZdrStoredObjects.Responses != 4 {
		t.Fatalf("zdr_stored_objects = %+v", k.ZdrStoredObjects)
	}

	if _, err := c.Keys.List(ctx, &ListKeysParams{Source: Ptr(ListKeysParamsSourcePlayground)}); err != nil {
		t.Fatal(err)
	}
	if f.calls[1].Query != "source=playground" {
		t.Fatalf("query = %q, want source=playground", f.calls[1].Query)
	}
}

func TestKeysCreateAndUpdateSpendAndLimitFields(t *testing.T) {
	const createdSecret = "mdw_00000000000000000000secret01"
	const createResp = `{"id":"key_0000000000000000000000k2","project_id":"prj_0000000000000000000000p1",` +
		`"created_at":"2026-01-01T00:00:00Z","source":"api","spend_headers":true,` +
		`"limit":20.0,"limit_reserved":0.5,"limit_available":19.5,"limit_action":"pause_sandboxes",` +
		`"tool_hold":"estimated","secret":"` + createdSecret + `"}`
	const updateResp = `{"id":"key_0000000000000000000000k2","project_id":"prj_0000000000000000000000p1",` +
		`"created_at":"2026-01-01T00:00:00Z","spend_headers":false,"limit_action":null,"tool_hold":"strict"}`

	f, c := newFakeAPI(t, reply(201, createResp), reply(200, updateResp), reply(200, updateResp))
	ctx := context.Background()

	created, err := c.Keys.Create(ctx, KeyCreate{
		ProjectID:    "prj_0000000000000000000000p1",
		Limit:        NullableValue(20.0),
		LimitAction:  NullableValue(KeyCreateLimitActionPauseSandboxes),
		SpendHeaders: Ptr(true),
		ToolHold:     Ptr(KeyCreateToolHoldEstimated),
	})
	if err != nil {
		t.Fatal(err)
	}
	wantCreate := map[string]any{
		"project_id":    "prj_0000000000000000000000p1",
		"limit":         20.0,
		"limit_action":  "pause_sandboxes",
		"spend_headers": true,
		"tool_hold":     "estimated",
	}
	if got := sentJSON(t, f.calls[0].Body); !reflect.DeepEqual(got, wantCreate) {
		t.Fatalf("create body = %v, want %v", got, wantCreate)
	}
	if created.Secret == nil || *created.Secret != createdSecret {
		t.Fatalf("secret not decoded")
	}
	if created.LimitAvailable == nil || *created.LimitAvailable != 19.5 ||
		created.SpendHeaders == nil || !*created.SpendHeaders ||
		created.LimitAction == nil || *created.LimitAction != KeyLimitActionPauseSandboxes {
		t.Fatalf("created key fields = %+v", created)
	}
	for _, out := range []string{
		fmt.Sprintf("%v", created), fmt.Sprintf("%+v", created), fmt.Sprintf("%#v", created),
		fmt.Sprintf("%s", created), created.String(), created.GoString(),
		fmt.Sprintf("%+v", *created),
	} {
		if strings.Contains(out, createdSecret) {
			t.Fatalf("CreatedKey leaked secret in %s", out)
		}
		if !strings.Contains(out, "[redacted]") {
			t.Fatalf("CreatedKey missing [redacted] in %s", out)
		}
	}

	updated, err := c.Keys.Update(ctx, "key_0000000000000000000000k2", KeyUpdate{
		LimitAction:  NullableValue(KeyUpdateLimitActionPauseSandboxes),
		SpendHeaders: Ptr(false),
		ToolHold:     Ptr(KeyUpdateToolHoldStrict),
	})
	if err != nil {
		t.Fatal(err)
	}
	wantUpdate := map[string]any{
		"limit_action":  "pause_sandboxes",
		"spend_headers": false,
		"tool_hold":     "strict",
	}
	if got := sentJSON(t, f.calls[1].Body); !reflect.DeepEqual(got, wantUpdate) {
		t.Fatalf("update body = %v, want %v", got, wantUpdate)
	}
	if updated.SpendHeaders == nil || *updated.SpendHeaders || updated.ToolHold == nil || *updated.ToolHold != KeyToolHoldStrict {
		t.Fatalf("updated key = %+v", updated)
	}

	if _, err := c.Keys.Update(ctx, "key_0000000000000000000000k2", KeyUpdate{
		LimitAction: Null[KeyUpdateLimitAction](),
	}); err != nil {
		t.Fatal(err)
	}
	if f.calls[2].Body != `{"limit_action":null}` {
		t.Fatalf("clear limit_action sent %s, want {\"limit_action\":null}", f.calls[2].Body)
	}
}

func TestSandboxPausedDeleteAtAndSpendLimitStatusReason(t *testing.T) {
	const pausedBody = `{"id":"sbx_000000000000000000000001","project_id":"prj_0000000000000000000000p1",` +
		`"status":"paused","status_reason":"spend_limit","created_at":"2026-01-01T00:00:00Z",` +
		`"paused_at":"2026-01-01T00:10:00Z","paused_delete_at":"2026-01-02T00:10:00Z"}`
	_, c := newFakeAPI(t, reply(200, pausedBody))
	sb, err := c.Sandboxes.Get(context.Background(), "sbx_000000000000000000000001")
	if err != nil {
		t.Fatal(err)
	}
	if sb.StatusReason == nil || *sb.StatusReason != SandboxStatusReasonSpendLimit {
		t.Fatalf("status_reason = %v, want spend_limit", sb.StatusReason)
	}
	wantDeleteAt := time.Date(2026, 1, 2, 0, 10, 0, 0, time.UTC)
	if sb.PausedDeleteAt == nil || !sb.PausedDeleteAt.Equal(wantDeleteAt) {
		t.Fatalf("paused_delete_at = %v, want %v", sb.PausedDeleteAt, wantDeleteAt)
	}
}

func TestUsageListRequestsOutcomeFilterAndTrailFields(t *testing.T) {
	const respBody = `{"object":"list","data":[{` +
		`"id":"req_0000000000000000000000u1","occurred_at":"2026-01-01T00:00:00Z",` +
		`"project_id":"prj_0000000000000000000000p1","key_id":"key_0000000000000000000000k1",` +
		`"kind":"model","provider":"openai","model":"gpt-5","format":"chat_completions",` +
		`"attempts":2,"usage_status":"measured","outcome":"cut_by_limit","last_provider_status":200,` +
		`"committed_early":true,"excess_usd":0.15,"provider_key_name":"primary",` +
		`"attempts_detail":[{"attempt":1,"provider":"openai","provider_key_id":"pk_0001","provider_key_name":"primary",` +
		`"model":"gpt-5","outcome":"served","reason":"served","http_status":200,"duration_ms":120,"provider_request_id":"pr_0001"}]` +
		`}],"has_more":false}`
	f, c := newFakeAPI(t, reply(200, respBody))
	page, err := c.Usage.ListRequests(context.Background(), &ListUsageRequestsParams{
		Outcome: Ptr(CallOutcomeCutByLimit),
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.calls[0].Query != "outcome=cut_by_limit" {
		t.Fatalf("query = %q, want outcome=cut_by_limit", f.calls[0].Query)
	}
	if len(page.Data) != 1 {
		t.Fatalf("got %d items", len(page.Data))
	}
	r := page.Data[0]
	if r.Outcome != CallOutcomeCutByLimit || !r.CommittedEarly ||
		r.LastProviderStatus == nil || *r.LastProviderStatus != 200 ||
		r.ExcessUsd == nil || *r.ExcessUsd != 0.15 ||
		r.ProviderKeyName == nil || *r.ProviderKeyName != "primary" ||
		len(r.AttemptsDetail) != 1 || r.AttemptsDetail[0].Outcome != AttemptTrailEntryOutcomeServed {
		t.Fatalf("decoded usage request = %+v", r)
	}
}

func TestErrorProviderFieldsAndAttemptSanitization(t *testing.T) {
	const body = `{"error":{"type":"provider_error","code":"provider_error","message":"provider failed",` +
		`"provider_status":400,"provider_code":"sandbox_not_found",` +
		`"attempts":[{"attempt":1,"provider":"modal","outcome":"error","reason":"provider_key_limited",` +
		`"model":"gpt-5 ` + testKey + `","provider_code":"err_` + testKey + `",` +
		`"provider_key":"pk_` + testKey + `","provider_key_id":"id_` + testKey + `",` +
		`"provider_key_name":"name_` + testKey + `","provider_request_id":"req_` + testKey + `"}]},` +
		`"request_id":"req_0001"}`
	_, c := newFakeAPI(t, reply(502, body))
	c.maxRetries = 0
	_, err := c.Sandboxes.Get(context.Background(), "sbx_000000000000000000000001")
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("got %v", err)
	}
	if apiErr.ProviderStatus != 400 || apiErr.ProviderCode != "sandbox_not_found" {
		t.Fatalf("provider error fields = (%d, %q)", apiErr.ProviderStatus, apiErr.ProviderCode)
	}
	if len(apiErr.Attempts) != 1 {
		t.Fatalf("attempts = %+v", apiErr.Attempts)
	}
	a := apiErr.Attempts[0]
	for name, val := range map[string]*string{
		"model":               a.Model,
		"provider_code":       a.ProviderCode,
		"provider_key":        a.ProviderKey,
		"provider_key_id":     a.ProviderKeyID,
		"provider_key_name":   a.ProviderKeyName,
		"provider_request_id": a.ProviderRequestID,
	} {
		if val == nil || strings.Contains(*val, testKey) || !strings.Contains(*val, "[redacted]") {
			t.Fatalf("attempt.%s = %v, want redacted", name, val)
		}
	}
	raw, err := json.Marshal(apiErr)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), testKey) {
		t.Fatalf("Error JSON leaked key: %s", raw)
	}
	if !strings.Contains(string(raw), `"provider_status":400`) || !strings.Contains(string(raw), `"provider_code":"sandbox_not_found"`) {
		t.Fatalf("Error JSON missing provider fields: %s", raw)
	}
}
