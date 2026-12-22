package meadow

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

const keyJSON = `{"id":"key_0000000000000000000000k1","object":"key","name":"ci"}`
const projectJSON = `{"id":"prj_0000000000000000000000p1","object":"project","name":"renamed"}`

// sentJSON decodes the body of a recorded call into a map, so a test can
// check which fields were sent and which were left out.
func sentJSON(t *testing.T, body string) map[string]any {
	t.Helper()
	var got map[string]any
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("body %q is not a JSON object: %v", body, err)
	}
	return got
}

func TestKeyRenameSendsOnlyTheName(t *testing.T) {
	f, c := newFakeAPI(t, reply(200, keyJSON))
	if _, err := c.Keys.Update(context.Background(), "key_0000000000000000000000k1", KeyUpdate{Name: NullableValue("ci")}); err != nil {
		t.Fatal(err)
	}
	if f.calls[0].Body != `{"name":"ci"}` {
		t.Fatalf("a rename sent %s; want only the name", f.calls[0].Body)
	}
}

func TestKeyUpdateClearsOnlyTheFieldSetToNull(t *testing.T) {
	f, c := newFakeAPI(t, reply(200, keyJSON))
	body := KeyUpdate{MaxTokens: Null[int](), AllowedModels: NullableValue([]string{"gpt-6"})}
	if _, err := c.Keys.Update(context.Background(), "key_0000000000000000000000k1", body); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"max_tokens": nil, "allowed_models": []any{"gpt-6"}}
	if got := sentJSON(t, f.calls[0].Body); !reflect.DeepEqual(got, want) {
		t.Fatalf("sent %v, want %v", got, want)
	}
}

func TestProjectRenameSendsOnlyTheName(t *testing.T) {
	f, c := newFakeAPI(t, reply(200, projectJSON))
	if _, err := c.Projects.Update(context.Background(), "prj_0000000000000000000000p1", ProjectUpdate{Name: Ptr("renamed")}); err != nil {
		t.Fatal(err)
	}
	if f.calls[0].Body != `{"name":"renamed"}` {
		t.Fatalf("a rename sent %s; want only the name", f.calls[0].Body)
	}
}

func TestProjectUpdateCanClearTheWebhook(t *testing.T) {
	f, c := newFakeAPI(t, reply(200, projectJSON))
	if _, err := c.Projects.Update(context.Background(), "prj_0000000000000000000000p1", ProjectUpdate{WebhookURL: Null[string]()}); err != nil {
		t.Fatal(err)
	}
	if f.calls[0].Body != `{"webhook_url":null}` {
		t.Fatalf("sent %s, want only webhook_url as null", f.calls[0].Body)
	}
}

func TestProviderKeyProjectListKeepsEmptyAndNull(t *testing.T) {
	cases := map[string]struct {
		ids  Nullable[[]string]
		want string
	}{
		"left out":   {Nullable[[]string]{}, `{"credentials":{"api_key":"k"}}`},
		"null":       {Null[[]string](), `{"credentials":{"api_key":"k"},"project_ids":null}`},
		"empty list": {NullableValue([]string{}), `{"credentials":{"api_key":"k"},"project_ids":[]}`},
		"one":        {NullableValue([]string{"prj_0000a1"}), `{"credentials":{"api_key":"k"},"project_ids":["prj_0000a1"]}`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f, c := newFakeAPI(t, reply(200, `{"provider":"openai","object":"provider_key"}`))
			body := ProviderKeyWrite{Credentials: &map[string]any{"api_key": "k"}, ProjectIds: tc.ids}
			if _, err := c.ProviderKeys.Set(context.Background(), "openai", body); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(sentJSON(t, f.calls[0].Body), sentJSON(t, tc.want)) {
				t.Fatalf("sent %s, want %s", f.calls[0].Body, tc.want)
			}
		})
	}
}

