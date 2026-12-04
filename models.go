package meadow

import (
	"context"
	"net/http"
	"strings"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// ModelsService lists the models the client's key can reach. It does not
// call models: point the official OpenAI, Anthropic or Google SDK at
// [Client.OpenAIBaseURL], [Client.AnthropicBaseURL] or
// [Client.GoogleBaseURL] with a Meadow key for that. Get it from [Client].
type ModelsService struct{ c *Client }

// List returns every model the key can use now, with the providers that
// serve each one and the formats each accepts (listModels). It is not
// paged. While the provider-model-lists feature is on for the account, the
// list also holds the models of each stored provider key's own model list,
// and Warnings names each key whose list could not be read. That feature
// may be off for the account.
func (s *ModelsService) List(ctx context.Context, opts ...RequestOption) (*ModelList, error) {
	return callJSON[ModelList](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewListModelsRequest})
}

// Get returns one model the key can reach, such as
// "claude-haiku-4-5-20251001" (getModel). It is behind the
// model-catalog-v2 feature flag, which may be off for the account: then
// it returns a 404.
func (s *ModelsService) Get(ctx context.Context, model string, opts ...RequestOption) (*Model, error) {
	if err := pathIDs("model", model); err != nil {
		return nil, err
	}
	return callJSON[Model](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetModelRequest(server, model)
	}})
}

// ListGemini returns the models in the Gemini API format, one page at a
// time (listGeminiModels): pass NextPageToken as params.PageToken for the
// next page. It is behind the model-catalog-v2 feature flag, which may be
// off for the account: then it returns a 404.
func (s *ModelsService) ListGemini(ctx context.Context, params *ListGeminiModelsParams, opts ...RequestOption) (*GeminiModelList, error) {
	var p ListGeminiModelsParams
	if params != nil {
		p = *params
	}
	return callJSON[GeminiModelList](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewListGeminiModelsRequest(server, &p)
	}})
}

// GetGemini returns one model in the Gemini API format, such as
// "gemini-3.1-flash-lite-preview" (getGeminiModel). It is behind the
// model-catalog-v2 feature flag, which may be off for the account: then
// it returns a 404.
func (s *ModelsService) GetGemini(ctx context.Context, model string, opts ...RequestOption) (*GeminiModel, error) {
	if err := pathIDs("model", model); err != nil {
		return nil, err
	}
	return callJSON[GeminiModel](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetGeminiModelRequest(server, model)
	}})
}

// OpenAIBaseURL returns the base URL to give the official OpenAI SDK, with
// a Meadow key as its API key: the client's base URL with "/v1" added,
// such as "https://api.usemeadow.ai/v1".
func (c *Client) OpenAIBaseURL() string { return strings.TrimRight(c.baseURL, "/") + "/v1" }

// AnthropicBaseURL returns the base URL to give the official Anthropic
// SDK, with a Meadow key as its API key: the client's base URL, such as
// "https://api.usemeadow.ai". The SDK adds "/v1/messages" itself.
func (c *Client) AnthropicBaseURL() string { return strings.TrimRight(c.baseURL, "/") }

// GoogleBaseURL returns the base URL to give the official Google Gen AI
// SDK, with a Meadow key as its API key: the client's base URL, such as
// "https://api.usemeadow.ai". The SDK adds "/v1beta/models/..." itself.
func (c *Client) GoogleBaseURL() string { return strings.TrimRight(c.baseURL, "/") }
