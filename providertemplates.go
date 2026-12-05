package meadow

import (
	"context"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// ProviderTemplatesService lists and cleans up the templates Meadow built
// in the project's account at a provider (E2B today), and their tags. It
// sees only templates Meadow built for this project with the project's
// provider key. Get it from [Client].
//
// Every method is behind the e2b-template-management feature flag, which
// may be off for the account: then the call returns a
// [*FeatureDisabledError].
type ProviderTemplatesService struct{ c *Client }

// List returns the templates Meadow built at provider for this project
// (listProviderTemplates). params.MeadowOnly keeps only the ones Meadow
// named (meadow-*).
func (s *ProviderTemplatesService) List(ctx context.Context, provider string, params *ListProviderTemplatesParams, opts ...RequestOption) (*ProviderTemplateList, error) {
	if err := pathIDs("provider", provider); err != nil {
		return nil, err
	}
	var p ListProviderTemplatesParams
	if params != nil {
		p = *params
	}
	return callJSON[ProviderTemplateList](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewListProviderTemplatesRequest(server, provider, &p)
	}})
}

// Cleanup deletes the templates named meadow-* that Meadow built at
// provider for this project, and never a template you named
// (cleanupProviderTemplates). It skips the ones in body.KeepTemplateIds,
// the ones updated within body.OlderThanSeconds, and the ones an image or
// a live sandbox still uses. nil body uses the API's defaults. It is safe
// to send again.
func (s *ProviderTemplatesService) Cleanup(ctx context.Context, provider string, body *ProviderTemplateCleanupRequest, opts ...RequestOption) (*ProviderTemplateCleanupResult, error) {
	if err := pathIDs("provider", provider); err != nil {
		return nil, err
	}
	var b ProviderTemplateCleanupRequest
	if body != nil {
		b = *body
	}
	return callJSON[ProviderTemplateCleanupResult](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewCleanupProviderTemplatesRequest(server, provider, b)
	}})
}

// ListTags lists the tags of template at provider
// (listProviderTemplateTags). A template Meadow did not build for this
// project returns 404.
func (s *ProviderTemplatesService) ListTags(ctx context.Context, provider, template string, opts ...RequestOption) (*ProviderTemplateTagList, error) {
	if err := pathIDs("provider", provider); err != nil {
		return nil, err
	}
	params := &apigen.ListProviderTemplateTagsParams{Template: template}
	return callJSON[ProviderTemplateTagList](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewListProviderTemplateTagsRequest(server, provider, params)
	}})
}

// AssignTags assigns body.Tags to body.Target, "name:tag" or
// "name:build_id" (assignProviderTemplateTags). It is safe to send again.
func (s *ProviderTemplatesService) AssignTags(ctx context.Context, provider string, body ProviderTemplateTagsAssignRequest, opts ...RequestOption) (*ProviderTemplateTagsAssignResult, error) {
	if err := pathIDs("provider", provider); err != nil {
		return nil, err
	}
	return callJSON[ProviderTemplateTagsAssignResult](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewAssignProviderTemplateTagsRequest(server, provider, body)
	}})
}

// DeleteTags removes body.Tags from body.Template, and keeps its builds
// (deleteProviderTemplateTags). It is safe to send again.
func (s *ProviderTemplatesService) DeleteTags(ctx context.Context, provider string, body ProviderTemplateTagsDeleteRequest, opts ...RequestOption) error {
	if err := pathIDs("provider", provider); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteProviderTemplateTagsRequest(server, provider, body)
	}}, nil)
}

// ProviderWebhooksService makes and removes the receivers of a provider's
// sandbox lifecycle webhooks, so Meadow learns at once when the provider
// ends a sandbox. E2B is the only provider today. Get it from [Client].
// The methods need the admin scope.
type ProviderWebhooksService struct{ c *Client }

// ListE2B returns the project's E2B receivers, oldest first, without their
// secrets (listE2BWebhooks).
func (s *ProviderWebhooksService) ListE2B(ctx context.Context, opts ...RequestOption) ([]ProviderWebhook, error) {
	return callList[ProviderWebhook](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewListE2BWebhooksRequest})
}

// CreateE2B makes a receiver with a new signing secret, and returns the
// secret once (createE2BWebhook). Register URL with E2B as a sandbox
// lifecycle webhook, with Secret as its signature secret. fmt prints the
// secret hidden. A project keeps up to 5 receivers. It is sent once, so a
// retry never makes a second receiver.
func (s *ProviderWebhooksService) CreateE2B(ctx context.Context, opts ...RequestOption) (*ProviderWebhookCreated, error) {
	return callJSON[ProviderWebhookCreated](ctx, s.c, call{opts: opts, build: apigen.NewCreateE2BWebhookRequest})
}

// DeleteE2B deletes a receiver (deleteE2BWebhook). Deliveries to it fail
// from then on; remove the webhook at E2B too. No feature flag turns it
// off. It is safe to send again.
func (s *ProviderWebhooksService) DeleteE2B(ctx context.Context, webhookID string, opts ...RequestOption) error {
	if err := pathIDs("webhookID", webhookID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteE2BWebhookRequest(server, webhookID)
	}}, nil)
}
