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

// Machine is a machine and the operations on it. It embeds the API object,
// so machine.ID and machine.Status read its fields. [MachinesService.Create]
// and [MachinesService.Get] return one.
//
// Close deletes it, so a deferred Close ends the machine when the function
// returns:
//
//	machine, err := client.Machines.Create(ctx, meadow.MachineCreate{...}, nil)
//	if err != nil { ... }
//	defer machine.Close()
type Machine struct {
	MachineObject
	service *MachinesService
	// sent are the values the create of this handle sent, hidden in the
	// error of a later WaitRunning. Nil on a handle from Get or List. A
	// pointer, so a Machine stays comparable.
	sent *requestValues
}

// Format prints the machine's fields, never the client.
func (s Machine) Format(f fmt.State, verb rune) { s.MachineObject.Format(f, verb) }

// String prints the machine's fields, never the client.
func (s Machine) String() string { return fmt.Sprint(s) }

// GoString prints the machine's fields, never the client.
func (s Machine) GoString() string { return fmt.Sprint(s) }

// Exec runs a command in the machine and waits for it to end.
func (s *Machine) Exec(ctx context.Context, req ExecRequest, opts ...RequestOption) (*ExecResult, error) {
	return s.service.Exec(ctx, s.ID, req, opts...)
}

// ExecStream runs a command and returns its output as it is written.
func (s *Machine) ExecStream(ctx context.Context, req ExecRequest, opts ...RequestOption) (*ExecStream, error) {
	return s.service.ExecStream(ctx, s.ID, req, opts...)
}

// ExecBackground starts a command and returns at once.
func (s *Machine) ExecBackground(ctx context.Context, req ExecRequest, opts ...RequestOption) (*Exec, error) {
	return s.service.ExecBackground(ctx, s.ID, req, opts...)
}

// UploadFile writes content to path in the machine.
func (s *Machine) UploadFile(ctx context.Context, path string, content []byte, opts ...RequestOption) error {
	return s.service.UploadFile(ctx, s.ID, path, content, opts...)
}

// DownloadFile reads the file at path in the machine as a stream. The caller
// closes the reader. See [MachinesService.DownloadFile].
func (s *Machine) DownloadFile(ctx context.Context, path string, opts ...RequestOption) (io.ReadCloser, error) {
	return s.service.DownloadFile(ctx, s.ID, path, opts...)
}

// DownloadFileBytes reads the file at path in the machine into memory, up to
// the client's download limit. See [MachinesService.DownloadFileBytes].
func (s *Machine) DownloadFileBytes(ctx context.Context, path string, opts ...RequestOption) ([]byte, error) {
	return s.service.DownloadFileBytes(ctx, s.ID, path, opts...)
}

// Pause stops the machine and keeps its files, and updates its fields. See
// [MachinesService.Pause].
func (s *Machine) Pause(ctx context.Context, opts ...RequestOption) error {
	fresh, err := s.service.Pause(ctx, s.ID, opts...)
	if err != nil {
		return err
	}
	s.MachineObject = fresh.MachineObject
	return nil
}

// Resume starts the paused machine again, and updates its fields. See
// [MachinesService.Resume].
func (s *Machine) Resume(ctx context.Context, opts ...RequestOption) error {
	fresh, err := s.service.Resume(ctx, s.ID, opts...)
	if err != nil {
		return err
	}
	s.MachineObject = fresh.MachineObject
	return nil
}

// Snapshot saves the machine's files, and its memory when body.Memory is
// true. See [MachinesService.Snapshot].
func (s *Machine) Snapshot(ctx context.Context, body SnapshotCreate, params *CreateSnapshotParams, opts ...RequestOption) (*Snapshot, error) {
	return s.service.Snapshot(ctx, s.ID, body, params, opts...)
}

// GetDesktopScreen returns a PNG of the machine's screen. See
// [MachinesService.GetDesktopScreen].
func (s *Machine) GetDesktopScreen(ctx context.Context, opts ...RequestOption) ([]byte, error) {
	return s.service.GetDesktopScreen(ctx, s.ID, opts...)
}

