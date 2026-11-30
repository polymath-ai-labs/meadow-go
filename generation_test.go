package meadow

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

const generationBody = `{"data":{"id":"req_000000000000000000000138","upstream_id":"msg_000000000000000000000139",` +
	`"total_cost":0.002,"created_at":"2026-01-01T00:31:00Z","model":"claude-haiku-4-5","app_id":null,` +
	`"provider_name":"Anthropic","tokens_prompt":12,"tokens_completion":3,"origin":"","usage":0,"is_byok":true,` +
	`"api_type":"completions","data_region":"us","workspace_id":"acct_0000000000000000000000a1",` +
	`"request_id":"req_000000000000000000000138","project_id":"prj_0000000000000000000000p1",` +
	`"key_id":"key_0000000000000000000000k1","provider_model_id":"claude-haiku-4-5","format":"messages",` +
	`"status":200,"attempts":1,"cost_status":"measured"}}`

func TestGetGenerationSendsTheIDAsAQuery(t *testing.T) {
	f, c := newFakeAPI(t, reply(200, generationBody))
	got, err := c.Usage.GetGeneration(context.Background(), "chatcmpl-abc 1/2")
	if err != nil {
		t.Fatal(err)
	}
	sent := f.calls[0]
	if sent.Method != "GET" || sent.Path != "/v1/generation" || sent.Query != "id=chatcmpl-abc+1%2F2" {
		t.Fatalf("sent %s %s?%s", sent.Method, sent.Path, sent.Query)
	}
	d := got
	if d.ID != "req_000000000000000000000138" || d.TotalCost == nil || *d.TotalCost != 0.002 ||
		d.TokensPrompt == nil || *d.TokensPrompt != 12 || d.Attempts != 1 || !d.IsByok {
		t.Fatalf("decoded %v", got)
	}
}

func TestGetGenerationNotFound(t *testing.T) {
	_, c := newFakeAPI(t, reply(404, `{"error":{"type":"not_found","code":"generation_not_found","message":"no such call"},"request_id":"req_000000000000000000000009"}`))
	_, err := c.Usage.GetGeneration(context.Background(), "req_000000000000000000000001")
	var apiErr *Error
	if !IsNotFound(err) || !errors.As(err, &apiErr) || apiErr.Code != "generation_not_found" {
		t.Fatalf("got %v", err)
	}
}

func TestGetGenerationRetriesA5xx(t *testing.T) {
	f, c := newFakeAPI(t, reply(502, errBody), reply(200, generationBody))
	if _, err := c.Usage.GetGeneration(context.Background(), "req_000000000000000000000138"); err != nil || len(f.calls) != 2 {
		t.Fatalf("%v after %d sends", err, len(f.calls))
	}
}

func TestModelRoutingSortAndMaxPrice(t *testing.T) {
	var byPrice, grouped ModelRoutingSort
	if err := byPrice.FromModelRoutingSortBy(ModelRoutingSortByPrice); err != nil {
		t.Fatal(err)
	}
	if err := grouped.FromModelRoutingSortOptions(ModelRoutingSortOptions{
		By: Ptr(ModelRoutingSortByPrice), Partition: Ptr(ModelRoutingSortPartitionNone),
	}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		routing ModelRouting
		want    string
	}{
		{ModelRouting{Sort: &byPrice}, `{"sort":"price"}`},
		{ModelRouting{Sort: &grouped}, `{"sort":{"by":"price","partition":"none"}}`},
		{
			ModelRouting{MaxPrice: &ModelRoutingMaxPrice{Prompt: Ptr(json.Number("1")), Completion: Ptr(json.Number("0.25"))}},
			`{"max_price":{"completion":0.25,"prompt":1}}`,
		},
	} {
		got, err := json.Marshal(tc.routing)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != tc.want {
			t.Errorf("sent %s, want %s", got, tc.want)
		}
	}

	// A project read back holds either form of sort, and a cap written as a
	// number or a decimal string.
	var read ModelRouting
	if err := json.Unmarshal([]byte(`{"sort":{"by":"price"},"max_price":{"prompt":"0.5","completion":4}}`), &read); err != nil {
		t.Fatal(err)
	}
	opts, err := read.Sort.AsModelRoutingSortOptions()
	if err != nil || opts.By == nil || *opts.By != ModelRoutingSortByPrice {
		t.Fatalf("sort %v: %v", opts, err)
	}
	if *read.MaxPrice.Prompt != "0.5" || *read.MaxPrice.Completion != "4" {
		t.Fatalf("max_price %v %v", *read.MaxPrice.Prompt, *read.MaxPrice.Completion)
	}
}

func TestProjectRoutingSendsSortAndMaxPrice(t *testing.T) {
	f, c := newFakeAPI(t, reply(200, `{"id":"prj_0000000000000000000000p1","name":"p"}`))
	var byPrice ModelRoutingSort
	if err := byPrice.FromModelRoutingSortBy(ModelRoutingSortByPrice); err != nil {
		t.Fatal(err)
	}
	_, err := c.Projects.Update(context.Background(), "prj_0000000000000000000000p1", ProjectUpdate{
		Routing: &ProjectRouting{Models: &ProjectModelRouting{
			Sort:     &byPrice,
			MaxPrice: &ModelRoutingMaxPrice{Prompt: Ptr(json.Number("0.25"))},
			PerModel: &map[string]ModelRouting{"gpt-5": {Only: &[]ProviderSlug{ProviderSlugOpenai}}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"routing":{"models":{"max_price":{"prompt":0.25},"per_model":{"gpt-5":{"only":["openai"]}},"sort":"price"}}}`
	if f.calls[0].Body != want {
		t.Fatalf("sent %s, want %s", f.calls[0].Body, want)
	}
}
