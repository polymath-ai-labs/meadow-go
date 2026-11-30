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

// Put sets the account budget, replacing any set before (putAccountBudget).
func (s *BudgetsService) Put(ctx context.Context, body BudgetWrite, opts ...RequestOption) (*Budget, error) {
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

// PutProject sets the budget of a project, replacing any set before
// (putProjectBudget).
func (s *BudgetsService) PutProject(ctx context.Context, projectID string, body BudgetWrite, opts ...RequestOption) (*Budget, error) {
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

// AuditLogsService reads the audit log of the account. Get it from [Client].
type AuditLogsService struct{ c *Client }

// List returns the first page of audit log entries, newest first
// (listAuditLogs). Range over [Page.All] to read every entry.
func (s *AuditLogsService) List(ctx context.Context, params *ListAuditLogsParams, opts ...RequestOption) (*Page[AuditLog], error) {
	return getPage[AuditLog](ctx, s.c, params, opts, apigen.NewListAuditLogsRequest,
		func(p *ListAuditLogsParams, cursor *string) { p.Cursor = cursor })
}

// Rotate replaces the secret of a key and returns the new one, which is shown
// once (rotateKey). Set GracePeriodSeconds to keep the old secret working for
// a while. It sends an Idempotency-Key, as [KeysService.Create] does: the
// one from [WithIdempotencyKey], else a random one, and none on a client with
// a session token. It is still sent once on a 5xx or a lost connection, as a
// repeat would rotate again: read the key before you rotate again.
func (s *KeysService) Rotate(ctx context.Context, keyID string, body KeyRotate, opts ...RequestOption) (*CreatedKey, error) {
	if err := pathIDs("keyID", keyID); err != nil {
		return nil, err
	}
	params := &RotateKeyParams{IdempotencyKey: s.c.idempotencyKey(nil, opts)}
	return callJSON[CreatedKey](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewRotateKeyRequest(server, keyID, params, body)
	}})
}
