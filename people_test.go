package meadow

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// newCall is one of the methods for the operations added with full coverage:
// what it sends, and whether it is retried after a 5xx.
type newCall struct {
	name   string
	method string
	path   string
	body   string // the JSON body sent, "" for none
	status int
	answer string
	safe   bool // retried after a 5xx
	public bool // sends no Authorization header
	run    func(ctx context.Context, c *Client) (any, error)
	check  func(t *testing.T, got any)
}

const (
	tPrj = "prj_0000000000000000000000p1"
	tUsr = "usr_0000000000000000000000u1"
	tInv = "inv_0000000000000000000000i1"
)

func newCalls() []newCall {
	return []newCall{
		{
			name: "Sandboxes.PreviewRoute", method: "POST", path: "/v1/sandboxes/route", body: `{"image":"python:3.12-slim"}`,
			status: 200, answer: `{"object":"sandbox_route","route_source":"automatic","order_configured":false,"allow_fallbacks":true,"candidates":[{"provider":"modal"}],"excluded":[]}`,
			safe: true,
			run: func(ctx context.Context, c *Client) (any, error) {
				return c.Sandboxes.PreviewRoute(ctx, SandboxCreate{Image: Ptr("python:3.12-slim")})
			},
			check: func(t *testing.T, got any) {
				r := got.(*SandboxRoute)
				if r.Object != "sandbox_route" || len(r.Candidates) != 1 || string(r.Candidates[0].Provider) != "modal" || r.Excluded == nil {
					t.Fatalf("route %v", r)
				}
			},
		},
		{
			name: "ProviderKeys.Verify", method: "POST", path: "/v1/provider-keys/modal/verify",
			status: 200, answer: `{"provider":"modal","created_at":"2026-01-01T00:00:00Z","verified_at":"2026-01-01T00:01:00Z"}`,
			safe: true,
			run: func(ctx context.Context, c *Client) (any, error) {
				return c.ProviderKeys.Verify(ctx, ProviderSlugModal)
			},
			check: func(t *testing.T, got any) {
				if k := got.(*ProviderKey); k.Provider != ProviderSlugModal || k.VerifiedAt == nil {
					t.Fatalf("provider key %v", k)
				}
			},
		},
		{
			name: "Usage.GetPricing", method: "GET", path: "/v1/pricing",
			status: 200, answer: `{"version":"2026-01-01","currency":"USD","unit":"per_million_tokens","models":[],"sandboxes":[],"modifiers":[],"tools":[],"prices_as_of":{},"stale_after_days":30,"stale_vendors":[]}`,
			safe: true, public: true,
			run: func(ctx context.Context, c *Client) (any, error) { return c.Usage.GetPricing(ctx) },
			check: func(t *testing.T, got any) {
				if p := got.(*PricingTable); p.Version != "2026-01-01" || p.StaleAfterDays != 30 {
					t.Fatalf("pricing %v", p)
				}
			},
		},
		{
			name: "Usage.GetRetention", method: "GET", path: "/v1/retention",
			status: 200, answer: `{"object":"retention","usage_records_days":90,"audit_log_days":null}`,
			safe: true,
			run:  func(ctx context.Context, c *Client) (any, error) { return c.Usage.GetRetention(ctx) },
			check: func(t *testing.T, got any) {
				if r := got.(*Retention); r.UsageRecordsDays == nil || *r.UsageRecordsDays != 90 || r.AuditLogDays != nil {
					t.Fatalf("retention %v", r)
				}
			},
		},
		{
			name: "Projects.ListMembers", method: "GET", path: "/v1/projects/" + tPrj + "/members",
			status: 200, answer: `{"object":"list","data":[{"user_id":"` + tUsr + `","email":"ada@example.com","added_at":"2026-01-01T00:00:00Z"}]}`,
			safe: true,
			run: func(ctx context.Context, c *Client) (any, error) {
				return c.Projects.ListMembers(ctx, tPrj)
			},
			check: func(t *testing.T, got any) {
				if m := got.([]ProjectMember); len(m) != 1 || m[0].UserID != tUsr {
					t.Fatalf("members %v", m)
				}
			},
		},
		{
			name: "Projects.AddMember", method: "PUT", path: "/v1/projects/" + tPrj + "/members/" + tUsr,
			status: 200, answer: `{"user_id":"` + tUsr + `","email":"ada@example.com","added_at":"2026-01-01T00:00:00Z"}`,
			safe: true,
			run: func(ctx context.Context, c *Client) (any, error) {
				return c.Projects.AddMember(ctx, tPrj, tUsr)
			},
			check: func(t *testing.T, got any) {
				if m := got.(*ProjectMember); m.UserID != tUsr {
					t.Fatalf("member %v", m)
				}
			},
		},
		{
			name: "Projects.RemoveMember", method: "DELETE", path: "/v1/projects/" + tPrj + "/members/" + tUsr,
			status: 204, safe: true,
			run: func(ctx context.Context, c *Client) (any, error) {
				return nil, c.Projects.RemoveMember(ctx, tPrj, tUsr)
			},
		},
		{
			name: "Members.List", method: "GET", path: "/v1/members",
			status: 200, answer: `{"object":"list","data":[{"user_id":"` + tUsr + `","email":"ada@example.com","role":"owner","created_at":"2026-01-01T00:00:00Z","invited_by":null,"last_seen_at":"2026-01-01T00:00:00Z"}]}`,
			safe: true,
			run:  func(ctx context.Context, c *Client) (any, error) { return c.Members.List(ctx) },
			check: func(t *testing.T, got any) {
				if m := got.([]Member); len(m) != 1 || m[0].Role != RoleOwner || m[0].InvitedBy != nil {
					t.Fatalf("members %v", m)
				}
			},
		},
		{
			name: "Members.Update", method: "PATCH", path: "/v1/members/" + tUsr, body: `{"role":"admin"}`,
			status: 200, answer: `{"user_id":"` + tUsr + `","email":"ada@example.com","role":"admin","created_at":"2026-01-01T00:00:00Z","invited_by":null,"last_seen_at":"2026-01-01T00:00:00Z"}`,
			safe: true,
			run: func(ctx context.Context, c *Client) (any, error) {
				return c.Members.Update(ctx, tUsr, MemberUpdate{Role: RoleAdmin})
			},
			check: func(t *testing.T, got any) {
				if m := got.(*Member); m.Role != RoleAdmin {
					t.Fatalf("member %v", m)
				}
			},
		},
		{
			name: "Members.Remove", method: "DELETE", path: "/v1/members/" + tUsr,
			status: 204, safe: true,
			run: func(ctx context.Context, c *Client) (any, error) { return nil, c.Members.Remove(ctx, tUsr) },
		},
		{
			name: "Invites.List", method: "GET", path: "/v1/invites",
			status: 200, answer: `{"object":"list","data":[{"id":"` + tInv + `","email":"grace@example.com","role":"member","invited_by":null,"created_at":"2026-01-01T00:00:00Z","expires_at":"2026-01-08T00:00:00Z","email_status":"sent","email_sent_at":"2026-01-01T00:00:01Z","email_error":null}]}`,
			safe: true,
			run:  func(ctx context.Context, c *Client) (any, error) { return c.Invites.List(ctx) },
			check: func(t *testing.T, got any) {
				if i := got.([]Invite); len(i) != 1 || i[0].ID != tInv {
					t.Fatalf("invites %v", i)
				}
			},
		},
		{
			name: "Invites.Create", method: "POST", path: "/v1/invites", body: `{"email":"grace@example.com","role":"member"}`,
			status: 201, answer: `{"id":"` + tInv + `","email":"grace@example.com","role":"member","invited_by":null,"created_at":"2026-01-01T00:00:00Z","expires_at":"2026-01-08T00:00:00Z","email_status":"sent","email_sent_at":"2026-01-01T00:00:01Z","email_error":null}`,
			run: func(ctx context.Context, c *Client) (any, error) {
				return c.Invites.Create(ctx, InviteCreate{Email: "grace@example.com", Role: RoleMember})
			},
			check: func(t *testing.T, got any) {
				if i := got.(*Invite); i.ID != tInv || i.Role != RoleMember || i.EmailStatus != InviteEmailStatusSent || i.EmailSentAt == nil || i.EmailError != nil {
					t.Fatalf("invite %v", i)
				}
			},
		},
		{
			name: "Invites.Resend", method: "POST", path: "/v1/invites/" + tInv + "/resend",
			status: 200, answer: `{"id":"` + tInv + `","email":"grace@example.com","role":"member","invited_by":null,"created_at":"2026-01-01T00:00:00Z","expires_at":"2026-01-08T00:00:00Z","email_status":"failed","email_sent_at":null,"email_error":"send_failed"}`,
			run: func(ctx context.Context, c *Client) (any, error) { return c.Invites.Resend(ctx, tInv) },
			check: func(t *testing.T, got any) {
				if i := got.(*Invite); i.EmailStatus != InviteEmailStatusFailed || i.EmailError == nil || *i.EmailError != "send_failed" {
					t.Fatalf("invite %v", i)
				}
			},
		},
		{
			name: "Invites.Revoke", method: "DELETE", path: "/v1/invites/" + tInv,
			status: 204, safe: true,
			run: func(ctx context.Context, c *Client) (any, error) { return nil, c.Invites.Revoke(ctx, tInv) },
		},
		{
			name: "Invites.Accept", method: "POST", path: "/v1/invites/" + tInv + "/accept",
			status: 200, answer: `{"account_id":"acct_0000000000000000000000a1","account_name":"Analytical Engines","role":"member"}`,
			run: func(ctx context.Context, c *Client) (any, error) { return c.Invites.Accept(ctx, tInv) },
			check: func(t *testing.T, got any) {
				if m := got.(*Membership); m.AccountName != "Analytical Engines" || m.Role != RoleMember {
					t.Fatalf("membership %v", m)
				}
			},
		},
		{
			name: "Invites.GetLink", method: "GET", path: "/v1/invite-links/" + tInv,
			status: 200, answer: `{"object":"invite_link","account_name":"Analytical Engines","role":"member","email":"g***@example.com","expires_at":"2026-01-08T00:00:00Z"}`,
			safe: true, public: true,
			run: func(ctx context.Context, c *Client) (any, error) { return c.Invites.GetLink(ctx, tInv) },
			check: func(t *testing.T, got any) {
				if l := got.(*InviteLink); l.Email != "g***@example.com" {
					t.Fatalf("link %v", l)
				}
			},
		},
		{
			name: "Me.Get", method: "GET", path: "/v1/me",
			status: 200, answer: `{"object":"me","user":{"id":"` + tUsr + `","email":"ada@example.com","email_verified":true},"memberships":[],"open_invites":[]}`,
			safe: true,
			run:  func(ctx context.Context, c *Client) (any, error) { return c.Me.Get(ctx) },
			check: func(t *testing.T, got any) {
				if m := got.(*Me); m.User.ID != tUsr || !m.User.EmailVerified || m.Memberships == nil {
					t.Fatalf("me %v", m)
				}
			},
		},
		{
			name: "Me.GetPreferences", method: "GET", path: "/v1/me/preferences",
			status: 200, answer: `{"object":"user_preferences","home_layout":{},"updated_at":null}`,
			safe: true,
			run:  func(ctx context.Context, c *Client) (any, error) { return c.Me.GetPreferences(ctx) },
			check: func(t *testing.T, got any) {
				if p := got.(*UserPreferences); p.UpdatedAt != nil || p.HomeLayout == nil {
					t.Fatalf("preferences %v", p)
				}
			},
		},
		{
			name: "Me.SetPreferences", method: "PUT", path: "/v1/me/preferences", body: `{"home_layout":{"modules":[]}}`,
			status: 200, answer: `{"object":"user_preferences","home_layout":{"modules":[]},"updated_at":"2026-01-01T00:00:00Z"}`,
			safe: true,
			run: func(ctx context.Context, c *Client) (any, error) {
				return c.Me.SetPreferences(ctx, UserPreferencesWrite{HomeLayout: map[string]any{"modules": []any{}}})
			},
			check: func(t *testing.T, got any) {
				if p := got.(*UserPreferences); p.UpdatedAt == nil {
					t.Fatalf("preferences %v", p)
				}
			},
		},
		{
			name: "AccessRequests.Create", method: "POST", path: "/v1/access-requests",
			body:   `{"company":"Analytical Engines","email":"ada@example.com","name":"Ada","needs":"both","use_case":"Agents that run tests in sandboxes"}`,
			status: 202, answer: `{"status":"received"}`,
			public: true,
			run: func(ctx context.Context, c *Client) (any, error) {
				return c.AccessRequests.Create(ctx, AccessRequestCreate{
					Email: "ada@example.com", Name: "Ada", Company: "Analytical Engines",
					UseCase: "Agents that run tests in sandboxes", Needs: AccessRequestCreateNeedsBoth,
				})
			},
			check: func(t *testing.T, got any) {
				if a := got.(*AccessRequestReceived); a.Status != "received" {
					t.Fatalf("answer %v", a)
				}
			},
		},
		{
			name: "ProviderKeys.SetKey", method: "PUT", path: "/v1/provider-keys/anthropic/keys/batch",
			body:   `{"allowed_models":["claude-haiku-4-5"],"credentials":{"api_key":"k"},"position":2}`,
			status: 200, answer: providerKeyAnswer, safe: true,
			run: func(ctx context.Context, c *Client) (any, error) {
				return c.ProviderKeys.SetKey(ctx, ProviderSlugAnthropic, "batch", NamedProviderKeyWrite{
					Credentials:   &map[string]any{"api_key": "k"},
					AllowedModels: NullableValue([]string{"claude-haiku-4-5"}),
					Position:      Ptr(2),
				})
			},
			check: checkBatchKey,
		},
		{
			name: "ProviderKeys.UpdateKey", method: "PATCH", path: "/v1/provider-keys/anthropic/keys/batch",
			body: `{"disabled":true}`, status: 200, answer: providerKeyAnswer, safe: true,
			run: func(ctx context.Context, c *Client) (any, error) {
				return c.ProviderKeys.UpdateKey(ctx, ProviderSlugAnthropic, "batch", ProviderKeyUpdate{Disabled: Ptr(true)})
			},
			check: checkBatchKey,
		},
		{
			name: "ProviderKeys.DeleteKey", method: "DELETE", path: "/v1/provider-keys/anthropic/keys/batch", status: 204, safe: true,
			run: func(ctx context.Context, c *Client) (any, error) {
				return nil, c.ProviderKeys.DeleteKey(ctx, ProviderSlugAnthropic, "batch")
			},
		},
		{
			name: "ProviderKeys.VerifyKey", method: "POST", path: "/v1/provider-keys/anthropic/keys/batch/verify",
			status: 200, answer: providerKeyAnswer, safe: true,
			run: func(ctx context.Context, c *Client) (any, error) {
				return c.ProviderKeys.VerifyKey(ctx, ProviderSlugAnthropic, "batch")
			},
			check: checkBatchKey,
		},
		{
			name: "ProviderKeys.Reorder", method: "PUT", path: "/v1/provider-keys/anthropic/order", body: `{"order":["batch","default"]}`,
			status: 200, answer: `{"object":"list","has_more":false,"data":[{"provider":"anthropic","name":"batch","position":2,"created_at":"2026-01-01T00:00:00Z","last4":"0000"},{"provider":"anthropic","name":"default","position":2,"created_at":"2026-01-01T00:00:00Z"}]}`,
			safe: true,
			run: func(ctx context.Context, c *Client) (any, error) {
				return c.ProviderKeys.Reorder(ctx, ProviderSlugAnthropic, []string{"batch", "default"})
			},
			check: func(t *testing.T, got any) {
				if keys := got.([]ProviderKey); len(keys) != 2 || *keys[0].Name != "batch" || *keys[1].Name != "default" {
					t.Fatalf("keys %v", keys)
				}
			},
		},
		{
			name: "ProviderKeys.Copy", method: "POST", path: "/v1/projects/" + tPrj + "/provider-keys/copy",
			body:   `{"key_ids":["pk_0000c1","pk_0000c2"]}`,
			status: 200, answer: `{"object":"list","has_more":false,"data":[{"provider":"openai","id":"pk_0000d1","name":"default","position":1,"project_id":"` + tPrj + `","created_at":"2026-01-01T00:00:00Z"},{"provider":"anthropic","id":"pk_0000d2","name":"key-2","position":2,"project_id":"` + tPrj + `","created_at":"2026-01-01T00:00:00Z"}]}`,
			run: func(ctx context.Context, c *Client) (any, error) {
				return c.ProviderKeys.Copy(ctx, tPrj, []string{"pk_0000c1", "pk_0000c2"})
			},
			check: func(t *testing.T, got any) {
				if keys := got.([]ProviderKey); len(keys) != 2 || *keys[0].ProjectID != tPrj || *keys[1].Name != "key-2" {
					t.Fatalf("keys %v", keys)
				}
			},
		},
	}
}

