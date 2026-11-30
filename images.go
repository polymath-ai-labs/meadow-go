package meadow

import (
	"bytes"
	"context"
	"net/http"
	"time"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

const defaultImageWaitTimeout = 600

// buildContextTimeout is the deadline of an upload of a build context when
// the client has no WithTimeout.
const buildContextTimeout = 10 * time.Minute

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
	var p CreateImageParams
	if params != nil {
		p = *params
	}
	p.IdempotencyKey = s.c.idempotencyKey(p.IdempotencyKey, opts)
	timeout := waitTimeout(p.Wait, p.WaitTimeoutSeconds, defaultImageWaitTimeout)
	return callJSON[Image](ctx, s.c, call{opts: opts, timeout: timeout, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateImageRequest(server, &p, body)
	}})
}

// Get reads an image (getImage).
func (s *ImagesService) Get(ctx context.Context, imageID string, opts ...RequestOption) (*Image, error) {
	if err := pathIDs("imageID", imageID); err != nil {
		return nil, err
	}
	return callJSON[Image](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetImageRequest(server, imageID)
	}})
}

// List returns the first page of images (listImages).
func (s *ImagesService) List(ctx context.Context, params *ListImagesParams, opts ...RequestOption) (*Page[Image], error) {
	return getPage[Image](ctx, s.c, params, opts, apigen.NewListImagesRequest,
		func(p *ListImagesParams, cursor *string) { p.Cursor = cursor })
}

// Delete deletes an image (deleteImage). It returns nil when the image is
// gone, and the image while vendor copies are still being removed.
func (s *ImagesService) Delete(ctx context.Context, imageID string, opts ...RequestOption) (*Image, error) {
	if err := pathIDs("imageID", imageID); err != nil {
		return nil, err
	}
	return callMaybeJSON[Image](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteImageRequest(server, imageID)
	}})
}

// CreateBuildContext uploads a gzipped tar of the files a Dockerfile copies
// (createBuildContext). Pass the returned id as BuildContextID to
// [ImagesService.Create]. Its deadline is 10 minutes, unless [WithTimeout]
// or [WithRequestTimeout] sets one.
func (s *ImagesService) CreateBuildContext(ctx context.Context, tarGzip []byte, opts ...RequestOption) (*BuildContext, error) {
	return callJSON[BuildContext](ctx, s.c, call{opts: opts, safe: true, ownDefault: buildContextTimeout, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateBuildContextRequestWithBody(server, "application/gzip", bytes.NewReader(tarGzip))
	}})
}
