package meadow

import (
	"context"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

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