const providerKeyAnswer = `{"provider":"anthropic","name":"batch","position":2,"created_at":"2026-01-01T00:00:00Z","last4":"0000"}`

func checkBatchKey(t *testing.T, got any) {
	t.Helper()
	if k := got.(*ProviderKey); k.Name == nil || *k.Name != "batch" || k.Position == nil || *k.Position != 2 {
		t.Fatalf("key %v", k)
	}
}

func TestNewMethodsSendTheirRequest(t *testing.T) {
	for _, tc := range newCalls() {
		t.Run(tc.name, func(t *testing.T) {
			f, c := newFakeAPI(t, reply(tc.status, tc.answer))
			got, err := tc.run(context.Background(), c)
			if err != nil {
				t.Fatal(err)
			}
			if len(f.calls) != 1 {
				t.Fatalf("%d calls", len(f.calls))
			}
			sent := f.calls[0]
			if sent.Method != tc.method || sent.Path != tc.path {
				t.Fatalf("sent %s %s, want %s %s", sent.Method, sent.Path, tc.method, tc.path)
			}
			if sent.Body != tc.body {
				t.Fatalf("body %s, want %s", sent.Body, tc.body)
			}
			auth := sent.Header.Get("Authorization")
			if tc.public && auth != "" {
				t.Fatalf("a public call sent Authorization %q", auth)
			}
			if !tc.public && auth != "Bearer "+testKey {
				t.Fatal("the call did not send the client's key")
			}
			if tc.check != nil {
				tc.check(t, got)
			}
		})
	}
}

