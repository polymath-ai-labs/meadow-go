package meadow

import (
	"context"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// ProjectsService holds the project operations. Get it from [Client].
type ProjectsService struct{ c *Client }

// Create creates a project (createProject). It is sent once on a 5xx or a
// lost connection: list the projects before you create it again.
func (s *ProjectsService) Create(ctx context.Context, body ProjectCreate, opts ...RequestOption) (*Project, error) {
	params := &apigen.CreateProjectParams{IdempotencyKey: s.c.idempotencyKey(nil, opts)}
	return callJSON[Project](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateProjectRequest(server, params, body)
	}})
}

// Get reads a project (getProject).
func (s *ProjectsService) Get(ctx context.Context, projectID string, opts ...RequestOption) (*Project, error) {
	if err := pathIDs("projectID", projectID); err != nil {
		return nil, err
	}
	return callJSON[Project](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetProjectRequest(server, projectID)
	}})
}

// List returns every project of the account (listProjects).
func (s *ProjectsService) List(ctx context.Context, opts ...RequestOption) ([]Project, error) {
	return callList[Project](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewListProjectsRequest})
}

// Update changes the fields of a project that body sets (updateProject). With
// RotateWebhookSecret set it is sent once on a 5xx, a timeout or a lost
// connection, as a repeat would rotate the secret again.
func (s *ProjectsService) Update(ctx context.Context, projectID string, body ProjectUpdate, opts ...RequestOption) (*Project, error) {
	if err := pathIDs("projectID", projectID); err != nil {
		return nil, err
	}
	rotates := body.RotateWebhookSecret != nil && *body.RotateWebhookSecret
	return callJSON[Project](ctx, s.c, call{opts: opts, safe: !rotates, build: func(server string) (*http.Request, error) {
		return apigen.NewUpdateProjectRequest(server, projectID, body)
	}})
}

// Delete deletes a project (deleteProject).
func (s *ProjectsService) Delete(ctx context.Context, projectID string, opts ...RequestOption) error {
	if err := pathIDs("projectID", projectID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteProjectRequest(server, projectID)
	}}, nil)
}

// ListMembers returns the people added to a project, oldest first
// (listProjectMembers). On a restricted project they are the members and
// viewers who can see it. Needs the admin scope, or an owner or admin.
func (s *ProjectsService) ListMembers(ctx context.Context, projectID string, opts ...RequestOption) ([]ProjectMember, error) {
	if err := pathIDs("projectID", projectID); err != nil {
		return nil, err
	}
	return callList[ProjectMember](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewListProjectMembersRequest(server, projectID)
	}})
}

// AddMember adds a person of the account to a project, so they see it while
// it is restricted (addProjectMember). Adding a person who is already there
// returns their row and changes nothing. A user id that is not a person in
// the account gets 404 member_not_found. Needs the admin scope, or an owner
// or admin.
func (s *ProjectsService) AddMember(ctx context.Context, projectID, userID string, opts ...RequestOption) (*ProjectMember, error) {
	if err := pathIDs("projectID", projectID, "userID", userID); err != nil {
		return nil, err
	}
	return callJSON[ProjectMember](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewAddProjectMemberRequest(server, projectID, userID)
	}})
}

// RemoveMember removes a person from a project, and revokes the keys they
// minted in it as a member or viewer (removeProjectMember). A person who was
// not added gets 404 member_not_found. Needs the admin scope, or an owner or
// admin.
func (s *ProjectsService) RemoveMember(ctx context.Context, projectID, userID string, opts ...RequestOption) error {
	if err := pathIDs("projectID", projectID, "userID", userID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewRemoveProjectMemberRequest(server, projectID, userID)
	}}, nil)
}

// GetAlertPreferences reads a project's alert preferences catalog, channel
// masters, destination readiness, and effective delivery states
// (getProjectAlertPreferences). Needs the admin scope, or a viewer or above.
func (s *ProjectsService) GetAlertPreferences(ctx context.Context, projectID string, opts ...RequestOption) (*ProjectAlertPreferences, error) {
	if err := pathIDs("projectID", projectID); err != nil {
		return nil, err
	}
	return callJSON[ProjectAlertPreferences](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetProjectAlertPreferencesRequest(server, projectID)
	}})
}

// SetAlertPreferences replaces a project's email and webhook master switches
// and sparse per-event alert overrides (putProjectAlertPreferences). Omitted
// events revert to catalog defaults. Needs the admin scope, or an owner or
// admin.
func (s *ProjectsService) SetAlertPreferences(ctx context.Context, projectID string, body ProjectAlertPreferencesWrite, opts ...RequestOption) (*ProjectAlertPreferences, error) {
	if err := pathIDs("projectID", projectID); err != nil {
		return nil, err
	}
	return callJSON[ProjectAlertPreferences](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewPutProjectAlertPreferencesRequest(server, projectID, body)
	}})
}

// CopyAgentCredentials copies project sign-ins (copyAgentCredentials).
func (s *ProjectsService) CopyAgentCredentials(ctx context.Context, projectID string, body CopyAgentCredentialsRequest, opts ...RequestOption) (*AgentCredentialCopy, error) {
	if err := pathIDs("projectID", projectID); err != nil {
		return nil, err
	}
	return callJSON[AgentCredentialCopy](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewCopyAgentCredentialsRequest(server, projectID, body)
	}})
}

// StartAgentLogin starts a project sign-in (startProjectAgentLogin).
func (s *ProjectsService) StartAgentLogin(ctx context.Context, projectID string, body StartProjectAgentLoginRequest, opts ...RequestOption) (*ProjectAgentLogin, error) {
	if err := pathIDs("projectID", projectID); err != nil {
		return nil, err
	}
	return callJSON[ProjectAgentLogin](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewStartProjectAgentLoginRequest(server, projectID, body)
	}})
}

// GetAgentLogin reads the sign-in status (getProjectAgentLogin).
func (s *ProjectsService) GetAgentLogin(ctx context.Context, projectID string, loginID string, opts ...RequestOption) (*ProjectAgentLogin, error) {
	if err := pathIDs("projectID", projectID, "loginID", loginID); err != nil {
		return nil, err
	}
	return callJSON[ProjectAgentLogin](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetProjectAgentLoginRequest(server, projectID, loginID)
	}})
}

// CancelAgentLogin cancels a pending sign-in (cancelProjectAgentLogin).
func (s *ProjectsService) CancelAgentLogin(ctx context.Context, projectID string, loginID string, opts ...RequestOption) (*ProjectAgentLogin, error) {
	if err := pathIDs("projectID", projectID, "loginID", loginID); err != nil {
		return nil, err
	}
	return callJSON[ProjectAgentLogin](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewCancelProjectAgentLoginRequest(server, projectID, loginID)
	}})
}

// SubmitAgentLoginCode submits a single-use code (submitProjectAgentLoginCode).
func (s *ProjectsService) SubmitAgentLoginCode(ctx context.Context, projectID string, loginID string, body SubmitProjectAgentLoginCodeRequest, opts ...RequestOption) (*ProjectAgentLogin, error) {
	if err := pathIDs("projectID", projectID, "loginID", loginID); err != nil {
		return nil, err
	}
	return callJSON[ProjectAgentLogin](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewSubmitProjectAgentLoginCodeRequest(server, projectID, loginID, body)
	}})
}
