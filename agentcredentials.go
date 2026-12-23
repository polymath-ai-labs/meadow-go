package meadow

import (
	"context"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// AgentCredentialsService stores your user-level coding agent sign-ins, such
// as Codex, Claude Code, and Antigravity, that a machine create can start
// signed in (Agent in [MachineCreate]). Meadow keeps each sign-in encrypted
// and never returns it. Get it from [Client].
type AgentCredentialsService struct{ c *Client }

// List returns your stored sign-ins, sorted by agent and then name, without
// the sign-ins themselves (listAgentCredentials). Last4 shows the last four
// characters of each.
func (s *AgentCredentialsService) List(ctx context.Context, opts ...RequestOption) ([]AgentCredential, error) {
	return callList[AgentCredential](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewListAgentCredentialsRequest})
}

// Put stores the sign-in for agent, in place of any earlier one with the
// same name. An empty name acts on the sign-in named "default"
// (putAgentCredential); any other name stores a named sign-in
// (putNamedAgentCredential). For codex, credential is the auth.json that
// codex login writes; for claude-code, the token that claude setup-token
// prints. Machines that already started keep the copy they were given.
func (s *AgentCredentialsService) Put(ctx context.Context, agent Agent, name, credential string, opts ...RequestOption) (*AgentCredential, error) {
	if err := pathIDs(agentPath(agent, name)...); err != nil {
		return nil, err
	}
	body := AgentCredentialPut{Credential: &credential}
	return callJSON[AgentCredential](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		if name == "" {
			return apigen.NewPutAgentCredentialRequest(server, agent, body)
		}
		return apigen.NewPutNamedAgentCredentialRequest(server, agent, name, body)
	}})
}

// Delete removes the stored sign-in for agent. An empty name acts on the
// sign-in named "default" (deleteAgentCredential); any other name removes
// that named sign-in (deleteNamedAgentCredential).
func (s *AgentCredentialsService) Delete(ctx context.Context, agent Agent, name string, opts ...RequestOption) error {
	if err := pathIDs(agentPath(agent, name)...); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		if name == "" {
			return apigen.NewDeleteAgentCredentialRequest(server, agent)
		}
		return apigen.NewDeleteNamedAgentCredentialRequest(server, agent, name)
	}}, nil)
}

// agentPath is the pairs pathIDs checks for an agent sign-in: the agent,
// and the name when there is one.
func agentPath(agent Agent, name string) []string {
	pairs := []string{"agent", string(agent)}
	if name != "" {
		pairs = append(pairs, "name", name)
	}
	return pairs
}

// Rename renames one of your stored sign-ins in place
// (renameAgentCredential). It is sent once on a 5xx or a lost connection.
func (s *AgentCredentialsService) Rename(ctx context.Context, agent Agent, name string, body AgentCredentialPatch, opts ...RequestOption) (*AgentCredential, error) {
	if err := pathIDs("agent", string(agent), "name", name); err != nil {
		return nil, err
	}
	return callJSON[AgentCredential](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewRenameAgentCredentialRequest(server, agent, name, body)
	}})
}

// Verify checks a stored sign-in (verifyAgentCredential).
func (s *AgentCredentialsService) Verify(ctx context.Context, credentialID string, body AgentCredentialVerifyRequest, opts ...RequestOption) (*AgentCredentialVerification, error) {
	if err := pathIDs("credentialID", credentialID); err != nil {
		return nil, err
	}
	return callJSON[AgentCredentialVerification](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewVerifyAgentCredentialRequest(server, credentialID, body)
	}})
}