func TestNewMethodsRetryOnlyWhenSafe(t *testing.T) {
	for _, tc := range newCalls() {
		t.Run(tc.name, func(t *testing.T) {
			f, c := newFakeAPI(t, reply(502, errBody), reply(tc.status, tc.answer))
			_, err := tc.run(context.Background(), c)
			if tc.safe {
				if err != nil || len(f.calls) != 2 {
					t.Fatalf("a safe call after a 502: %v after %d sends", err, len(f.calls))
				}
				return
			}
			if !IsInternalServer(err) || len(f.calls) != 1 {
				t.Fatalf("a call sent once after a 502: %v after %d sends", err, len(f.calls))
			}
		})
	}
}

func TestNewMethodsCheckIDsFirst(t *testing.T) {
	ctx := context.Background()
	bad := "../x"
	calls := map[string]func(c *Client) error{
		"Projects.ListMembers":  func(c *Client) error { _, err := c.Projects.ListMembers(ctx, bad); return err },
		"Projects.AddMember":    func(c *Client) error { _, err := c.Projects.AddMember(ctx, tPrj, bad); return err },
		"Projects.RemoveMember": func(c *Client) error { return c.Projects.RemoveMember(ctx, bad, tUsr) },
		"Members.Update":        func(c *Client) error { _, err := c.Members.Update(ctx, bad, MemberUpdate{Role: RoleAdmin}); return err },
		"Members.Remove":        func(c *Client) error { return c.Members.Remove(ctx, bad) },
		"Invites.Revoke":        func(c *Client) error { return c.Invites.Revoke(ctx, bad) },
		"Invites.Accept":        func(c *Client) error { _, err := c.Invites.Accept(ctx, bad); return err },
		"Invites.GetLink":       func(c *Client) error { _, err := c.Invites.GetLink(ctx, bad); return err },
		"ProviderKeys.Verify":   func(c *Client) error { _, err := c.ProviderKeys.Verify(ctx, ProviderSlug(bad)); return err },
		"ProviderKeys.SetKey": func(c *Client) error {
			_, err := c.ProviderKeys.SetKey(ctx, ProviderSlugAnthropic, bad, NamedProviderKeyWrite{})
			return err
		},
		"ProviderKeys.UpdateKey": func(c *Client) error {
			_, err := c.ProviderKeys.UpdateKey(ctx, ProviderSlugAnthropic, bad, ProviderKeyUpdate{})
			return err
		},
		"ProviderKeys.DeleteKey": func(c *Client) error { return c.ProviderKeys.DeleteKey(ctx, ProviderSlugAnthropic, bad) },
		"ProviderKeys.VerifyKey": func(c *Client) error { _, err := c.ProviderKeys.VerifyKey(ctx, ProviderSlugAnthropic, bad); return err },
		"ProviderKeys.Reorder":   func(c *Client) error { _, err := c.ProviderKeys.Reorder(ctx, ProviderSlug(bad), nil); return err },
		"ProviderKeys.Copy":      func(c *Client) error { _, err := c.ProviderKeys.Copy(ctx, bad, []string{"pk_0000c1"}); return err },
		"Invites.Resend":         func(c *Client) error { _, err := c.Invites.Resend(ctx, bad); return err },
	}
	for name, run := range calls {
		f, c := newFakeAPI(t)
		if err := run(c); !errors.Is(err, ErrInvalidParam) || strings.Contains(err.Error(), bad) || len(f.calls) != 0 {
			t.Errorf("%s: %v after %d calls", name, err, len(f.calls))
		}
	}
}

