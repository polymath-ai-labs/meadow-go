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
