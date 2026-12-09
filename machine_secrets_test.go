package meadow

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

const testFakeSecret = "mdw_test_00000000000000000000000000000000"

// TestMachinesUpdateIdleTimeoutSeconds checks that Machines.Update sends
// idle_timeout_seconds as a number, as null to clear it, and omits it when
// unset.
func TestMachinesUpdateIdleTimeoutSeconds(t *testing.T) {
	const id = "mch_0000000000000000000000a1"
	type call struct {
		method string
		path   string
		body   string
	}
	var got []call
	responses := []string{
		`{"id":"` + id + `","status":"running","idle_timeout_seconds":600}`,
		`{"id":"` + id + `","status":"running","idle_timeout_seconds":null}`,
		`{"id":"` + id + `","status":"running","timeout_seconds":7200,"idle_timeout_seconds":600}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		idx := len(got)
		got = append(got, call{r.Method, r.URL.Path, strings.TrimSpace(string(raw))})
		if idx >= len(responses) {
			http.Error(w, "unexpected request", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, responses[idx])
	}))
	defer srv.Close()

	c, err := NewClient(WithAPIKey(testFakeSecret), WithBaseURL(srv.URL), WithMaxRetries(0))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	m, err := c.Machines.Update(ctx, id, MachineUpdate{IdleTimeoutSeconds: NullableValue(600)})
	if err != nil {
		t.Fatal(err)
	}
	if m.IdleTimeoutSeconds == nil || *m.IdleTimeoutSeconds != 600 {
		t.Fatalf("IdleTimeoutSeconds = %v, want 600", m.IdleTimeoutSeconds)
	}

	m, err = c.Machines.Update(ctx, id, MachineUpdate{IdleTimeoutSeconds: Null[int]()})
	if err != nil {
		t.Fatal(err)
	}
	if m.IdleTimeoutSeconds != nil {
		t.Fatalf("IdleTimeoutSeconds = %v, want nil", *m.IdleTimeoutSeconds)
	}

	m, err = c.Machines.Update(ctx, id, MachineUpdate{TimeoutSeconds: Ptr(7200)})
	if err != nil {
		t.Fatal(err)
	}
	if m.TimeoutSeconds == nil || *m.TimeoutSeconds != 7200 {
		t.Fatalf("TimeoutSeconds = %v, want 7200", m.TimeoutSeconds)
	}

	want := []call{
		{http.MethodPatch, "/v1/machines/" + id, `{"idle_timeout_seconds":600}`},
		{http.MethodPatch, "/v1/machines/" + id, `{"idle_timeout_seconds":null}`},
		{http.MethodPatch, "/v1/machines/" + id, `{"timeout_seconds":7200}`},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %+v, want %+v", got, want)
	}
}

// TestMachineSecretsCRUDAndAttach exercises MachineSecrets List/Put/Delete,
// MachineCreate.MachineSecrets, and Machines.AttachMachineSecret (plus the
// Machine handle method) against an httptest server.
func TestMachineSecretsCRUDAndAttach(t *testing.T) {
	const machineID = "mch_0000000000000000000000a1"
	type recorded struct {
		method string
		path   string
		body   string
	}
	var calls []recorded
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		calls = append(calls, recorded{r.Method, r.URL.Path, strings.TrimSpace(string(raw))})
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/v1/machine-secrets/github":
			_, _ = io.WriteString(w, `{"object":"machine_secret","name":"github","project_id":"prj_0000a1b2","kind":"env","target":"GH_TOKEN","keys_may_use":true,"version":1,"created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z"}`)
		case r.Method == http.MethodPut && r.URL.Path == "/v1/machine-secrets/bk-config":
			_, _ = io.WriteString(w, `{"object":"machine_secret","name":"bk-config","project_id":"prj_0000a1b2","kind":"file","target":".config/bk.yaml","keys_may_use":false,"version":2,"created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:01:00Z"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/machine-secrets":
			_, _ = io.WriteString(w, `{"object":"list","has_more":false,"data":[{"object":"machine_secret","name":"bk-config","project_id":"prj_0000a1b2","kind":"file","target":".config/bk.yaml","keys_may_use":false,"version":2,"created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:01:00Z"},{"object":"machine_secret","name":"github","project_id":"prj_0000a1b2","kind":"env","target":"GH_TOKEN","keys_may_use":true,"version":1,"created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z"}]}`)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/machines":
			w.WriteHeader(http.StatusAccepted)
			_, _ = io.WriteString(w, `{"object":"machine","id":"`+machineID+`","project_id":"prj_0000a1b2","status":"running","machine_secrets":["github"],"created_at":"2026-01-01T00:00:00Z"}`)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/machines/"+machineID+"/machine-secrets":
			_, _ = io.WriteString(w, `{"object":"machine","id":"`+machineID+`","project_id":"prj_0000a1b2","status":"running","machine_secrets":["github","bk-config"],"created_at":"2026-01-01T00:00:00Z"}`)
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/machine-secrets/github":
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c, err := NewClient(WithAPIKey(testFakeSecret), WithBaseURL(srv.URL), WithMaxRetries(0))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	envSec, err := c.MachineSecrets.Put(ctx, "github", MachineSecretPut{
		Kind:       MachineSecretKindEnv,
		Target:     "GH_TOKEN",
		Value:      Ptr(testFakeSecret),
		KeysMayUse: Ptr(true),
	})
	if err != nil {
		t.Fatal(err)
	}
	if envSec.Name != "github" || envSec.Kind != MachineSecretKindEnv || envSec.Target != "GH_TOKEN" || !envSec.KeysMayUse || envSec.Version != 1 {
		t.Fatalf("env secret = %+v", envSec)
	}

	fileSec, err := c.MachineSecrets.Put(ctx, "bk-config", MachineSecretPut{
		Kind:   MachineSecretKindFile,
		Target: ".config/bk.yaml",
		Value:  Ptr(testFakeSecret),
	})
	if err != nil {
		t.Fatal(err)
	}
	if fileSec.Kind != MachineSecretKindFile || fileSec.Target != ".config/bk.yaml" || fileSec.KeysMayUse || fileSec.Version != 2 {
		t.Fatalf("file secret = %+v", fileSec)
	}

	list, err := c.MachineSecrets.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Name != "bk-config" || list[1].Name != "github" {
		t.Fatalf("list = %+v", list)
	}

	machine, err := c.Machines.Create(ctx, MachineCreate{MachineSecrets: &[]string{"github"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if machine.MachineSecrets == nil || !reflect.DeepEqual(*machine.MachineSecrets, []string{"github"}) {
		t.Fatalf("create machine_secrets = %v", machine.MachineSecrets)
	}

	attached, err := c.Machines.AttachMachineSecret(ctx, machineID, AttachMachineSecretRequest{Name: "bk-config"})
	if err != nil {
		t.Fatal(err)
	}
	if attached.MachineSecrets == nil || !reflect.DeepEqual(*attached.MachineSecrets, []string{"github", "bk-config"}) {
		t.Fatalf("attached machine_secrets = %v", attached.MachineSecrets)
	}

	if err := machine.AttachMachineSecret(ctx, AttachMachineSecretRequest{Name: "bk-config"}); err != nil {
		t.Fatal(err)
	}
	if machine.MachineSecrets == nil || !reflect.DeepEqual(*machine.MachineSecrets, []string{"github", "bk-config"}) {
		t.Fatalf("handle machine_secrets = %v", machine.MachineSecrets)
	}

	if err := c.MachineSecrets.Delete(ctx, "github"); err != nil {
		t.Fatal(err)
	}

	wantPutEnv := map[string]any{"kind": "env", "target": "GH_TOKEN", "value": testFakeSecret, "keys_may_use": true}
	if !reflect.DeepEqual(sentJSON(t, calls[0].body), wantPutEnv) {
		t.Fatalf("Put env body = %s, want %v", calls[0].body, wantPutEnv)
	}
	wantPutFile := map[string]any{"kind": "file", "target": ".config/bk.yaml", "value": testFakeSecret}
	if !reflect.DeepEqual(sentJSON(t, calls[1].body), wantPutFile) {
		t.Fatalf("Put file body = %s, want %v", calls[1].body, wantPutFile)
	}
	wantCreate := map[string]any{"machine_secrets": []any{"github"}}
	if !reflect.DeepEqual(sentJSON(t, calls[3].body), wantCreate) {
		t.Fatalf("Create body = %s, want %v", calls[3].body, wantCreate)
	}
	if calls[4].body != `{"name":"bk-config"}` || calls[5].body != `{"name":"bk-config"}` {
		t.Fatalf("Attach bodies = %q, %q", calls[4].body, calls[5].body)
	}
}

// TestAttachMachineSecretIsSentOnce verifies that AttachMachineSecret is not
// retried on a 5xx response.
func TestAttachMachineSecretIsSentOnce(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, `{"error":{"type":"api_error","code":"internal_error","message":"boom"}}`)
	}))
	defer srv.Close()

	c, err := NewClient(WithAPIKey(testFakeSecret), WithBaseURL(srv.URL), WithMaxRetries(2))
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Machines.AttachMachineSecret(context.Background(), "mch_0000000000000000000000a1", AttachMachineSecretRequest{Name: "github"})
	if !IsInternalServer(err) || attempts.Load() != 1 {
		t.Fatalf("got err=%v after %d attempts, want 500 after 1", err, attempts.Load())
	}
}

// TestMachineSecretsKeyScope checks that machine_secrets is a valid key
// scope and round-trips through Keys.Create.
func TestMachineSecretsKeyScope(t *testing.T) {
	if KeyCreateScopesMachineSecrets != "machine_secrets" || !KeyCreateScopesMachineSecrets.Valid() {
		t.Fatalf("KeyCreateScopesMachineSecrets = %q (valid=%t)", KeyCreateScopesMachineSecrets, KeyCreateScopesMachineSecrets.Valid())
	}
	if KeyScopesMachineSecrets != "machine_secrets" || !KeyScopesMachineSecrets.Valid() {
		t.Fatalf("KeyScopesMachineSecrets = %q (valid=%t)", KeyScopesMachineSecrets, KeyScopesMachineSecrets.Valid())
	}

	var sentBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		sentBody = strings.TrimSpace(string(raw))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":"key_0000000000000000000000k1","project_id":"prj_0000a1b2","scopes":["machines","machine_secrets"],"secret":"`+testFakeSecret+`","created_at":"2026-01-01T00:00:00Z"}`)
	}))
	defer srv.Close()

	c, err := NewClient(WithAPIKey(testFakeSecret), WithBaseURL(srv.URL), WithMaxRetries(0))
	if err != nil {
		t.Fatal(err)
	}
	created, err := c.Keys.Create(context.Background(), KeyCreate{
		ProjectID: "prj_0000a1b2",
		Scopes:    &[]KeyCreateScopes{KeyCreateScopesMachines, KeyCreateScopesMachineSecrets},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"project_id": "prj_0000a1b2", "scopes": []any{"machines", "machine_secrets"}}
	if !reflect.DeepEqual(sentJSON(t, sentBody), want) {
		t.Fatalf("sent %s, want %v", sentBody, want)
	}
	if created.Scopes == nil || !reflect.DeepEqual(*created.Scopes, []KeyScopes{KeyScopesMachines, KeyScopesMachineSecrets}) {
		t.Fatalf("decoded scopes = %v", created.Scopes)
	}
}

