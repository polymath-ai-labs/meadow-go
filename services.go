package meadow

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

const defaultImageWaitTimeout = 600

// ImagesService holds the image and build context operations. Get it from
// [Client].
type ImagesService struct{ c *Client }

// Create creates an image from a Dockerfile and starts its builds
// (createImage). Pass params with Wait set to hold the call until every build
// is ready or failed. It is sent once on a 5xx, a timeout or a lost
// connection, because the server does not save a failed create for replay
// and a repeat could start a second build: list the images before you
// create it again. A 429 is retried, with one Idempotency-Key.
func (s *ImagesService) Create(ctx context.Context, body ImageCreate, params *CreateImageParams, opts ...RequestOption) (*Image, error) {
	p := CreateImageParams{}
	if params != nil {
		p = *params
	}
	p.IdempotencyKey = s.c.idempotencyKey(p.IdempotencyKey, opts)
	timeout := time.Duration(0)
	if p.Wait != nil && *p.Wait {
		wait := defaultImageWaitTimeout
		if p.WaitTimeoutSeconds != nil {
			wait = *p.WaitTimeoutSeconds
		}
		timeout = time.Duration(wait)*time.Second + waitMargin
	}
	var out Image
	err := s.c.doJSON(ctx, call{opts: opts, timeout: timeout, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateImageRequest(server, &p, body)
	}}, &out)
	return result(&out, err)
}

// Get reads an image (getImage).
func (s *ImagesService) Get(ctx context.Context, imageID string, opts ...RequestOption) (*Image, error) {
	if err := pathIDs("imageID", imageID); err != nil {
		return nil, err
	}
	var out Image
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetImageRequest(server, imageID)
	}}, &out)
	return result(&out, err)
}

// List returns the first page of images (listImages).
func (s *ImagesService) List(ctx context.Context, params *ListImagesParams, opts ...RequestOption) (*Page[Image], error) {
	p := ListImagesParams{}
	if params != nil {
		p = *params
	}
	page := &Page[Image]{}
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewListImagesRequest(server, &p)
	}}, page)
	if err != nil {
		return nil, err
	}
	page.fetch = func(ctx context.Context, cursor string) (*Page[Image], error) {
		next := p
		next.Cursor = &cursor
		return s.List(ctx, &next, opts...)
	}
	return page, nil
}

// Delete deletes an image (deleteImage). It returns nil when the image is
// gone, and the image while vendor copies are still being removed.
func (s *ImagesService) Delete(ctx context.Context, imageID string, opts ...RequestOption) (*Image, error) {
	if err := pathIDs("imageID", imageID); err != nil {
		return nil, err
	}
	resp, err := s.c.send(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) { //nolint:bodyclose // readJSON closes the body
		return apigen.NewDeleteImageRequest(server, imageID)
	}})
	if err != nil {
		return nil, err
	}
	var out Image
	decoded, err := s.c.readJSON(resp, &out)
	if err != nil || !decoded {
		return nil, err
	}
	return &out, nil
}

// CreateBuildContext uploads a gzipped tar of the files a Dockerfile copies
// (createBuildContext). Pass the returned id as BuildContextID to
// [ImagesService.Create].
func (s *ImagesService) CreateBuildContext(ctx context.Context, tarGzip []byte, opts ...RequestOption) (*BuildContext, error) {
	var out BuildContext
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, timeout: 10 * time.Minute, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateBuildContextRequestWithBody(server, "application/gzip", bytes.NewReader(tarGzip))
	}}, &out)
	return result(&out, err)
}

// ProjectsService holds the project operations. Get it from [Client].
type ProjectsService struct{ c *Client }

// Create creates a project (createProject). It is sent once on a 5xx or a
// lost connection: list the projects before you create it again.
func (s *ProjectsService) Create(ctx context.Context, body ProjectCreate, opts ...RequestOption) (*Project, error) {
	params := &CreateProjectParams{IdempotencyKey: s.c.idempotencyKey(nil, opts)}
	var out Project
	err := s.c.doJSON(ctx, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateProjectRequest(server, params, body)
	}}, &out)
	return result(&out, err)
}