func TestSessionToken(t *testing.T) {
	const token = "eyJhbGciOiJFUzI1NiJ9.session-token-0001.signature"
	t.Setenv("MEADOW_API_KEY", "mdw_test_0000000000000009")

	f, _ := newFakeAPI(t, reply(400, `{"error":{"type":"invalid_request","message":"refused `+token+`"}}`))
	c, err := NewClient(WithSessionToken(token), WithBaseURL(f.server.URL), WithMaxRetries(0))
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Me.Get(context.Background())
	if got := f.calls[0].Header.Get("Authorization"); got != "Bearer "+token {
		t.Fatal("the session token is not the bearer token, or MEADOW_API_KEY was read")
	}
	var apiErr *Error
	if !errors.As(err, &apiErr) || strings.Contains(err.Error(), token) || strings.Contains(apiErr.Message, token) {
		t.Fatalf("the session token was not hidden in the error: %v", err)
	}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
		if out := fmt.Sprintf(verb, c); strings.Contains(out, token) {
			t.Fatalf("%s printed the session token: %s", verb, out)
		}
	}

	if _, err := NewClient(WithAPIKey("mdw_test_0000000000000001"), WithSessionToken(token)); err == nil || strings.Contains(err.Error(), token) {
		t.Fatalf("both credentials: %v", err)
	}
	t.Setenv("MEADOW_API_KEY", "")
	if _, err := NewClient(); !errors.Is(err, ErrNoAPIKey) || !strings.Contains(err.Error(), "WithSessionToken") {
		t.Fatalf("no credential: %v", err)
	}
}

