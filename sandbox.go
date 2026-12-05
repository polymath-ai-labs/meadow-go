package meadow

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const closeTimeout = 60 * time.Second

// Sandbox is a sandbox and the operations on it. It embeds the API object,
// so sandbox.ID and sandbox.Status read its fields. [SandboxesService.Create]
// and [SandboxesService.Get] return one.
//
// Close deletes it, so a deferred Close ends the sandbox when the function
// returns:
//
//	sandbox, err := client.Sandboxes.Create(ctx, meadow.SandboxCreate{...}, nil)
//	if err != nil { ... }
//	defer sandbox.Close()
type Sandbox struct {
	SandboxObject
	// Files holds the file operations of this sandbox:
	// sandbox.Files.Read(ctx, "/etc/hostname").
	Files *SandboxFiles `json:"-"`
	// Ports opens, closes and reads this sandbox's ports.
	Ports *SandboxPorts `json:"-"`
	// Sidecars starts, stops, reads and runs commands in this sandbox's
	// sidecars.
	Sidecars *SandboxSidecarOps `json:"-"`
	// Code runs code in this sandbox's interpreter and manages its
	// contexts.
	Code *SandboxCode `json:"-"`
	// Recordings records this sandbox's desktop.
	Recordings *SandboxRecordings `json:"-"`
	// Accessibility reads and drives this sandbox's desktop through its
	// accessibility tree.
	Accessibility *SandboxAccessibility `json:"-"`
	// Mounts adds and removes snapshot mounts in this running sandbox.
	Mounts *SandboxMounts `json:"-"`
	// SSH issues and revokes SSH credentials for this sandbox.
	SSH     *SandboxSSH `json:"-"`
	service *SandboxesService
	// sent are the values the create of this handle sent, hidden in the
	// error of a later WaitRunning. Nil on a handle from Get or List. A
	// pointer, so a Sandbox stays comparable.
	sent *requestValues
}

// Format prints the sandbox's fields, never the client.
func (s Sandbox) Format(f fmt.State, verb rune) { s.SandboxObject.Format(f, verb) }

// String prints the sandbox's fields, never the client.
func (s Sandbox) String() string { return fmt.Sprint(s) }

// GoString prints the sandbox's fields, never the client.
func (s Sandbox) GoString() string { return fmt.Sprint(s) }

// Exec runs a command in the sandbox and waits for it to end.
func (s *Sandbox) Exec(ctx context.Context, req ExecRequest, opts ...RequestOption) (*ExecResult, error) {
	return s.service.Exec(ctx, s.ID, req, opts...)
}

// ExecStream runs a command and returns its output as it is written.
func (s *Sandbox) ExecStream(ctx context.Context, req ExecRequest, opts ...RequestOption) (*ExecStream, error) {
	return s.service.ExecStream(ctx, s.ID, req, opts...)
}

// ExecBackground starts a command and returns at once.
func (s *Sandbox) ExecBackground(ctx context.Context, req ExecRequest, opts ...RequestOption) (*Exec, error) {
	return s.service.ExecBackground(ctx, s.ID, req, opts...)
}

// UploadFile writes content to path in the sandbox. It is the same as
// sandbox.Files.Write.
func (s *Sandbox) UploadFile(ctx context.Context, path string, content []byte, opts ...RequestOption) error {
	return s.service.UploadFile(ctx, s.ID, path, content, opts...)
}

// DownloadFile reads the file at path in the sandbox as a stream. The caller
// closes the reader. It is the same as sandbox.Files.Download.
func (s *Sandbox) DownloadFile(ctx context.Context, path string, opts ...RequestOption) (io.ReadCloser, error) {
	return s.service.DownloadFile(ctx, s.ID, path, opts...)
}

// DownloadFileBytes reads the file at path in the sandbox into memory, up to
// the client's download limit. It is the same as sandbox.Files.Read.
func (s *Sandbox) DownloadFileBytes(ctx context.Context, path string, opts ...RequestOption) ([]byte, error) {
	return s.service.DownloadFileBytes(ctx, s.ID, path, opts...)
}

// Pause stops the sandbox and keeps its files, and updates its fields. nil
// req pauses as usual. See [SandboxesService.Pause].
func (s *Sandbox) Pause(ctx context.Context, req *SandboxPauseRequest, opts ...RequestOption) error {
	fresh, err := s.service.Pause(ctx, s.ID, req, opts...)
	if err != nil {
		return err
	}
	s.SandboxObject = fresh.SandboxObject
	return nil
}

// Resume starts the paused sandbox again, and updates its fields. nil req
// resumes as usual. See [SandboxesService.Resume].
func (s *Sandbox) Resume(ctx context.Context, req *SandboxResumeRequest, opts ...RequestOption) error {
	fresh, err := s.service.Resume(ctx, s.ID, req, opts...)
	if err != nil {
		return err
	}
	s.SandboxObject = fresh.SandboxObject
	return nil
}

// Snapshot saves the sandbox's files, and its memory when body.Memory is
// true. See [SandboxesService.Snapshot].
func (s *Sandbox) Snapshot(ctx context.Context, body SnapshotCreate, params *CreateSnapshotParams, opts ...RequestOption) (*Snapshot, error) {
	return s.service.Snapshot(ctx, s.ID, body, params, opts...)
}

// GetDesktopScreen returns a PNG of the sandbox's screen. See
// [SandboxesService.GetDesktopScreen].
func (s *Sandbox) GetDesktopScreen(ctx context.Context, opts ...RequestOption) ([]byte, error) {
	return s.service.GetDesktopScreen(ctx, s.ID, opts...)
}