// Get reads a project (getProject).
func (s *ProjectsService) Get(ctx context.Context, projectID string, opts ...RequestOption) (*Project, error) {
	if err := pathIDs("projectID", projectID); err != nil {
		return nil, err
	}
	var out Project
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetProjectRequest(server, projectID)
	}}, &out)
	return result(&out, err)
}

// List returns every project of the account (listProjects).
func (s *ProjectsService) List(ctx context.Context, opts ...RequestOption) ([]Project, error) {
	var out listEnvelope[Project]
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: apigen.NewListProjectsRequest}, &out)
	return out.Data, err
}

// Update changes the fields of a project that body sets (updateProject). With
// RotateWebhookSecret set it is sent once on a 5xx, a timeout or a lost
// connection, as a repeat would rotate the secret again.
func (s *ProjectsService) Update(ctx context.Context, projectID string, body ProjectUpdate, opts ...RequestOption) (*Project, error) {
	if err := pathIDs("projectID", projectID); err != nil {
		return nil, err
	}
	rotates := body.RotateWebhookSecret != nil && *body.RotateWebhookSecret
	var out Project
	err := s.c.doJSON(ctx, call{opts: opts, safe: !rotates, build: func(server string) (*http.Request, error) {
		return apigen.NewUpdateProjectRequest(server, projectID, body)
	}}, &out)
	return result(&out, err)
}

// Delete deletes a project (deleteProject).
func (s *ProjectsService) Delete(ctx context.Context, projectID string, opts ...RequestOption) error {
	if err := pathIDs("projectID", projectID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteProjectRequest(server, projectID)
	}}, nil)
}

// ListMembers returns the people added to a project, oldest first
// (listProjectMembers). On a restricted project they are the members and
// viewers who can see it. Needs the admin scope, or an owner or admin.
func (s *ProjectsService) ListMembers(ctx context.Context, projectID string, opts ...RequestOption) ([]ProjectMember, error) {
	if err := pathIDs("projectID", projectID); err != nil {
		return nil, err
	}
	var out listEnvelope[ProjectMember]
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewListProjectMembersRequest(server, projectID)
	}}, &out)
	return out.Data, err
}

// AddMember adds a person of the account to a project, so they see it while
// it is restricted (addProjectMember). Adding a person who is already there
// returns their row and changes nothing. A user id that is not a person in
// the account gets 404 member_not_found. Needs the admin scope, or an owner
// or admin.
func (s *ProjectsService) AddMember(ctx context.Context, projectID, userID string, opts ...RequestOption) (*ProjectMember, error) {
	if err := pathIDs("projectID", projectID, "userID", userID); err != nil {
		return nil, err
	}
	var out ProjectMember
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewAddProjectMemberRequest(server, projectID, userID)
	}}, &out)
	return result(&out, err)
}

// RemoveMember removes a person from a project, and revokes the keys they
// minted in it as a member or viewer (removeProjectMember). A person who was
// not added gets 404 member_not_found. Needs the admin scope, or an owner or
// admin.
func (s *ProjectsService) RemoveMember(ctx context.Context, projectID, userID string, opts ...RequestOption) error {
	if err := pathIDs("projectID", projectID, "userID", userID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewRemoveProjectMemberRequest(server, projectID, userID)
	}}, nil)
}

// KeysService holds the API key operations. Get it from [Client].
type KeysService struct{ c *Client }

// CreatedKey is a key as [KeysService.Create] returns it: the key and its
// secret, which is shown once.
type CreatedKey struct {
	Key
	// Secret is the key itself, starting with mdw_. Store it now: it is not
	// returned again.
	Secret *string `json:"secret,omitempty"`
}

// Format prints the key with its secret as [redacted]. encoding/json still
// writes the secret.
func (k CreatedKey) Format(f fmt.State, _ rune) {
	type plain CreatedKey
	apigen.FormatRedacted(f, "meadow.CreatedKey", plain(k), "secret")
}