// GetDesktopStream returns a short-lived link to the machine's live
// desktop. See [MachinesService.GetDesktopStream].
func (s *Machine) GetDesktopStream(ctx context.Context, params *GetDesktopStreamParams, opts ...RequestOption) (*DesktopStream, error) {
	return s.service.GetDesktopStream(ctx, s.ID, params, opts...)
}

// SendDesktopInput sends one input to the machine's desktop. See
// [MachinesService.SendDesktopInput].
func (s *Machine) SendDesktopInput(ctx context.Context, input DesktopInput, opts ...RequestOption) error {
	return s.service.SendDesktopInput(ctx, s.ID, input, opts...)
}

// DesktopActions sends several inputs to the machine's desktop. See
// [MachinesService.DesktopActions].
func (s *Machine) DesktopActions(ctx context.Context, body DesktopActionsRequest, opts ...RequestOption) (*DesktopActionsResult, error) {
	return s.service.DesktopActions(ctx, s.ID, body, opts...)
}

// RunCode runs code in the machine's code interpreter. See
// [MachinesService.RunCode].
func (s *Machine) RunCode(ctx context.Context, body CodeRunRequest, opts ...RequestOption) (*CodeRunResult, error) {
	return s.service.RunCode(ctx, s.ID, body, opts...)
}

// AttachAgentSignIn writes a stored coding agent sign-in into the machine,
// and updates its fields. See [MachinesService.AttachAgentSignIn].
func (s *Machine) AttachAgentSignIn(ctx context.Context, body AttachMachineAgentSignInRequest, opts ...RequestOption) error {
	fresh, err := s.service.AttachAgentSignIn(ctx, s.ID, body, opts...)
	if err != nil {
		return err
	}
	s.MachineObject = fresh.MachineObject
	return nil
}

// AttachMachineSecret writes a stored machine secret into the machine, and
// updates its fields. See [MachinesService.AttachMachineSecret].
func (s *Machine) AttachMachineSecret(ctx context.Context, body AttachMachineSecretRequest, opts ...RequestOption) error {
	fresh, err := s.service.AttachMachineSecret(ctx, s.ID, body, opts...)
	if err != nil {
		return err
	}
	s.MachineObject = fresh.MachineObject
	return nil
}

// Recover asks the provider to recover the machine, and updates its fields.
// See [MachinesService.Recover].
func (s *Machine) Recover(ctx context.Context, opts ...RequestOption) error {
	fresh, err := s.service.Recover(ctx, s.ID, opts...)
	if err != nil {
		return err
	}
	s.MachineObject = fresh.MachineObject
	return nil
}

// Fork copies the machine into new machines. See [MachinesService.Fork].
func (s *Machine) Fork(ctx context.Context, body MachineForkCreate, params *ForkMachineParams, opts ...RequestOption) ([]*Machine, error) {
	return s.service.Fork(ctx, s.ID, body, params, opts...)
}

// Logs reads one page of the provider's log of the machine. See
// [MachinesService.Logs].
func (s *Machine) Logs(ctx context.Context, params *GetMachineLogsParams, opts ...RequestOption) (*MachineLogPage, error) {
	return s.service.Logs(ctx, s.ID, params, opts...)
}

// Metrics reads the machine's CPU, memory and disk use. See
// [MachinesService.Metrics].
func (s *Machine) Metrics(ctx context.Context, params *GetMachineMetricsParams, opts ...RequestOption) (*MachineMetrics, error) {
	return s.service.Metrics(ctx, s.ID, params, opts...)
}

// ReloadVolumes makes the machine see the current files of its volumes. See
// [MachinesService.ReloadVolumes].
func (s *Machine) ReloadVolumes(ctx context.Context, opts ...RequestOption) error {
	return s.service.ReloadVolumes(ctx, s.ID, opts...)
}

// PublishPort makes a port of the machine public. See
// [MachinesService.PublishPort].
func (s *Machine) PublishPort(ctx context.Context, port int, body PortPublishRequest, opts ...RequestOption) (*PortAccess, error) {
	return s.service.PublishPort(ctx, s.ID, port, body, opts...)
}

// UnpublishPort makes a public port of the machine private again. See
// [MachinesService.UnpublishPort].
func (s *Machine) UnpublishPort(ctx context.Context, port int, opts ...RequestOption) error {
	return s.service.UnpublishPort(ctx, s.ID, port, opts...)
}