func TestDefaultHeaders(t *testing.T) {
	f, base := newFakeAPI(t, reply(200, `{"object":"retention","usage_records_days":null,"audit_log_days":null}`), reply(200, `{"object":"retention","usage_records_days":null,"audit_log_days":null}`))
	c, err := NewClient(WithAPIKey(testKey), WithBaseURL(base.BaseURL()),
		WithDefaultHeader("X-Trace", "client-0001"), WithDefaultHeader("User-Agent", "my-app/1"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Usage.GetRetention(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Usage.GetRetention(context.Background(), WithHeader("X-Trace", "call-0001")); err != nil {
		t.Fatal(err)
	}
	first, second := f.calls[0].Header, f.calls[1].Header
	if first.Get("X-Trace") != "client-0001" || first.Get("User-Agent") != "my-app/1" || first.Get("Authorization") != "Bearer "+testKey {
		t.Fatalf("client headers %v", first)
	}
	if second.Get("X-Trace") != "call-0001" || len(second.Values("X-Trace")) != 1 {
		t.Fatalf("a call header does not replace the client one: %v", second.Values("X-Trace"))
	}

	if _, err := NewClient(WithAPIKey(testKey), WithDefaultHeader(" authorization ", "Bearer other")); err == nil {
		t.Fatal("WithDefaultHeader set Authorization")
	}
}

func TestIdempotencyOptionBeatsARawHeader(t *testing.T) {
	f, c := newFakeAPI(t, reply(200, `{"id":"key_0000000000000000000000k1"}`))
	_, err := c.Keys.Create(context.Background(), KeyCreate{ProjectID: tPrj},
		WithHeader("Idempotency-Key", "from-header"), WithIdempotencyKey("from-option"))
	if err != nil {
		t.Fatal(err)
	}
	if got := f.calls[0].Header.Values("Idempotency-Key"); len(got) != 1 || got[0] != "from-option" {
		t.Fatalf("sent %q", got)
	}
}

func TestWaitRunningDefaultsAndBudget(t *testing.T) {
	creating := strings.Replace(string(fixture(t, "sandbox_running.json")), `"status":"running"`, `"status":"creating"`, 1)
	always := func(w http.ResponseWriter) { reply(200, creating)(w) }
	replies := make([]func(http.ResponseWriter), 50)
	for i := range replies {
		replies[i] = always
	}
	f, c := newFakeAPI(t, replies...)
	start := time.Now()
	_, err := c.Sandboxes.WaitRunning(context.Background(), "sbx_0000000000000000000000a1",
		&WaitRunningParams{Timeout: 120 * time.Millisecond, Interval: 50 * time.Millisecond})
	took := time.Since(start)
	if err == nil || !strings.Contains(err.Error(), "still creating when the wait ended") {
		t.Fatalf("got %v", err)
	}
	if took > time.Second || len(f.calls) < 2 || len(f.calls) > 4 {
		t.Fatalf("waited %s with %d polls", took, len(f.calls))
	}

	// A pause that would run past the budget ends the wait without a poll.
	f, c = newFakeAPI(t, always)
	_, err = c.Sandboxes.WaitRunning(context.Background(), "sbx_0000000000000000000000a1",
		&WaitRunningParams{Timeout: 50 * time.Millisecond, Interval: time.Hour})
	if err == nil || !strings.Contains(err.Error(), "still creating") || len(f.calls) != 1 {
		t.Fatalf("%v after %d polls", err, len(f.calls))
	}

	if defaultWaitTimeout*time.Second != 5*time.Minute || pollInterval != time.Second {
		t.Fatalf("defaults %s %s, want 5m and 1s as in the Python and Node SDKs", defaultWaitTimeout*time.Second, pollInterval)
	}
}

func TestListReturnsBoundHandles(t *testing.T) {
	f, c := newFakeAPI(t,
		reply(200, string(fixture(t, "sandboxes_page1.json"))),
		reply(200, string(fixture(t, "sandboxes_page2.json"))),
		reply(200, `{"exit_code":0,"stdout":"ok","stderr":"","duration_ms":1,"timed_out":false}`),
	)
	page, err := c.Sandboxes.List(context.Background(), &ListSandboxesParams{Limit: Ptr(2)})
	if err != nil {
		t.Fatal(err)
	}
	var last *Sandbox
	for sb, err := range page.All(context.Background()) {
		if err != nil {
			t.Fatal(err)
		}
		if sb.service == nil {
			t.Fatalf("%s is not bound to the client", sb.ID)
		}
		last = sb
	}
	if _, err := last.Exec(context.Background(), ExecRequest{Command: Shell("true")}); err != nil {
		t.Fatal(err)
	}
	if f.calls[2].Path != "/v1/sandboxes/"+last.ID+"/exec" {
		t.Fatalf("the handle from the second page called %s", f.calls[2].Path)
	}
}

func TestASessionTokenSendsNoAutomaticIdempotencyKey(t *testing.T) {
	session := func(t *testing.T, replies ...func(http.ResponseWriter)) (*fakeAPI, *Client) {
		t.Helper()
		f, base := newFakeAPI(t, replies...)
		c, err := NewClient(WithSessionToken("eyJhbGciOiJFUzI1NiJ9.session-token-0002.signature"), WithBaseURL(base.BaseURL()))
		if err != nil {
			t.Fatal(err)
		}
		c.baseDelay = time.Millisecond
		return f, c
	}
	ctx := context.Background()
	running := string(fixture(t, "sandbox_running.json"))

	// A sandbox create with no key is sent once on a plain 503.
	f, c := session(t, reply(503, errBody))
	if _, err := c.Sandboxes.Create(ctx, SandboxCreate{}, nil); !IsInternalServer(err) || len(f.calls) != 1 {
		t.Fatalf("a create on a session after a 503: %v after %d sends", err, len(f.calls))
	}
	if got := f.calls[0].Header.Get("Idempotency-Key"); got != "" {
		t.Fatalf("a session create sent Idempotency-Key %q", got)
	}

	// A key the caller passes is sent as given, and makes the create safe.
	f, c = session(t, reply(503, errBody), reply(202, running))
	if _, err := c.Sandboxes.Create(ctx, SandboxCreate{}, nil, WithIdempotencyKey("chosen-0003")); err != nil || len(f.calls) != 2 {
		t.Fatalf("a create with a key: %v after %d sends", err, len(f.calls))
	}
	if f.calls[0].Header.Get("Idempotency-Key") != "chosen-0003" || f.calls[1].Header.Get("Idempotency-Key") != "chosen-0003" {
		t.Fatal("the caller's key was not sent as given")
	}

	// No other call adds one either.
	f, c = session(t, reply(200, `{"id":"key_0000000000000000000000k1"}`), reply(200, `{"id":"key_0000000000000000000000k1"}`),
		reply(200, `{"id":"prj_0000000000000000000000p1"}`), reply(200, `{"id":"exec_0000"}`))
	_, err1 := c.Keys.Create(ctx, KeyCreate{ProjectID: tPrj})
	_, err2 := c.Keys.Rotate(ctx, "key_0000000000000000000000k1", KeyRotate{})
	_, err3 := c.Projects.Create(ctx, ProjectCreate{Name: "p"})
	_, err4 := c.Sandboxes.ExecBackground(ctx, "sbx_0000000000000000000000a1", ExecRequest{Command: Shell("true")})
	if err := errors.Join(err1, err2, err3, err4); err != nil {
		t.Fatal(err)
	}
	for i, call := range f.calls {
		if got := call.Header.Get("Idempotency-Key"); got != "" {
			t.Errorf("call %d (%s) sent Idempotency-Key %q on a session", i, call.Path, got)
		}
	}
}

func TestAnEmptySessionTokenIsNoCredential(t *testing.T) {
	t.Setenv("MEADOW_API_KEY", "mdw_test_0000000000000009")
	if _, err := NewClient(WithSessionToken("")); !errors.Is(err, ErrNoAPIKey) {
		t.Fatalf("WithSessionToken(\"\") fell back to MEADOW_API_KEY: %v", err)
	}
	if _, err := NewClient(WithAPIKey("mdw_test_0000000000000008"), WithSessionToken("")); !errors.Is(err, ErrNoAPIKey) {
		t.Fatalf("WithSessionToken(\"\") fell back to WithAPIKey: %v", err)
	}
}

func TestARawIdempotencyKeyHeaderIsTheCallersKey(t *testing.T) {
	running := string(fixture(t, "sandbox_running.json"))
	f, c := newFakeAPI(t, reply(503, errBody), reply(202, running))
	if _, err := c.Sandboxes.Create(context.Background(), SandboxCreate{}, nil, WithHeader("Idempotency-Key", "operation-0001")); err != nil {
		t.Fatal(err)
	}
	for i, call := range f.calls {
		if got := call.Header.Values("Idempotency-Key"); len(got) != 1 || got[0] != "operation-0001" {
			t.Fatalf("try %d sent %q", i+1, got)
		}
	}

	// On a session a raw header makes the create safe to retry, as WithIdempotencyKey does.
	f, base := newFakeAPI(t, reply(503, errBody), reply(202, running))
	sc, err := NewClient(WithSessionToken("eyJhbGciOiJFUzI1NiJ9.session-token-0003.signature"), WithBaseURL(base.BaseURL()))
	if err != nil {
		t.Fatal(err)
	}
	sc.baseDelay = time.Millisecond
	if _, err := sc.Sandboxes.Create(context.Background(), SandboxCreate{}, nil, WithHeader("Idempotency-Key", "operation-0002")); err != nil || len(f.calls) != 2 {
		t.Fatalf("%v after %d sends", err, len(f.calls))
	}
}

func TestWaitRunningPausesEndWithTheWait(t *testing.T) {
	creating := strings.Replace(string(fixture(t, "sandbox_running.json")), `"status":"running"`, `"status":"creating"`, 1)
	_, c := newFakeAPI(t, reply(200, creating), reply(200, creating), reply(200, creating))
	start := time.Now()
	// The pauses and polls all run under the budget: the wait ends with it,
	// with the wait-ended error.
	_, err := c.Sandboxes.WaitRunning(context.Background(), "sbx_0000000000000000000000a1",
		&WaitRunningParams{Timeout: 100 * time.Millisecond, Interval: 90 * time.Millisecond})
	if err == nil || !strings.Contains(err.Error(), "still creating") {
		t.Fatalf("got %v", err)
	}
	if took := time.Since(start); took > time.Second {
		t.Fatalf("waited %s", took)
	}
}