// String prints the key with its secret as [redacted].
func (k CreatedKey) String() string { return fmt.Sprint(k) }

// GoString prints the key with its secret as [redacted].
func (k CreatedKey) GoString() string { return fmt.Sprint(k) }

// Create mints a key (createKey). It is sent once on a 5xx or a lost
// connection: list the keys before you mint again.
func (s *KeysService) Create(ctx context.Context, body KeyCreate, opts ...RequestOption) (*CreatedKey, error) {
	params := &CreateKeyParams{IdempotencyKey: s.c.idempotencyKey(nil, opts)}
	var out CreatedKey
	err := s.c.doJSON(ctx, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateKeyRequest(server, params, body)
	}}, &out)
	return result(&out, err)
}

// Get reads a key (getKey).
func (s *KeysService) Get(ctx context.Context, keyID string, opts ...RequestOption) (*Key, error) {
	if err := pathIDs("keyID", keyID); err != nil {
		return nil, err
	}
	var out Key
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetKeyRequest(server, keyID)
	}}, &out)
	return result(&out, err)
}

// GetCurrent reads the key the client calls with (getCurrentKey).
func (s *KeysService) GetCurrent(ctx context.Context, opts ...RequestOption) (*Key, error) {
	var out Key
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: apigen.NewGetCurrentKeyRequest}, &out)
	return result(&out, err)
}

// List returns the first page of keys (listKeys).
func (s *KeysService) List(ctx context.Context, params *ListKeysParams, opts ...RequestOption) (*Page[Key], error) {
	p := ListKeysParams{}
	if params != nil {
		p = *params
	}
	page := &Page[Key]{}
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewListKeysRequest(server, &p)
	}}, page)
	if err != nil {
		return nil, err
	}
	page.fetch = func(ctx context.Context, cursor string) (*Page[Key], error) {
		next := p
		next.Cursor = &cursor
		return s.List(ctx, &next, opts...)
	}
	return page, nil
}

// Update changes the fields of a key that body sets (updateKey).
func (s *KeysService) Update(ctx context.Context, keyID string, body KeyUpdate, opts ...RequestOption) (*Key, error) {
	if err := pathIDs("keyID", keyID); err != nil {
		return nil, err
	}
	var out Key
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewUpdateKeyRequest(server, keyID, body)
	}}, &out)
	return result(&out, err)
}

// Revoke revokes a key (revokeKey).
func (s *KeysService) Revoke(ctx context.Context, keyID string, opts ...RequestOption) error {
	if err := pathIDs("keyID", keyID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewRevokeKeyRequest(server, keyID)
	}}, nil)
}

// ProviderKeysService holds the vendor credential operations. Get it from
// [Client].
type ProviderKeysService struct{ c *Client }

// List returns the stored vendor credentials, without their secrets
// (listProviderKeys).
func (s *ProviderKeysService) List(ctx context.Context, opts ...RequestOption) ([]ProviderKey, error) {
	var out listEnvelope[ProviderKey]
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: apigen.NewListProviderKeysRequest}, &out)
	return out.Data, err
}

// Put stores the credential of a vendor, replacing any stored one
// (putProviderKey). Meadow checks it with the vendor before it saves it.
func (s *ProviderKeysService) Put(ctx context.Context, provider ProviderSlug, body ProviderKeyWrite, opts ...RequestOption) (*ProviderKey, error) {
	if err := pathIDs("string(provider", string(provider)); err != nil {
		return nil, err
	}
	var out ProviderKey
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewPutProviderKeyRequest(server, provider, body)
	}}, &out)
	return result(&out, err)
}

// Delete removes the stored credential of a vendor (deleteProviderKey).
func (s *ProviderKeysService) Delete(ctx context.Context, provider ProviderSlug, opts ...RequestOption) error {
	if err := pathIDs("string(provider", string(provider)); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteProviderKeyRequest(server, provider)
	}}, nil)
}