// TestSensitiveFormattingRedaction checks that CodeRunResult.Error,
// CodeError, DesktopStream.Ticket, MachineSecretPut.Value, Daytona
// outbound_proxy_url, and E2B inline MCP credentials never leak when
// formatted via fmt, String, or GoString, while encoding/json keeps them.
func TestSensitiveFormattingRedaction(t *testing.T) {
	codeErr := CodeError{
		Name:      "Err_" + testFakeSecret,
		Value:     "secret=" + testFakeSecret,
		Traceback: "Traceback: " + testFakeSecret,
	}
	codeRes := CodeResult{
		Main: true,
		Text: Ptr("text=" + testFakeSecret),
		JSON: Ptr[any](map[string]any{"token": testFakeSecret}),
	}
	codeRun := CodeRunResult{
		Stdout:  "out " + testFakeSecret,
		Stderr:  "err " + testFakeSecret,
		Results: []CodeResult{codeRes},
		Error:   &codeErr,
	}
	stream := DesktopStream{
		Object:       DesktopStreamObjectDesktopStream,
		MachineID:    "mch_0000000000000000000000a1",
		Provider:     "daytona",
		Kind:         DesktopStreamKindMeadowProxy,
		Bearer:       true,
		URL:          Ptr("https://viewer.example/#" + testFakeSecret),
		WebsocketURL: "wss://viewer.example/ws?t=" + testFakeSecret,
		Ticket:       Ptr(testFakeSecret),
		ViewOnly:     true,
	}
	secretPut := MachineSecretPut{
		Kind:       MachineSecretKindEnv,
		Target:     "GH_TOKEN",
		Value:      Ptr(testFakeSecret),
		KeysMayUse: Ptr(true),
	}
	routing := MachineRouting{
		Options: &map[string]map[string]any{
			"daytona": {"outbound_proxy_url": "http://user:" + testFakeSecret + "@proxy.example:3128"},
			"e2b":     {"mcp": map[string]any{"exa": map[string]any{"apiKey": testFakeSecret}}},
		},
	}
	machineCreate := MachineCreate{
		Provider: &routing,
		Env:      &map[string]string{"TOKEN": testFakeSecret},
	}

	type redactionCase struct {
		name      string
		val       any
		ptr       any
		str       string
		goStr     string
		wantParts []string
	}
	cases := []redactionCase{
		{
			name:      "CodeRunResult",
			val:       codeRun,
			ptr:       &codeRun,
			str:       codeRun.String(),
			goStr:     codeRun.GoString(),
			wantParts: []string{`"error":{"name":"[redacted]","traceback":"[redacted]","value":"[redacted]"}`, `"results":"[redacted]"`},
		},
		{
			name:      "CodeError",
			val:       codeErr,
			ptr:       &codeErr,
			str:       codeErr.String(),
			goStr:     codeErr.GoString(),
			wantParts: []string{`"name":"[redacted]"`, `"value":"[redacted]"`, `"traceback":"[redacted]"`},
		},
		{
			name:      "CodeResult",
			val:       codeRes,
			ptr:       &codeRes,
			str:       codeRes.String(),
			goStr:     codeRes.GoString(),
			wantParts: []string{`"main":true`, `"text":"[redacted]"`, `"json":{"token":"[redacted]"}`},
		},
		{
			name:      "DesktopStream",
			val:       stream,
			ptr:       &stream,
			str:       stream.String(),
			goStr:     stream.GoString(),
			wantParts: []string{`"kind":"meadow_proxy"`, `"url":"[redacted]"`, `"websocket_url":"[redacted]"`, `"ticket":"[redacted]"`},
		},
		{
			name:      "MachineSecretPut",
			val:       secretPut,
			ptr:       &secretPut,
			str:       secretPut.String(),
			goStr:     secretPut.GoString(),
			wantParts: []string{`"kind":"env"`, `"target":"GH_TOKEN"`, `"value":"[redacted]"`},
		},
		{
			name:      "MachineRouting",
			val:       routing,
			ptr:       &routing,
			str:       routing.String(),
			goStr:     routing.GoString(),
			wantParts: []string{`"outbound_proxy_url":"[redacted]"`, `"exa":"[redacted]"`},
		},
		{
			name:      "MachineCreate",
			val:       machineCreate,
			ptr:       &machineCreate,
			str:       machineCreate.String(),
			goStr:     machineCreate.GoString(),
			wantParts: []string{`"outbound_proxy_url":"[redacted]"`, `"exa":"[redacted]"`, `"TOKEN":"[redacted]"`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outs := append(formats(tc.val), formats(tc.ptr)...)
			outs = append(outs, tc.str, tc.goStr)
			for _, out := range outs {
				if strings.Contains(out, testFakeSecret) {
					t.Fatalf("%s leaked fake secret: %s", tc.name, out)
				}
				for _, want := range tc.wantParts {
					if !strings.Contains(out, want) {
						t.Fatalf("%s missing %s in: %s", tc.name, want, out)
					}
				}
			}
			raw, err := json.Marshal(tc.val)
			if err != nil || !strings.Contains(string(raw), testFakeSecret) {
				t.Fatalf("%s encoding/json must preserve real values: %s %v", tc.name, raw, err)
			}
		})
	}

	noErr := CodeRunResult{Stdout: "ok", Error: nil}
	if out := noErr.String(); !strings.Contains(out, `"error":null`) {
		t.Fatalf("nil CodeRunResult.Error formatted as: %s", out)
	}
}

