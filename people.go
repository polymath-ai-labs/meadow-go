package meadow

import (
	"context"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// MembersService holds the operations on the people of the account. Get it
// from [Client]. Every method needs a session token ([WithSessionToken]): an
// API key gets 403 scope_missing, because no key manages people.
type MembersService struct{ c *Client }

// List returns every person in the account with their role, newest last
// (listMembers). Needs a session token ([WithSessionToken]): an API key gets
// 403 scope_missing.
func (s *MembersService) List(ctx context.Context, opts ...RequestOption) ([]Member, error) {
	return callList[Member](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewListMembersRequest})
}

// Update sets the role of a person (updateMember). A lower role revokes the
// keys the person minted that the new role could not mint. The last owner
// cannot get a lower role: 409 last_owner. Only an owner can call it. Needs a
// session token ([WithSessionToken]): an API key gets 403 scope_missing.
func (s *MembersService) Update(ctx context.Context, userID string, body MemberUpdate, opts ...RequestOption) (*Member, error) {
	if err := pathIDs("userID", userID); err != nil {
		return nil, err
	}
	return callJSON[Member](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewUpdateMemberRequest(server, userID, body)
	}})
}

// Remove removes a person from the account and revokes every key they
// minted (removeMember). An owner can remove anyone; a person can remove
// themselves, which is how they leave. The last owner cannot leave: 409
// last_owner. Needs a session token ([WithSessionToken]): an API key gets 403
// scope_missing.
func (s *MembersService) Remove(ctx context.Context, userID string, opts ...RequestOption) error {
	if err := pathIDs("userID", userID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewRemoveMemberRequest(server, userID)
	}}, nil)
}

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
// lasts 7 days and is used once. Meadow sends no email itself. A second open
// invite to the same address is 409 invite_exists. Only an owner can call it.
// It is sent once on a 5xx or a lost connection: list the invites before you
// invite again. Needs a session token ([WithSessionToken]): an API key gets
// 403 scope_missing.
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

// MeService holds the operations on the signed-in person. Get it from
// [Client]. Every method needs a session token ([WithSessionToken]): an API
// key gets 403 scope_missing.
type MeService struct{ c *Client }

// Get returns the signed-in person, their memberships and the invites they
// can accept (getMe). It answers a person who belongs to no account yet too.
// Needs a session token ([WithSessionToken]): an API key gets 403
// scope_missing.
func (s *MeService) Get(ctx context.Context, opts ...RequestOption) (*Me, error) {
	return callJSON[Me](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewGetMeRequest})
}

// GetPreferences returns the signed-in person's saved dashboard layout
// (getMyPreferences). Needs a session token ([WithSessionToken]): an API key
// gets 403 scope_missing.
func (s *MeService) GetPreferences(ctx context.Context, opts ...RequestOption) (*UserPreferences, error) {
	return callJSON[UserPreferences](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewGetMyPreferencesRequest})
}

// PutPreferences replaces the signed-in person's whole preferences document
// (putMyPreferences). Needs a session token ([WithSessionToken]): an API key
// gets 403 scope_missing.
func (s *MeService) PutPreferences(ctx context.Context, body UserPreferencesWrite, opts ...RequestOption) (*UserPreferences, error) {
	return callJSON[UserPreferences](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewPutMyPreferencesRequest(server, body)
	}})
}

// AccessRequestsService asks for access to Meadow's private beta. Get it
// from [Client].
type AccessRequestsService struct{ c *Client }

// Create asks for access to the private beta (createAccessRequest). Every
// valid request gets the same answer, whether the address is new or not. It
// grants nothing and sends no email. It is sent once on a 5xx or a lost
// connection. Needs no key; the client sends none on this call.
func (s *AccessRequestsService) Create(ctx context.Context, body AccessRequestCreate, opts ...RequestOption) (*AccessRequestReceived, error) {
	return callJSON[AccessRequestReceived](ctx, s.c, call{opts: opts, public: true, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateAccessRequestRequest(server, body)
	}})
}