// Verify checks the stored credential of a vendor again, as Put does, so you
// need not send it again (verifyProviderKey). When the vendor accepts it,
// VerifiedAt is set to now. When it refuses it, the call returns 400
// provider_credentials_rejected and the stored credential is left as it was.
// A provider with no stored credential gets 404. Needs the admin scope, or an
// owner or admin.
func (s *ProviderKeysService) Verify(ctx context.Context, provider ProviderSlug, opts ...RequestOption) (*ProviderKey, error) {
	if err := pathIDs("string(provider", string(provider)); err != nil {
		return nil, err
	}
	var out ProviderKey
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewVerifyProviderKeyRequest(server, provider)
	}}, &out)
	return result(&out, err)
}

// UsageService holds the usage operations. Get it from [Client].
type UsageService struct{ c *Client }

// Get returns usage and cost over a time range (getUsage).
func (s *UsageService) Get(ctx context.Context, params *GetUsageParams, opts ...RequestOption) (*UsageReport, error) {
	p := GetUsageParams{}
	if params != nil {
		p = *params
	}
	var out UsageReport
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetUsageRequest(server, &p)
	}}, &out)
	return result(&out, err)
}

// ListRequests returns the first page of usage records, one per model call
// (listUsageRequests).
func (s *UsageService) ListRequests(ctx context.Context, params *ListUsageRequestsParams, opts ...RequestOption) (*Page[UsageRequest], error) {
	p := ListUsageRequestsParams{}
	if params != nil {
		p = *params
	}
	page := &Page[UsageRequest]{}
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewListUsageRequestsRequest(server, &p)
	}}, page)
	if err != nil {
		return nil, err
	}
	page.fetch = func(ctx context.Context, cursor string) (*Page[UsageRequest], error) {
		next := p
		next.Cursor = &cursor
		return s.ListRequests(ctx, &next, opts...)
	}
	return page, nil
}

// GetPricing returns the list prices Meadow holds, for models per million
// tokens and for sandboxes per hour, as decimal strings in US dollars
// (getPricing). They are list prices, not a bill. Needs no key; the client
// sends none on this call.
func (s *UsageService) GetPricing(ctx context.Context, opts ...RequestOption) (*PricingTable, error) {
	var out PricingTable
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, public: true, build: apigen.NewGetPricingRequest}, &out)
	return result(&out, err)
}

// GetRetention returns how many days Meadow keeps usage records and audit
// log entries (getRetention). A nil field means kept with no limit.
func (s *UsageService) GetRetention(ctx context.Context, opts ...RequestOption) (*Retention, error) {
	var out Retention
	err := s.c.doJSON(ctx, call{opts: opts, safe: true, build: apigen.NewGetRetentionRequest}, &out)
	return result(&out, err)
}

func result[T any](out *T, err error) (*T, error) {
	if err != nil {
		return nil, err
	}
	return out, nil
}

// The services print their name only, never the client they hold.

// Format prints "meadow.SandboxesService".
func (SandboxesService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.SandboxesService") }

// Format prints "meadow.ImagesService".
func (ImagesService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.ImagesService") }

// Format prints "meadow.ProjectsService".
func (ProjectsService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.ProjectsService") }

// Format prints "meadow.KeysService".
func (KeysService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.KeysService") }

// Format prints "meadow.ProviderKeysService".
func (ProviderKeysService) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprint(f, "meadow.ProviderKeysService")
}

// Format prints "meadow.UsageService".
func (UsageService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.UsageService") }

// Format prints "meadow.BudgetsService".
func (BudgetsService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.BudgetsService") }

// Format prints "meadow.AuditLogsService".
func (AuditLogsService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.AuditLogsService") }

// Format prints "meadow.MembersService".
func (MembersService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.MembersService") }

// Format prints "meadow.InvitesService".
func (InvitesService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.InvitesService") }

// Format prints "meadow.MeService".
func (MeService) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, "meadow.MeService") }

// Format prints "meadow.AccessRequestsService".
func (AccessRequestsService) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprint(f, "meadow.AccessRequestsService")
}
