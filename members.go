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