// RevokeSSHAccess revokes the machine's SSH credentials. See
// [MachinesService.RevokeSSHAccess].
func (s *Machine) RevokeSSHAccess(ctx context.Context, opts ...RequestOption) error {
	return s.service.RevokeSSHAccess(ctx, s.ID, opts...)
}

// ListFiles lists a directory of the machine. See [MachinesService.ListFiles].
func (s *Machine) ListFiles(ctx context.Context, params ListFilesParams, opts ...RequestOption) (*Page[FileEntry], error) {
	return s.service.ListFiles(ctx, s.ID, params, opts...)
}

// StatFile reads what is at path in the machine. See
// [MachinesService.StatFile].
func (s *Machine) StatFile(ctx context.Context, path string, opts ...RequestOption) (*FileEntry, error) {
	return s.service.StatFile(ctx, s.ID, path, opts...)
}

// DeleteFile deletes what is at path in the machine. See
// [MachinesService.DeleteFile].
func (s *Machine) DeleteFile(ctx context.Context, path string, recursive bool, opts ...RequestOption) error {
	return s.service.DeleteFile(ctx, s.ID, path, recursive, opts...)
}

// MoveFile moves what is at path in the machine to to. See
// [MachinesService.MoveFile].
func (s *Machine) MoveFile(ctx context.Context, path, to string, overwrite bool, opts ...RequestOption) error {
	return s.service.MoveFile(ctx, s.ID, path, to, overwrite, opts...)
}

// CopyFile copies what is at path in the machine to to. See
// [MachinesService.CopyFile].
func (s *Machine) CopyFile(ctx context.Context, path, to string, overwrite bool, opts ...RequestOption) error {
	return s.service.CopyFile(ctx, s.ID, path, to, overwrite, opts...)
}

// MakeDirectory creates the directory at path in the machine. See
// [MachinesService.MakeDirectory].
func (s *Machine) MakeDirectory(ctx context.Context, path string, opts ...RequestOption) error {
	return s.service.MakeDirectory(ctx, s.ID, path, opts...)
}

// Refresh reads the machine again and updates its fields.
func (s *Machine) Refresh(ctx context.Context, opts ...RequestOption) error {
	fresh, err := s.service.Get(ctx, s.ID, opts...)
	if err != nil {
		return err
	}
	s.MachineObject = fresh.MachineObject
	return nil
}

// GetStatus reads the machine's stored status passively without touching idle
// activity. See [MachinesService.Status].
func (s *Machine) GetStatus(ctx context.Context, opts ...RequestOption) (*MachineStatusSnapshot, error) {
	return s.service.Status(ctx, s.ID, opts...)
}

// WaitRunning polls until the machine runs, and updates its fields. It
// returns a [*MachineFailedError] when the machine fails, an error when it
// ends as paused, terminating or terminated, and an error when the wait
// ends first. nil params wait 5 minutes and poll every second (see
// [WaitRunningParams]).
func (s *Machine) WaitRunning(ctx context.Context, params *WaitRunningParams, opts ...RequestOption) error {
	if err := pathIDs("machineID", s.ID); err != nil {
		return err
	}
	var sent requestValues
	if s.sent != nil {
		sent = *s.sent
	}
	fresh, err := s.service.waitRunning(ctx, s.ID, params, sent, opts)
	if fresh != nil {
		s.MachineObject = fresh.MachineObject
	}
	return err
}

// Delete deletes the machine. A machine that is already gone, a 404 with
// the code machine_not_found, is not an error: its Status becomes
// terminated. Any other 404, such as one from a wrong base URL, is returned.
func (s *Machine) Delete(ctx context.Context, opts ...RequestOption) error {
	left, err := s.service.Delete(ctx, s.ID, opts...)
	var apiErr *Error
	if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound && apiErr.Code == "machine_not_found" {
		s.Status = MachineStatusTerminated
		return nil
	}
	if err != nil {
		return err
	}
	if left != nil {
		s.MachineObject = left.MachineObject
	} else {
		s.Status = MachineStatusTerminated
	}
	return nil
}

// Close deletes the machine with a 60 second timeout of its own, so it can be
// deferred after the caller's context has ended.
func (s *Machine) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), closeTimeout)
	defer cancel()
	return s.Delete(ctx)
}
