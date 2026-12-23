package meadow

import (
	"context"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// UserAgentLoginsService starts and tracks user-level coding agent sign-ins
// without a running machine. Get it from [Client].
type UserAgentLoginsService struct{ c *Client }

// Start starts a user-level coding agent sign-in (startUserAgentLogin). It
// is sent once on a 5xx or a lost connection.
func (s *UserAgentLoginsService) Start(ctx context.Context, body StartProjectAgentLoginRequest, opts ...RequestOption) (*ProjectAgentLogin, error) {
	return callJSON[ProjectAgentLogin](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewStartUserAgentLoginRequest(server, body)
	}})
}

// Get reads the status of a user-level coding agent sign-in
// (getUserAgentLogin).
func (s *UserAgentLoginsService) Get(ctx context.Context, loginID string, opts ...RequestOption) (*ProjectAgentLogin, error) {
	if err := pathIDs("loginID", loginID); err != nil {
		return nil, err
	}
	return callJSON[ProjectAgentLogin](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetUserAgentLoginRequest(server, loginID)
	}})
}

// Cancel cancels a pending user-level coding agent sign-in
// (cancelUserAgentLogin).
func (s *UserAgentLoginsService) Cancel(ctx context.Context, loginID string, opts ...RequestOption) (*ProjectAgentLogin, error) {
	if err := pathIDs("loginID", loginID); err != nil {
		return nil, err
	}
	return callJSON[ProjectAgentLogin](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewCancelUserAgentLoginRequest(server, loginID)
	}})
}

// SubmitCode submits a single-use code to complete a user-level Claude Code
// sign-in (submitUserAgentLoginCode).
func (s *UserAgentLoginsService) SubmitCode(ctx context.Context, loginID string, body SubmitProjectAgentLoginCodeRequest, opts ...RequestOption) (*ProjectAgentLogin, error) {
	if err := pathIDs("loginID", loginID); err != nil {
		return nil, err
	}
	return callJSON[ProjectAgentLogin](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewSubmitUserAgentLoginCodeRequest(server, loginID, body)
	}})
}