// TestErrorRedactionForMachineSecretAndDesktopTicket verifies that echoed
// short secret values across all new secretFields keys, desktop tickets, and
// failed machine errors are scrubbed.
func TestErrorRedactionForMachineSecretAndDesktopTicket(t *testing.T) {
	const desktopTicket = "mdw_dsk_000000000000000000000000"
	ctx := context.Background()

	cases := []struct {
		name  string
		short string
		call  func(c *Client) error
	}{
		{
			name:  "MachineSecretPut value",
			short: "s1234",
			call: func(c *Client) error {
				_, err := c.MachineSecrets.Put(ctx, "short", MachineSecretPut{
					Kind:   MachineSecretKindEnv,
					Target: "SHORT_SECRET",
					Value:  Ptr("s1234"),
				})
				return err
			},
		},
		{
			name:  "RegistryAuth aws_secret_access_key",
			short: "a1234",
			call: func(c *Client) error {
				_, err := c.Machines.Create(ctx, MachineCreate{
					RegistryAuth: &RegistryAuth{AwsSecretAccessKey: Ptr("a1234")},
				}, nil)
				return err
			},
		},
		{
			name:  "RegistryAuth gcp_service_account_json",
			short: "g1234",
			call: func(c *Client) error {
				_, err := c.Machines.Create(ctx, MachineCreate{
					RegistryAuth: &RegistryAuth{GcpServiceAccountJSON: Ptr("g1234")},
				}, nil)
				return err
			},
		},
		{
			name:  "Daytona outbound_proxy_url",
			short: "p1234",
			call: func(c *Client) error {
				_, err := c.Machines.Create(ctx, MachineCreate{
					Provider: &MachineRouting{Options: &map[string]map[string]any{
						"daytona": {"outbound_proxy_url": "p1234"},
					}},
				}, nil)
				return err
			},
		},
		{
			name:  "E2B nested mcp inline credential",
			short: "m1234",
			call: func(c *Client) error {
				_, err := c.Machines.Create(ctx, MachineCreate{
					Provider: &MachineRouting{Options: &map[string]map[string]any{
						"e2b": {"mcp": map[string]any{"exa": map[string]any{"apiKey": "m1234"}}},
					}},
				}, nil)
				return err
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				raw, _ := io.ReadAll(r.Body)
				msg, _ := json.Marshal("invalid body " + string(raw) + " ticket " + desktopTicket + " key " + testFakeSecret)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, `{"error":{"type":"invalid_request","code":"bad_request","message":`+string(msg)+`}}`)
			}))
			defer srv.Close()

			c, err := NewClient(WithAPIKey(testFakeSecret), WithBaseURL(srv.URL), WithMaxRetries(0))
			if err != nil {
				t.Fatal(err)
			}
			err = tc.call(c)
			var apiErr *Error
			if !errors.As(err, &apiErr) {
				t.Fatalf("got %T %v, want *Error", err, err)
			}
			forms := append(printedForms(apiErr), printedForms(*apiErr)...)
			forms = append(forms, apiErr.Error(), apiErr.String(), apiErr.GoString(), apiErr.Message)
			assertNoLeak(t, tc.name, forms, tc.short, desktopTicket, testFakeSecret)
			if !strings.Contains(apiErr.Message, "[redacted]") {
				t.Fatalf("expected [redacted] in message: %q", apiErr.Message)
			}
		})
	}

	t.Run("MachineFailedError scrubs short nested mcp credential", func(t *testing.T) {
		const shortMCP = "m5678"
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Request-Id", "req_0000000000000000000000f9")
			w.WriteHeader(http.StatusAccepted)
			_, _ = io.WriteString(w, `{"id":"mch_0000000000000000000000f9","project_id":"prj_0000a1b2","created_at":"2026-01-01T00:00:00Z","status":"failed","failure_reason":"all_providers_failed","attempts":[{"provider":"e2b","outcome":"error","detail":"failed with `+shortMCP+` and `+testFakeSecret+`"}]}`)
		}))
		defer srv.Close()

		c, err := NewClient(WithAPIKey(testFakeSecret), WithBaseURL(srv.URL), WithMaxRetries(0))
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.Machines.Create(ctx, MachineCreate{
			Provider: &MachineRouting{Options: &map[string]map[string]any{
				"e2b": {"mcp": map[string]any{"exa": map[string]any{"apiKey": shortMCP}}},
			}},
		}, &CreateMachineParams{Wait: Ptr(true)})
		var mfe *MachineFailedError
		if !errors.As(err, &mfe) {
			t.Fatalf("got %T %v, want *MachineFailedError", err, err)
		}
		forms := append(printedForms(mfe), printedForms(*mfe)...)
		forms = append(forms, mfe.Error())
		assertNoLeak(t, "MachineFailedError", forms, shortMCP, testFakeSecret)
	})
}
