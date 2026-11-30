package meadow

import (
	"context"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// AuditLogsService reads the audit log of the account. Get it from [Client].
type AuditLogsService struct{ c *Client }

// List returns the first page of audit log entries, newest first
// (listAuditLogs). Range over [Page.All] to read every entry.
func (s *AuditLogsService) List(ctx context.Context, params *ListAuditLogsParams, opts ...RequestOption) (*Page[AuditLog], error) {
	return getPage[AuditLog](ctx, s.c, params, opts, apigen.NewListAuditLogsRequest,
		func(p *ListAuditLogsParams, cursor *string) { p.Cursor = cursor })
}
