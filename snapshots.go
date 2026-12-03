package meadow

import (
	"context"
	"net/http"
	"time"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

const (
	defaultSnapshotPollWait = 10 * time.Minute
	snapshotPollInterval    = 2 * time.Second
)

// The snapshot statuses the API documents. Snapshot.Status is a plain
// string, so a status added later reads as itself.
const (
	snapshotCreating = "creating"
	snapshotReady    = "ready"
	snapshotFailed   = "failed"
	snapshotDeleting = "deleting"
	snapshotDeleted  = "deleted"
	snapshotExpired  = "expired"
)

// SnapshotsService lists, reads and deletes snapshots. Take one with
// [SandboxesService.Snapshot]. Get it from [Client].
type SnapshotsService struct{ c *Client }

// List returns the first page of the project's snapshots, newest first
// (listSnapshots). Set SandboxID in params to list the snapshots of one
// sandbox.
func (s *SnapshotsService) List(ctx context.Context, params *ListSnapshotsParams, opts ...RequestOption) (*Page[Snapshot], error) {
	return getPage[Snapshot](ctx, s.c, params, opts, apigen.NewListSnapshotsRequest,
		func(p *ListSnapshotsParams, cursor *string) { p.Cursor = cursor })
}

// Get reads a snapshot (getSnapshot). An unknown, expired or deleted
// snapshot returns 404.
func (s *SnapshotsService) Get(ctx context.Context, snapshotID string, opts ...RequestOption) (*Snapshot, error) {
	if err := pathIDs("snapshotID", snapshotID); err != nil {
		return nil, err
	}
	return callJSON[Snapshot](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetSnapshotRequest(server, snapshotID)
	}})
}

// Delete deletes a snapshot at its provider (deleteSnapshot). Sandboxes
// started from it keep running. It returns nil when the provider copy is
// gone, and the snapshot otherwise: with Status "deleting" while the
// provider delete is under way, or with VendorCopiesMayRemain naming the
// provider when a copy may remain there until its ExpiresAt.
func (s *SnapshotsService) Delete(ctx context.Context, snapshotID string, opts ...RequestOption) (*Snapshot, error) {
	if err := pathIDs("snapshotID", snapshotID); err != nil {
		return nil, err
	}
	return callMaybeJSON[Snapshot](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteSnapshotRequest(server, snapshotID)
	}})
}

// WaitReadyParams sets how long [SnapshotsService.WaitReady] waits. The
// zero value, or nil, waits 10 minutes and polls every 2 seconds.
type WaitReadyParams struct {
	// Timeout is the most time the whole wait takes, 10 minutes when 0. A
	// deadline on ctx ends the wait sooner.
	Timeout time.Duration
	// Interval is the pause between two reads, 2 seconds when 0.
	Interval time.Duration
}

// WaitReady polls the snapshot until it is ready, and returns it. It
// returns an error when the snapshot fails, with the provider's error, or
// ends as deleting, deleted or expired, or when params.Timeout passes
// first. A status this SDK does not know counts as not ready yet, so the
// wait goes on. The snapshot is returned with the error when the API sent
// one.
func (s *SnapshotsService) WaitReady(ctx context.Context, snapshotID string, params *WaitReadyParams, opts ...RequestOption) (*Snapshot, error) {
	if err := pathIDs("snapshotID", snapshotID); err != nil {
		return nil, err
	}
	timeout, interval := defaultSnapshotPollWait, snapshotPollInterval
	if params != nil {
		if params.Timeout > 0 {
			timeout = params.Timeout
		}
		if params.Interval > 0 {
			interval = params.Interval
		}
	}
	var last *Snapshot
	var statusErr error
	err := poll(ctx, timeout, interval, snapshotWaitEnded, func(wctx context.Context) (bool, error) {
		snap, err := s.Get(wctx, snapshotID, opts...)
		if err != nil {
			return false, err
		}
		last = snap
		switch snap.Status {
		case snapshotReady:
			return true, nil
		case snapshotFailed, snapshotDeleting, snapshotDeleted, snapshotExpired:
			statusErr = snapshotEnded(snap.Status, snap.Error, s.c.secrets(nil))
			return false, statusErr
		default:
			// creating, or a status added after this SDK: not ready yet.
			return false, nil
		}
	})
	if err != nil {
		if statusErr != nil && err == statusErr { //nolint:errorlint // the same value check returned
			return last, err
		}
		return nil, err
	}
	return last, nil
}
