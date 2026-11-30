package meadow

import (
	"context"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// UsageService holds the usage operations. Get it from [Client].
type UsageService struct{ c *Client }

// Get returns usage and cost over a time range (getUsage).
func (s *UsageService) Get(ctx context.Context, params *GetUsageParams, opts ...RequestOption) (*UsageReport, error) {
	var p GetUsageParams
	if params != nil {
		p = *params
	}
	return callJSON[UsageReport](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetUsageRequest(server, &p)
	}})
}

// ListRequests returns the first page of usage records, one per model call
// (listUsageRequests).
func (s *UsageService) ListRequests(ctx context.Context, params *ListUsageRequestsParams, opts ...RequestOption) (*Page[UsageRequest], error) {
	return getPage[UsageRequest](ctx, s.c, params, opts, apigen.NewListUsageRequestsRequest,
		func(p *ListUsageRequestsParams, cursor *string) { p.Cursor = cursor })
}

// GetGeneration reads one model call by id, in OpenRouter's generation
// shape (getGeneration): the provider that answered, the model, the tokens,
// the latency and the cost. id is Meadow's request id (the
// x-request-id header of the call, req_...) or the id in the provider's
// answer, such as a chat completion's id. The record is written when the
// call ends, so a lookup right after the answer can return a 404 with code
// generation_not_found for a moment. An API key reads its own calls; one
// with the admin scope reads any call in the account.
func (s *UsageService) GetGeneration(ctx context.Context, id string, opts ...RequestOption) (*Generation, error) {
	params := &apigen.GetGenerationParams{ID: id}
	resp, err := callJSON[apigen.GenerationResponse](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetGenerationRequest(server, params)
	}})
	if err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// GetPricing returns the list prices Meadow holds, for models per million
// tokens and for sandboxes per hour, as decimal strings in US dollars
// (getPricing). They are list prices, not a bill. Needs no key; the client
// sends none on this call.
func (s *UsageService) GetPricing(ctx context.Context, opts ...RequestOption) (*PricingTable, error) {
	return callJSON[PricingTable](ctx, s.c, call{opts: opts, safe: true, public: true, build: apigen.NewGetPricingRequest})
}

// GetRetention returns how many days Meadow keeps usage records and audit
// log entries (getRetention). A nil field means kept with no limit.
func (s *UsageService) GetRetention(ctx context.Context, opts ...RequestOption) (*Retention, error) {
	return callJSON[Retention](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewGetRetentionRequest})
}
