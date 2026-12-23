package meadow

import (
	"context"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// AgentProfilesService manages your personal multi-harness agent profiles.
// Get it from [Client].
type AgentProfilesService struct{ c *Client }

// List returns your personal agent harness profiles (listAgentProfiles).
func (s *AgentProfilesService) List(ctx context.Context, opts ...RequestOption) ([]AgentProfile, error) {
	return callList[AgentProfile](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewListAgentProfilesRequest})
}

// Create creates a personal agent harness profile (createAgentProfile). It
// is sent once on a 5xx or a lost connection.
func (s *AgentProfilesService) Create(ctx context.Context, body AgentProfileCreate, opts ...RequestOption) (*AgentProfile, error) {
	return callJSON[AgentProfile](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateAgentProfileRequest(server, body)
	}})
}

// Get reads one of your personal agent harness profiles by name or id
// (getAgentProfile).
func (s *AgentProfilesService) Get(ctx context.Context, profile string, opts ...RequestOption) (*AgentProfile, error) {
	if err := pathIDs("profile", profile); err != nil {
		return nil, err
	}
	return callJSON[AgentProfile](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetAgentProfileRequest(server, profile)
	}})
}

// Update changes a personal agent harness profile (updateAgentProfile). A
// rename or an expected_updated_at check is sent once on a 5xx or a lost
// connection.
func (s *AgentProfilesService) Update(ctx context.Context, profile string, body AgentProfilePatch, opts ...RequestOption) (*AgentProfile, error) {
	if err := pathIDs("profile", profile); err != nil {
		return nil, err
	}
	safe := body.Name == nil && body.ExpectedUpdatedAt == nil
	return callJSON[AgentProfile](ctx, s.c, call{opts: opts, safe: safe, build: func(server string) (*http.Request, error) {
		return apigen.NewUpdateAgentProfileRequest(server, profile, body)
	}})
}

// Delete removes one of your personal agent harness profiles
// (deleteAgentProfile).
func (s *AgentProfilesService) Delete(ctx context.Context, profile string, opts ...RequestOption) error {
	if err := pathIDs("profile", profile); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteAgentProfileRequest(server, profile)
	}}, nil)
}
