package meadow

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// RecordingsService records the desktop of a sandbox. The provider writes
// each recording to a file inside the sandbox; Meadow keeps no copy and no
// record of it, and ending the sandbox deletes it. Only Daytona Linux
// sandboxes record. Get it from [Client], or use [Sandbox.Recordings],
// which takes no sandbox id.
//
// Every method is behind the desktop-recordings feature flag, which is off
// by default, so it may be off for the account: then the call returns a
// [*FeatureDisabledError]. Under zero data retention every method returns
// 422 zdr_recording_refused.
type RecordingsService struct{ c *Client }

// List returns the sandbox's recordings, running and finished
// (listDesktopRecordings).
func (s *RecordingsService) List(ctx context.Context, sandboxID string, opts ...RequestOption) ([]DesktopRecording, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	return callList[DesktopRecording](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewListDesktopRecordingsRequest(server, sandboxID)
	}})
}

// Start starts the display when it is not running, then starts a recording
// (startDesktopRecording). nil body starts one with no label. Stop it with
// [RecordingsService.Stop], then download it. It is sent once, so a retry
// never starts a second recording.
func (s *RecordingsService) Start(ctx context.Context, sandboxID string, body *DesktopRecordingStart, opts ...RequestOption) (*DesktopRecording, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	var b DesktopRecordingStart
	if body != nil {
		b = *body
	}
	return callJSON[DesktopRecording](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewStartDesktopRecordingRequest(server, sandboxID, b)
	}})
}

// Stop stops a recording and returns it (stopDesktopRecording). It is safe
// to send again.
func (s *RecordingsService) Stop(ctx context.Context, sandboxID, recordingID string, opts ...RequestOption) (*DesktopRecording, error) {
	if err := pathIDs("sandboxID", sandboxID, "recordingID", recordingID); err != nil {
		return nil, err
	}
	return callJSON[DesktopRecording](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewStopDesktopRecordingRequest(server, sandboxID, recordingID)
	}})
}

// Delete deletes a recording's file in the sandbox
// (deleteDesktopRecording). It is safe to send again.
func (s *RecordingsService) Delete(ctx context.Context, sandboxID, recordingID string, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID, "recordingID", recordingID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteDesktopRecordingRequest(server, sandboxID, recordingID)
	}}, nil)
}

// Download reads a stopped recording's MP4 video as a stream
// (downloadDesktopRecording). The caller closes the reader. It has the
// limits of [SandboxesService.DownloadFile]: the client's download limit,
// and a timeout on each wait for bytes rather than on the whole download.
func (s *RecordingsService) Download(ctx context.Context, sandboxID, recordingID string, opts ...RequestOption) (io.ReadCloser, error) {
	if err := pathIDs("sandboxID", sandboxID, "recordingID", recordingID); err != nil {
		return nil, err
	}
	resp, err := s.c.send(ctx, call{opts: opts, safe: true, idle: true, accept: "video/mp4", build: func(server string) (*http.Request, error) { //nolint:bodyclose // the caller closes the returned reader
		return apigen.NewDownloadDesktopRecordingRequest(server, sandboxID, recordingID)
	}})
	if err != nil {
		return nil, err
	}
	return newLimitedBody(resp.Body, s.c.maxDownloadBytes, "download"), nil
}

// SandboxRecordings is the desktop recordings of one sandbox. Read it from
// [Sandbox.Recordings].
type SandboxRecordings struct {
	service   *RecordingsService
	sandboxID string
}

// Format prints the sandbox id, never the client.
func (r SandboxRecordings) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprintf(f, "meadow.SandboxRecordings{SandboxID: %q}", r.sandboxID)
}

// List returns the recordings. See [RecordingsService.List].
func (r *SandboxRecordings) List(ctx context.Context, opts ...RequestOption) ([]DesktopRecording, error) {
	return r.service.List(ctx, r.sandboxID, opts...)
}

// Start starts a recording. See [RecordingsService.Start].
func (r *SandboxRecordings) Start(ctx context.Context, body *DesktopRecordingStart, opts ...RequestOption) (*DesktopRecording, error) {
	return r.service.Start(ctx, r.sandboxID, body, opts...)
}

// Stop stops a recording. See [RecordingsService.Stop].
func (r *SandboxRecordings) Stop(ctx context.Context, recordingID string, opts ...RequestOption) (*DesktopRecording, error) {
	return r.service.Stop(ctx, r.sandboxID, recordingID, opts...)
}

// Delete deletes a recording. See [RecordingsService.Delete].
func (r *SandboxRecordings) Delete(ctx context.Context, recordingID string, opts ...RequestOption) error {
	return r.service.Delete(ctx, r.sandboxID, recordingID, opts...)
}

// Download reads a recording as a stream. See [RecordingsService.Download].
func (r *SandboxRecordings) Download(ctx context.Context, recordingID string, opts ...RequestOption) (io.ReadCloser, error) {
	return r.service.Download(ctx, r.sandboxID, recordingID, opts...)
}
