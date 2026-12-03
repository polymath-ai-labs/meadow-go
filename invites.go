package meadow

import (
	"context"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// InvitesService holds the invite operations. Get it from [Client]. Every
// method but [InvitesService.GetLink] needs a session token
// ([WithSessionToken]): an API key gets 403 scope_missing.
type InvitesService struct{ c *Client }

// List returns the open invites of the account, oldest first (listInvites).
// Needs a session token ([WithSessionToken]): an API key gets 403
// scope_missing.
func (s *InvitesService) List(ctx context.Context, opts ...RequestOption) ([]Invite, error) {
	return callList[Invite](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewListInvitesRequest})
}

// Create invites an email address with a role (createInvite). The invite
// lasts 7 days and is used once. Meadow emails it after it is saved, and
// EmailStatus says what happened; the email never makes the call fail. A
// second open invite to the same address is 409 invite_exists. Only an
// owner can call it. It is sent once on a 5xx or a lost connection: list the
// invites before you invite again. Needs a session token
// ([WithSessionToken]): an API key gets 403 scope_missing.
func (s *InvitesService) Create(ctx context.Context, body InviteCreate, opts ...RequestOption) (*Invite, error) {
	return callJSON[Invite](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateInviteRequest(server, body)
	}})
}

// Revoke revokes an open invite, so nobody can accept it (revokeInvite).
// Only an owner can call it. Needs a session token ([WithSessionToken]): an
// API key gets 403 scope_missing.
func (s *InvitesService) Revoke(ctx context.Context, inviteID string, opts ...RequestOption) error {
	if err := pathIDs("inviteID", inviteID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewRevokeInviteRequest(server, inviteID)
	}}, nil)
}

// Resend emails an open invite to its address again and returns the invite
// with the new EmailStatus (resendInvite). The link and the expiry stay the
// same. An invite may be emailed again 3 times, 10 minutes apart; past that
// the call returns 429 invite_email_rate_limited. While an email is pending
// it returns 409 invite_email_pending. It is sent once on a 5xx or a lost
// connection: list the invites before you resend again. Only an owner can
// call it. Needs a session token ([WithSessionToken]): an API key gets 403
// scope_missing.
func (s *InvitesService) Resend(ctx context.Context, inviteID string, opts ...RequestOption) (*Invite, error) {
	if err := pathIDs("inviteID", inviteID); err != nil {
		return nil, err
	}
	return callJSON[Invite](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewResendInviteRequest(server, inviteID)
	}})
}

// Accept joins the signed-in person to the invite's account with its role,
// and returns the membership (acceptInvite). The session's email must be the
// invited one, and verified. It is sent once on a 5xx or a lost connection:
// read [MeService.Get] before you accept again. Needs a session token
// ([WithSessionToken]): an API key gets 403 scope_missing.
func (s *InvitesService) Accept(ctx context.Context, inviteID string, opts ...RequestOption) (*Membership, error) {
	if err := pathIDs("inviteID", inviteID); err != nil {
		return nil, err
	}
	return callJSON[Membership](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewAcceptInviteRequest(server, inviteID)
	}})
}

// GetLink reads an open invite from the token in its link, before the person
// signs in: the account's name, the role, the address with most of it hidden,
// and when it expires (getInviteLink). An unknown, used, revoked or expired
// token gets 404 invite_not_found. Needs no key; the client sends none on
// this call.
func (s *InvitesService) GetLink(ctx context.Context, token string, opts ...RequestOption) (*InviteLink, error) {
	if err := pathIDs("token", token); err != nil {
		return nil, err
	}
	return callJSON[InviteLink](ctx, s.c, call{opts: opts, safe: true, public: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetInviteLinkRequest(server, token)
	}})
}
