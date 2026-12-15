package meadow

import (
	"context"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// BudgetsService holds the budget operations: one budget for the account and
// one per project. Get it from [Client].
type BudgetsService struct{ c *Client }

// Get reads the account budget (getAccountBudget). It returns a 404
// [*Error] when none is set.
func (s *BudgetsService) Get(ctx context.Context, opts ...RequestOption) (*Budget, error) {
	return callJSON[Budget](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewGetAccountBudgetRequest})
}

// Set sets the account budget, replacing any set before (putAccountBudget).
func (s *BudgetsService) Set(ctx context.Context, body BudgetWrite, opts ...RequestOption) (*Budget, error) {
	return callJSON[Budget](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewPutAccountBudgetRequest(server, body)
	}})
}

// Delete removes the account budget (deleteAccountBudget).
func (s *BudgetsService) Delete(ctx context.Context, opts ...RequestOption) error {
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: apigen.NewDeleteAccountBudgetRequest}, nil)
}

// GetProject reads the budget of a project (getProjectBudget). It returns a
// 404 [*Error] when none is set.
func (s *BudgetsService) GetProject(ctx context.Context, projectID string, opts ...RequestOption) (*Budget, error) {
	if err := pathIDs("projectID", projectID); err != nil {
		return nil, err
	}
	return callJSON[Budget](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetProjectBudgetRequest(server, projectID)
	}})
}

// SetProject sets the budget of a project, replacing any set before
// (putProjectBudget).
func (s *BudgetsService) SetProject(ctx context.Context, projectID string, body BudgetWrite, opts ...RequestOption) (*Budget, error) {
	if err := pathIDs("projectID", projectID); err != nil {
		return nil, err
	}
	return callJSON[Budget](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewPutProjectBudgetRequest(server, projectID, body)
	}})
}

// DeleteProject removes the budget of a project (deleteProjectBudget).
func (s *BudgetsService) DeleteProject(ctx context.Context, projectID string, opts ...RequestOption) error {
	if err := pathIDs("projectID", projectID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteProjectBudgetRequest(server, projectID)
	}}, nil)
}

// UpdateProjectNotificationChannel replaces only the email notification
// channel of a project's budget (patchProjectBudgetNotificationChannel).
// ExpectedUpdatedAt must match the budget's current updated_at timestamp.
func (s *BudgetsService) UpdateProjectNotificationChannel(ctx context.Context, projectID string, body BudgetNotificationChannelPatch, opts ...RequestOption) (*Budget, error) {
	if err := pathIDs("projectID", projectID); err != nil {
		return nil, err
	}
	return callJSON[Budget](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewPatchProjectBudgetNotificationChannelRequest(server, projectID, body)
	}})
}
