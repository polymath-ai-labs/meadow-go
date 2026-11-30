package meadow

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestBudgets(t *testing.T) {
	budget := string(fixture(t, "budget.json"))
	f, c := newFakeAPI(t,
		reply(200, budget), reply(200, budget), reply(204, ""),
		reply(500, errBody), reply(200, budget), reply(200, budget), reply(204, ""),
	)
	ctx := context.Background()
	write := BudgetWrite{LimitUsd: 100, ResetInterval: "monthly", HardLimit: Ptr(true)}
	if _, err := c.Budgets.Get(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Budgets.Set(ctx, write); err != nil {
		t.Fatal(err)
	}
	if err := c.Budgets.Delete(ctx); err != nil {
		t.Fatal(err)
	}
	b, err := c.Budgets.SetProject(ctx, "prj_0000000000000000000000p1", write)
	if err != nil {
		t.Fatal(err)
	}
	if b.LimitUsd != 100 || b.RemainingUsd != 87.5 || b.ProjectID == nil || *b.ProjectID != "prj_0000000000000000000000p1" {
		t.Fatalf("decoded %+v", b)
	}
	if _, err := c.Budgets.GetProject(ctx, "prj_0000000000000000000000p1"); err != nil {
		t.Fatal(err)
	}
	if err := c.Budgets.DeleteProject(ctx, "prj_0000000000000000000000p1"); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"GET /v1/budget", "PUT /v1/budget", "DELETE /v1/budget",
		"PUT /v1/projects/prj_0000000000000000000000p1/budget", "PUT /v1/projects/prj_0000000000000000000000p1/budget",
		"GET /v1/projects/prj_0000000000000000000000p1/budget", "DELETE /v1/projects/prj_0000000000000000000000p1/budget",
	}
	for i, w := range want {
		if got := f.calls[i].Method + " " + f.calls[i].Path; got != w {
			t.Errorf("call %d: %s, want %s", i, got, w)
		}
	}
	if !strings.Contains(f.calls[1].Body, `"limit_usd":100`) || !strings.Contains(f.calls[1].Body, `"reset_interval":"monthly"`) {
		t.Fatalf("put body %s", f.calls[1].Body)
	}
}

func TestBudgetNotSet(t *testing.T) {
	_, c := newFakeAPI(t, reply(404, `{"error":{"type":"not_found","code":"budget_not_found","message":"no budget"}}`))
	if _, err := c.Budgets.Get(context.Background()); !IsNotFound(err) {
		t.Fatalf("got %v", err)
	}
}

func TestAuditLogsPages(t *testing.T) {
	f, c := newFakeAPI(t, reply(200, string(fixture(t, "audit_logs_page1.json"))), reply(200, string(fixture(t, "audit_logs_page2.json"))))
	page, err := c.AuditLogs.List(context.Background(), &ListAuditLogsParams{ActorKeyID: Ptr("key_0000000000000000000000k1")})
	if err != nil {
		t.Fatal(err)
	}
	var types []string
	for entry, err := range page.All(context.Background()) {
		if err != nil {
			t.Fatal(err)
		}
		types = append(types, entry.Type)
	}
	if strings.Join(types, ",") != "key.rotated,budget.updated" {
		t.Fatalf("types %v", types)
	}
	if f.calls[0].Path != "/v1/audit-logs" || f.calls[0].Query != "actor_key_id=key_0000000000000000000000k1" ||
		f.calls[1].Query != "cursor=cur_audit2&actor_key_id=key_0000000000000000000000k1" {
		t.Fatalf("queries %q %q", f.calls[0].Query, f.calls[1].Query)
	}
}

func TestRotateKeyIsSentOnce(t *testing.T) {
	f, c := newFakeAPI(t, reply(502, errBody))
	if _, err := c.Keys.Rotate(context.Background(), "key_0000000000000000000000k1", KeyRotate{}); !IsInternalServer(err) || len(f.calls) != 1 {
		t.Fatalf("a 5xx: %v after %d sends", err, len(f.calls))
	}
	if got := f.calls[0].Header.Get("Idempotency-Key"); got == "" {
		t.Fatal("a rotation with an API key sent no Idempotency-Key")
	}

	f, c = newFakeAPI(t,
		reply(429, `{"error":{"type":"rate_limited","message":"slow down"}}`, "Retry-After", "0"),
		reply(200, `{"id":"key_0000000000000000000000k1","project_id":"prj_0000000000000000000000p1","created_at":"2026-01-01T00:00:00Z","secret":"mdw_test_0000000000000005"}`),
	)
	var key *RotatedKey // the type the Python and Node SDKs name too
	key, err := c.Keys.Rotate(context.Background(), "key_0000000000000000000000k1", KeyRotate{GracePeriodSeconds: Ptr(3600)})
	if err != nil || *key.Secret != "mdw_test_0000000000000005" || len(f.calls) != 2 {
		t.Fatalf("a 429 is retried: %v %+v after %d sends", err, key, len(f.calls))
	}
	if f.calls[1].Method != http.MethodPost || f.calls[1].Path != "/v1/keys/key_0000000000000000000000k1/rotate" || f.calls[1].Body != `{"grace_period_seconds":3600}` {
		t.Fatalf("request %+v", f.calls[1])
	}
}