// TestProviderKeyWriteSendsProjectID checks that SetKey sends project_id, the
// field that replaces project_ids, and that the answer carries it.
func TestProviderKeyWriteSendsProjectID(t *testing.T) {
	f, c := newFakeAPI(t, reply(200, `{"provider":"openai","project_id":"prj_0000a1","created_at":"2026-01-01T00:00:00Z"}`))
	body := NamedProviderKeyWrite{Credentials: &map[string]any{"api_key": "k"}, ProjectID: Ptr("prj_0000a1")}
	key, err := c.ProviderKeys.SetKey(context.Background(), "openai", "ci", body)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"credentials":{"api_key":"k"},"project_id":"prj_0000a1"}`
	if !reflect.DeepEqual(sentJSON(t, f.calls[0].Body), sentJSON(t, want)) {
		t.Fatalf("sent %s, want %s", f.calls[0].Body, want)
	}
	if key.ProjectID == nil || *key.ProjectID != "prj_0000a1" {
		t.Fatalf("key %v", key)
	}
}

// TestEmptyRequestBodiesSendNothing marshals the zero value of every request
// body type. Each sends only the fields the spec marks required, so an
// optional field the caller did not set never reaches the server, as a value
// or as null.
func TestEmptyRequestBodiesSendNothing(t *testing.T) {
	bodies := map[string]struct {
		v    any
		want string
	}{
		"KeyCreate":                  {KeyCreate{}, `{"project_id":""}`},
		"KeyUpdate":                  {KeyUpdate{}, `{}`},
		"KeyRotate":                  {KeyRotate{}, `{}`},
		"ProjectCreate":              {ProjectCreate{}, `{"name":""}`},
		"ProjectUpdate":              {ProjectUpdate{}, `{}`},
		"ProviderKeyWrite":           {ProviderKeyWrite{}, `{}`},
		"NamedProviderKeyWrite":      {NamedProviderKeyWrite{}, `{}`},
		"ProviderKeyUpdate":          {ProviderKeyUpdate{}, `{}`},
		"BudgetWrite":                {BudgetWrite{}, `{"limit_usd":0,"reset_interval":""}`},
		"MachineCreate":              {MachineCreate{}, `{}`},
		"MachineUpdate":              {MachineUpdate{}, `{}`},
		"MachineSecretPut":           {MachineSecretPut{}, `{"kind":"","target":""}`},
		"AttachMachineSecretRequest": {AttachMachineSecretRequest{}, `{"name":""}`},
		"ImageCreate":                {ImageCreate{}, `{}`},
		"SnapshotCreate":             {SnapshotCreate{}, `{}`},
		"DesktopInput":               {DesktopInput{}, `{"type":""}`},
		"AgentCredentialPut":         {AgentCredentialPut{}, `{}`},
		"AgentCredentialPatch":       {AgentCredentialPatch{}, `{"name":""}`},
		"AgentProfileCreate":         {AgentProfileCreate{}, `{"harnesses":null,"name":""}`},
		"AgentProfilePatch":          {AgentProfilePatch{}, `{}`},
		"UserAPIKeyPut":              {UserAPIKeyPut{}, `{}`},
		"ModalEnvironments":          {ModalEnvironmentsRequest{}, `{}`},
		"InviteCreate":               {InviteCreate{}, `{"email":"","role":""}`},
		"MemberUpdate":               {MemberUpdate{}, `{"role":""}`},
		"UserPreferencesWrite":       {UserPreferencesWrite{}, `{"home_layout":null}`},
		"ExecRequest":                {ExecRequest{}, `{"command":null}`},
		"AccessRequestCreate":        {AccessRequestCreate{}, `{"company":"","email":"","name":"","needs":"","use_case":""}`},
		"writeExecStdin":             {apigen.WriteExecStdinJSONRequestBody{}, `{}`},
	}
	for name, tc := range bodies {
		raw, err := json.Marshal(tc.v)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if string(raw) != tc.want {
			t.Errorf("%s{} marshals to %s, want %s", name, raw, tc.want)
		}
	}
}
