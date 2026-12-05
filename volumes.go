package meadow

import (
	"context"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// VolumesService creates, lists, reads and deletes volumes: named storage
// that outlives a sandbox. Mount one with Volumes in [SandboxCreate]. Get it
// from [Client].
//
// A new volume has no provider ("unbound"). The first create that mounts it
// binds it to one provider and one provider key, and from then on every
// create that mounts it runs only there, with no fallback to another
// provider. A read-only mount works on Modal only.
type VolumesService struct{ c *Client }

// Create makes a volume (createVolume). Its name is 1 to 64 characters and
// unique in the project among volumes that are not deleted; a name in use
// returns 409. It calls no provider. The call carries one Idempotency-Key
// across its retries, so a retry cannot make a second volume.
func (s *VolumesService) Create(ctx context.Context, body VolumeCreate, params *CreateVolumeParams, opts ...RequestOption) (*Volume, error) {
	var p CreateVolumeParams
	if params != nil {
		p = *params
	}
	p.IdempotencyKey = s.c.idempotencyKey(p.IdempotencyKey, opts)
	return callJSON[Volume](ctx, s.c, call{opts: opts, safe: p.IdempotencyKey != nil, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateVolumeRequest(server, &p, body)
	}})
}

// List returns the first page of the project's volumes, newest first
// (listVolumes).
func (s *VolumesService) List(ctx context.Context, params *ListVolumesParams, opts ...RequestOption) (*Page[Volume], error) {
	return getPage[Volume](ctx, s.c, params, opts, apigen.NewListVolumesRequest,
		func(p *ListVolumesParams, cursor *string) { p.Cursor = cursor })
}

// Get reads a volume (getVolume).
func (s *VolumesService) Get(ctx context.Context, volumeID string, opts ...RequestOption) (*Volume, error) {
	if err := pathIDs("volumeID", volumeID); err != nil {
		return nil, err
	}
	return callJSON[Volume](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetVolumeRequest(server, volumeID)
	}})
}

// Delete deletes a volume and its files at its provider (deleteVolume). It
// returns nil when the volume is gone, and the volume with Status
// "deleting" while the provider delete is under way: Meadow keeps trying
// in the background, so poll [VolumesService.Get] until it reads "deleted"
// or returns 404. A volume that a sandbox which has not ended still mounts
// (creating, running or paused) returns 409: delete the sandbox first.
func (s *VolumesService) Delete(ctx context.Context, volumeID string, opts ...RequestOption) (*Volume, error) {
	if err := pathIDs("volumeID", volumeID); err != nil {
		return nil, err
	}
	return callMaybeJSON[Volume](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteVolumeRequest(server, volumeID)
	}})
}

// Fork copies a ready Vercel volume into a new volume of the same project,
// provider and provider key, ready at once (forkVolume). Writes to either
// do not change the other. Vercel stores and bills the copy on your Vercel
// account, and it takes one of the project's 20 volume places. The call
// carries one Idempotency-Key across its retries, so a retry cannot make a
// second copy. It is behind the sandbox-volume-advanced and volumes-vercel
// feature flags, which may be off for the account: then it returns a
// [*FeatureDisabledError].
func (s *VolumesService) Fork(ctx context.Context, volumeID string, body VolumeFork, params *ForkVolumeParams, opts ...RequestOption) (*Volume, error) {
	if err := pathIDs("volumeID", volumeID); err != nil {
		return nil, err
	}
	var p ForkVolumeParams
	if params != nil {
		p = *params
	}
	p.IdempotencyKey = s.c.idempotencyKey(p.IdempotencyKey, opts)
	return callJSON[Volume](ctx, s.c, call{opts: opts, safe: p.IdempotencyKey != nil, build: func(server string) (*http.Request, error) {
		return apigen.NewForkVolumeRequest(server, volumeID, &p, body)
	}})
}
