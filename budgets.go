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
	var out Budget
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: apigen.NewGetAccountBudgetRequest}, &out)
	return result(&out, err)
}

// Put sets the account budget, replacing any set before (putAccountBudget).
func (s *BudgetsService) Put(ctx context.Context, body BudgetWrite, opts ...RequestOption) (*Budget, error) {
	var out Budget
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewPutAccountBudgetRequest(server, body)
	}}, &out)
	return result(&out, err)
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
	var out Budget
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetProjectBudgetRequest(server, projectID)
	}}, &out)
	return result(&out, err)
}

// PutProject sets the budget of a project, replacing any set before
// (putProjectBudget).
func (s *BudgetsService) PutProject(ctx context.Context, projectID string, body BudgetWrite, opts ...RequestOption) (*Budget, error) {
	if err := pathIDs("projectID", projectID); err != nil {
		return nil, err
	}
	var out Budget
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewPutProjectBudgetRequest(server, projectID, body)
	}}, &out)
	return result(&out, err)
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
	p := ListAuditLogsParams{}
	if params != nil {
		p = *params
	}
	page := &Page[AuditLog]{}
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewListAuditLogsRequest(server, &p)
	}}, page)
	if err != nil {
		return nil, err
	}
	page.fetch = func(ctx context.Context, cursor string) (*Page[AuditLog], error) {
		next := p
		next.Cursor = &cursor
		return s.List(ctx, &next, opts...)
	}
	return page, nil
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
	var out CreatedKey
	err := s.c.doJSON(ctx, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewRotateKeyRequest(server, keyID, params, body)
	}}, &out)
	return result(&out, err)
}
