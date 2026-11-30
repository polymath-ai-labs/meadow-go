package meadow

import (
	"context"
	"fmt"
	"io"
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
	service *SandboxesService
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

// UploadFile writes content to path in the sandbox.
func (s *Sandbox) UploadFile(ctx context.Context, path string, content []byte, opts ...RequestOption) error {
	return s.service.UploadFile(ctx, s.ID, path, content, opts...)
}

// DownloadFile reads the file at path in the sandbox. The caller closes the
// reader.
func (s *Sandbox) DownloadFile(ctx context.Context, path string, opts ...RequestOption) (io.ReadCloser, error) {
	return s.service.DownloadFile(ctx, s.ID, path, opts...)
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
// returns an error when the sandbox ends as failed or terminated, or when
// the wait ends while it is still creating. nil params wait 5 minutes and
// poll every second (see [WaitRunningParams]).
func (s *Sandbox) WaitRunning(ctx context.Context, params *WaitRunningParams, opts ...RequestOption) error {
	fresh, err := s.service.WaitRunning(ctx, s.ID, params, opts...)
	if fresh != nil {
		s.SandboxObject = fresh.SandboxObject
	}
	return err
}

// Delete deletes the sandbox. A sandbox that is already gone is not an
// error.
func (s *Sandbox) Delete(ctx context.Context, opts ...RequestOption) error {
	left, err := s.service.Delete(ctx, s.ID, opts...)
	if IsNotFound(err) {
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