// GetDesktopStream returns a short-lived link to the sandbox's live
// desktop. See [SandboxesService.GetDesktopStream].
func (s *Sandbox) GetDesktopStream(ctx context.Context, params *GetDesktopStreamParams, opts ...RequestOption) (*DesktopStream, error) {
	return s.service.GetDesktopStream(ctx, s.ID, params, opts...)
}

// SendDesktopInput sends one input to the sandbox's desktop. See
// [SandboxesService.SendDesktopInput].
func (s *Sandbox) SendDesktopInput(ctx context.Context, input DesktopInput, opts ...RequestOption) error {
	return s.service.SendDesktopInput(ctx, s.ID, input, opts...)
}

// Fork copies the running sandbox into new sandboxes and returns a handle
// for each. See [SandboxesService.Fork].
func (s *Sandbox) Fork(ctx context.Context, body SandboxForkCreate, params *ForkSandboxParams, opts ...RequestOption) ([]*Sandbox, error) {
	return s.service.Fork(ctx, s.ID, body, params, opts...)
}

// Recover asks the provider to recover the sandbox from an error state,
// and updates its fields. See [SandboxesService.Recover].
func (s *Sandbox) Recover(ctx context.Context, opts ...RequestOption) error {
	fresh, err := s.service.Recover(ctx, s.ID, opts...)
	if err != nil {
		return err
	}
	s.SandboxObject = fresh.SandboxObject
	return nil
}

// ListLogs returns the first page of the provider's log of the sandbox.
// See [SandboxesService.ListLogs].
func (s *Sandbox) ListLogs(ctx context.Context, params *GetSandboxLogsParams, opts ...RequestOption) (*Page[SandboxLogEntry], error) {
	return s.service.ListLogs(ctx, s.ID, params, opts...)
}

// GetMetrics returns the sandbox's CPU, memory and disk use. See
// [SandboxesService.GetMetrics].
func (s *Sandbox) GetMetrics(ctx context.Context, params *GetSandboxMetricsParams, opts ...RequestOption) (*SandboxMetrics, error) {
	return s.service.GetMetrics(ctx, s.ID, params, opts...)
}

// ReloadVolumes reloads every volume mounted in the sandbox. See
// [SandboxesService.ReloadVolumes].
func (s *Sandbox) ReloadVolumes(ctx context.Context, opts ...RequestOption) error {
	return s.service.ReloadVolumes(ctx, s.ID, opts...)
}

// AttachExec returns a ticket to attach to the terminal of a command
// started with Tty set. See [SandboxesService.AttachExec].
func (s *Sandbox) AttachExec(ctx context.Context, execID string, params *AttachExecParams, opts ...RequestOption) (*ExecAttach, error) {
	return s.service.AttachExec(ctx, s.ID, execID, params, opts...)
}

// CreateMCPToken returns the URL and token of the sandbox's MCP gateway.
// See [SandboxesService.CreateMCPToken].
func (s *Sandbox) CreateMCPToken(ctx context.Context, opts ...RequestOption) (*MCPGatewayToken, error) {
	return s.service.CreateMCPToken(ctx, s.ID, opts...)
}

// GetDesktopInfo returns the displays and cursor of the sandbox's desktop.
// See [SandboxesService.GetDesktopInfo].
func (s *Sandbox) GetDesktopInfo(ctx context.Context, opts ...RequestOption) (*DesktopInfo, error) {
	return s.service.GetDesktopInfo(ctx, s.ID, opts...)
}

// ListDesktopWindows lists the open windows of the sandbox's desktop. See
// [SandboxesService.ListDesktopWindows].
func (s *Sandbox) ListDesktopWindows(ctx context.Context, params *ListDesktopWindowsParams, opts ...RequestOption) (*DesktopWindowList, error) {
	return s.service.ListDesktopWindows(ctx, s.ID, params, opts...)
}

// Refresh reads the sandbox again and updates its fields.
func (s *Sandbox) Refresh(ctx context.Context, opts ...RequestOption) error {
	fresh, err := s.service.Get(ctx, s.ID, opts...)
	if err != nil {
		return err
	}
	s.SandboxObject = fresh.SandboxObject
	return nil
}

// WaitRunning polls until the sandbox runs, and updates its fields. It
// returns a [*SandboxFailedError] when the sandbox fails, an error when it
// ends as paused, terminating or terminated, and an error when the wait
// ends first. nil params wait 5 minutes and poll every second (see
// [WaitRunningParams]).
func (s *Sandbox) WaitRunning(ctx context.Context, params *WaitRunningParams, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", s.ID); err != nil {
		return err
	}
	var sent requestValues
	if s.sent != nil {
		sent = *s.sent
	}
	fresh, err := s.service.waitRunning(ctx, s.ID, params, sent, opts)
	if fresh != nil {
		s.SandboxObject = fresh.SandboxObject
	}
	return err
}

// Delete deletes the sandbox. A sandbox that is already gone, a 404 with
// the code sandbox_not_found, is not an error: its Status becomes
// terminated. Any other 404, such as one from a wrong base URL, is returned.
func (s *Sandbox) Delete(ctx context.Context, opts ...RequestOption) error {
	left, err := s.service.Delete(ctx, s.ID, opts...)
	var apiErr *Error
	if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound && apiErr.Code == "sandbox_not_found" {
		s.Status = SandboxStatusTerminated
		return nil
	}
	if err != nil {
		return err
	}
	if left != nil {
		s.SandboxObject = left.SandboxObject
	} else {
		s.Status = SandboxStatusTerminated
	}
	return nil
}

// Close deletes the sandbox with a 60 second timeout of its own, so it can be
// deferred after the caller's context has ended.
func (s *Sandbox) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), closeTimeout)
	defer cancel()
	return s.Delete(ctx)
}
