package meadow

import (
	"context"
	"fmt"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// AccessibilityService reads a sandbox's desktop through its accessibility
// tree, finds nodes in it and acts on them: AT-SPI on Daytona Linux and the
// Accessibility API on Daytona macOS. E2B returns 400 unsupported. Get it
// from [Client], or use [Sandbox.Accessibility], which takes no sandbox id.
//
// Every method is behind the desktop-extras feature flag, which is off by
// default, so it may be off for the account: then the call returns a
// [*FeatureDisabledError].
type AccessibilityService struct{ c *Client }

// GetTree returns the accessibility tree of the desktop
// (getDesktopA11yTree). nil params read the whole desktop; params.Scope,
// Pid and MaxDepth narrow it.
func (s *AccessibilityService) GetTree(ctx context.Context, sandboxID string, params *GetDesktopA11YTreeParams, opts ...RequestOption) (*DesktopA11YTree, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	var p GetDesktopA11YTreeParams
	if params != nil {
		p = *params
	}
	return callJSON[DesktopA11YTree](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetDesktopA11YTreeRequest(server, sandboxID, &p)
	}})
}

// FindNodes returns the nodes that match the role, name and state filters
// of body (findDesktopA11yNodes). It is safe to send again.
func (s *AccessibilityService) FindNodes(ctx context.Context, sandboxID string, body DesktopA11YFindRequest, opts ...RequestOption) (*DesktopA11YFindResult, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	return callJSON[DesktopA11YFindResult](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewFindDesktopA11YNodesRequest(server, sandboxID, body)
	}})
}

// RunAction focuses, invokes or sets the value of the node body.ID, an id
// from GetTree or FindNodes (runDesktopA11yAction). It is sent once, so a
// retry never acts twice.
func (s *AccessibilityService) RunAction(ctx context.Context, sandboxID string, body DesktopA11YActionRequest, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewRunDesktopA11YActionRequest(server, sandboxID, body)
	}}, nil)
}

// SandboxAccessibility is the accessibility tree of one sandbox's desktop.
// Read it from [Sandbox.Accessibility].
type SandboxAccessibility struct {
	service   *AccessibilityService
	sandboxID string
}

// Format prints the sandbox id, never the client.
func (a SandboxAccessibility) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprintf(f, "meadow.SandboxAccessibility{SandboxID: %q}", a.sandboxID)
}

// GetTree returns the accessibility tree. See
// [AccessibilityService.GetTree].
func (a *SandboxAccessibility) GetTree(ctx context.Context, params *GetDesktopA11YTreeParams, opts ...RequestOption) (*DesktopA11YTree, error) {
	return a.service.GetTree(ctx, a.sandboxID, params, opts...)
}

// FindNodes returns the nodes that match. See
// [AccessibilityService.FindNodes].
func (a *SandboxAccessibility) FindNodes(ctx context.Context, body DesktopA11YFindRequest, opts ...RequestOption) (*DesktopA11YFindResult, error) {
	return a.service.FindNodes(ctx, a.sandboxID, body, opts...)
}

// RunAction acts on one node. See [AccessibilityService.RunAction].
func (a *SandboxAccessibility) RunAction(ctx context.Context, body DesktopA11YActionRequest, opts ...RequestOption) error {
	return a.service.RunAction(ctx, a.sandboxID, body, opts...)
}
