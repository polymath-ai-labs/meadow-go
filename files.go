package meadow

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// FilesService holds the file operations of a sandbox. Get it from
// [Client], or use [Sandbox.Files], which takes no sandbox id.
//
// Read, Write, Upload, Download and the tar forms are on for every
// account. The others are behind feature flags that are off by default,
// so they may be off for the account: then they return a
// [*FeatureDisabledError]. Each method's doc names its flag.
type FilesService struct{ c *Client }

// Write writes content to path in the sandbox, replacing any file there
// (uploadFile). It is safe to send again, so a 5xx is retried.
func (s *FilesService) Write(ctx context.Context, sandboxID, path string, content []byte, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return err
	}
	params := &apigen.UploadFileParams{Path: path, Archive: (*apigen.UploadFileParamsArchive)(archive(opts))}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, files: true, build: func(server string) (*http.Request, error) {
		return apigen.NewUploadFileRequestWithBody(server, sandboxID, params, "application/octet-stream", bytes.NewReader(content))
	}}, nil)
}

// Upload writes what r holds to path in the sandbox, replacing any file
// there (uploadFile), without holding it all in memory. r is read once, so
// the call is sent once: a 5xx or a lost connection is returned, not
// retried.
func (s *FilesService) Upload(ctx context.Context, sandboxID, path string, r io.Reader, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return err
	}
	if r == nil {
		return invalidParam("r", "must not be nil")
	}
	params := &apigen.UploadFileParams{Path: path, Archive: (*apigen.UploadFileParamsArchive)(archive(opts))}
	return s.c.doJSON(ctx, call{opts: opts, files: true, build: func(server string) (*http.Request, error) {
		return apigen.NewUploadFileRequestWithBody(server, sandboxID, params, "application/octet-stream", r)
	}}, nil)
}

// UploadTar unpacks tar, an uncompressed tar stream, into the directory dir
// in the sandbox, creating it (uploadFile with archive=tar). Entries are
// relative to dir. A body that is not a valid tar returns a 400 and writes
// nothing. It is sent once, as [FilesService.Upload] is.
func (s *FilesService) UploadTar(ctx context.Context, sandboxID, dir string, tar io.Reader, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return err
	}
	return s.Upload(ctx, sandboxID, dir, tar, append(opts, WithArchive("tar"))...)
}

// Download reads the file at path in the sandbox as a stream
// (downloadFile). The caller closes the reader. It has the limits of
// [SandboxesService.DownloadFile].
func (s *FilesService) Download(ctx context.Context, sandboxID, path string, opts ...RequestOption) (io.ReadCloser, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	params := &apigen.DownloadFileParams{Path: path, Archive: (*apigen.DownloadFileParamsArchive)(archive(opts))}
	resp, err := s.c.send(ctx, call{opts: opts, safe: true, idle: true, files: true, accept: "application/octet-stream", build: func(server string) (*http.Request, error) { //nolint:bodyclose // the caller closes the returned reader
		return apigen.NewDownloadFileRequest(server, sandboxID, params)
	}})
	if err != nil {
		return nil, err
	}
	return newLimitedBody(resp.Body, s.c.maxDownloadBytes, "download"), nil
}

// DownloadTar reads the directory dir in the sandbox as an uncompressed
// tar stream (downloadFile with archive=tar). Entries are relative to dir.
// The caller closes the reader.
func (s *FilesService) DownloadTar(ctx context.Context, sandboxID, dir string, opts ...RequestOption) (io.ReadCloser, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	return s.Download(ctx, sandboxID, dir, append(opts, WithArchive("tar"))...)
}

// Read reads the file at path in the sandbox into memory, up to the
// client's download limit (downloadFile). A larger file returns an error
// that wraps [ErrResponseTooLarge]: use [FilesService.Download] for it.
func (s *FilesService) Read(ctx context.Context, sandboxID, path string, opts ...RequestOption) ([]byte, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	body, err := s.Download(ctx, sandboxID, path, opts...)
	if err != nil {
		return nil, err
	}
	data, err := readBounded(body, s.c.maxDownloadBytes)
	if closeErr := body.Close(); err == nil && closeErr != nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}
	return data, nil
}

// List returns the first page of the entries of the directory params.Path
// (listFiles). Range over [Page.All] to read every entry. Behind the
// sandbox-file-ops feature flag, which may be off for the account.
func (s *FilesService) List(ctx context.Context, sandboxID string, params ListFilesParams, opts ...RequestOption) (*Page[FileEntry], error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	return getPage[FileEntry](ctx, s.c, &params, opts,
		func(server string, p *ListFilesParams) (*http.Request, error) {
			return apigen.NewListFilesRequest(server, sandboxID, p)
		},
		func(p *ListFilesParams, cursor *string) { p.Cursor = cursor })
}

// Stat describes the file, directory or link at path (statFile). Behind
// the sandbox-file-ops feature flag, which may be off for the account.
func (s *FilesService) Stat(ctx context.Context, sandboxID, path string, opts ...RequestOption) (*FileEntry, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	return callJSON[FileEntry](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewStatFileRequest(server, sandboxID, &apigen.StatFileParams{Path: path})
	}})
}

// Mkdir makes the directory at path and its parents (makeDirectory). It is
// safe to send again. Behind the sandbox-file-ops feature flag, which may
// be off for the account.
func (s *FilesService) Mkdir(ctx context.Context, sandboxID, path string, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewMakeDirectoryRequest(server, sandboxID, &apigen.MakeDirectoryParams{Path: path})
	}}, nil)
}

// Move moves or renames params.Path to params.To (moveFile). It is sent
// once. Behind the sandbox-file-ops feature flag, which may be off for the
// account.
func (s *FilesService) Move(ctx context.Context, sandboxID string, params MoveFileParams, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewMoveFileRequest(server, sandboxID, &params)
	}}, nil)
}

// Delete deletes the file, link or directory at params.Path (deleteFile).
// A directory that is not empty needs Recursive. Behind the
// sandbox-file-ops feature flag, which may be off for the account.
func (s *FilesService) Delete(ctx context.Context, sandboxID string, params DeleteFileParams, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewDeleteFileRequest(server, sandboxID, &params)
	}}, nil)
}

// Chmod sets the permission bits of params.Path to params.Mode, such as
// "0755" (chmodFile). Behind the sandbox-file-ops-extras feature flag,
// which may be off for the account.
func (s *FilesService) Chmod(ctx context.Context, sandboxID string, params ChmodFileParams, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewChmodFileRequest(server, sandboxID, &params)
	}}, nil)
}

// SetPermissions sets the permission bits or the owner of a path
// (setFilePermissions). Behind the sandbox-file-extras feature flag, which
// may be off for the account.
func (s *FilesService) SetPermissions(ctx context.Context, sandboxID string, body FilePermissionsRequest, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewSetFilePermissionsRequest(server, sandboxID, body)
	}}, nil)
}

// Symlink creates a symbolic link (createSymlink). It is sent once. Behind
// the sandbox-file-extras feature flag, which may be off for the account.
func (s *FilesService) Symlink(ctx context.Context, sandboxID string, body FileSymlinkRequest, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateSymlinkRequest(server, sandboxID, body)
	}}, nil)
}

// Copy copies a file or directory inside the sandbox (copyFile). It is
// sent once. Behind the sandbox-file-extras feature flag, which may be off
// for the account.
func (s *FilesService) Copy(ctx context.Context, sandboxID string, body FileCopyRequest, opts ...RequestOption) error {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewCopyFileRequest(server, sandboxID, body)
	}}, nil)
}

// SearchContents finds the files under params.Path that contain
// params.Query (searchFileContents). Behind the sandbox-file-ops-extras
// feature flag, which may be off for the account.
func (s *FilesService) SearchContents(ctx context.Context, sandboxID string, params SearchFileContentsParams, opts ...RequestOption) (*FileContentSearchResult, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	return callJSON[FileContentSearchResult](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewSearchFileContentsRequest(server, sandboxID, &params)
	}})
}

// Search finds files and directories by name (searchFiles). Behind the
// sandbox-file-extras feature flag, which may be off for the account.
func (s *FilesService) Search(ctx context.Context, sandboxID string, body FileSearchRequest, opts ...RequestOption) (*FileSearchResult, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	return callJSON[FileSearchResult](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewSearchFilesRequest(server, sandboxID, body)
	}})
}

// Find searches text inside files and returns each matching line
// (findInFiles). Behind the sandbox-file-extras feature flag, which may be
// off for the account.
func (s *FilesService) Find(ctx context.Context, sandboxID string, body FileFindRequest, opts ...RequestOption) (*FileFindResult, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	return callJSON[FileFindResult](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewFindInFilesRequest(server, sandboxID, body)
	}})
}

// Replace replaces literal text across files (replaceInFiles). It is sent
// once, so a retry never replaces twice. Behind the sandbox-file-extras
// feature flag, which may be off for the account.
func (s *FilesService) Replace(ctx context.Context, sandboxID string, body FileReplaceRequest, opts ...RequestOption) (*FileReplaceResult, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	return callJSON[FileReplaceResult](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewReplaceInFilesRequest(server, sandboxID, body)
	}})
}

// WriteMany writes many files in one request (bulkWriteFiles). It is safe
// to send again. Behind the sandbox-file-extras feature flag, which may be
// off for the account.
func (s *FilesService) WriteMany(ctx context.Context, sandboxID string, body FileBulkWriteRequest, opts ...RequestOption) (*FileBulkWriteResponse, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	return callJSON[FileBulkWriteResponse](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewBulkWriteFilesRequest(server, sandboxID, body)
	}})
}

// ReadMany reads many files in one request (bulkReadFiles). Behind the
// sandbox-file-extras feature flag, which may be off for the account.
func (s *FilesService) ReadMany(ctx context.Context, sandboxID string, body FileBulkReadRequest, opts ...RequestOption) (*FileBulkReadResponse, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	return callJSON[FileBulkReadResponse](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewBulkReadFilesRequest(server, sandboxID, body)
	}})
}

// SignLink returns a single-use link that reads or writes one file with
// no Meadow key (signFileLink). The link is a bearer credential: fmt
// prints URL, Ticket and Header hidden. It is sent once. Behind the
// sandbox-signed-file-urls feature flag, which may be off for the account.
func (s *FilesService) SignLink(ctx context.Context, sandboxID string, body FileLinkRequest, opts ...RequestOption) (*FileLink, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	return callJSON[FileLink](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewSignFileLinkRequest(server, sandboxID, body)
	}})
}

// RevokeLinks revokes every signed file link of the sandbox
// (revokeFileLinks). No feature flag turns it off.
func (s *FilesService) RevokeLinks(ctx context.Context, sandboxID string, opts ...RequestOption) (*FileLinkRevocation, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	return callJSON[FileLinkRevocation](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewRevokeFileLinksRequest(server, sandboxID)
	}})
}

// Watch streams the changes to the entries of the directory params.Path
// (watchFiles). Call Next until it returns false, then Err, and always
// Close. The stream has no deadline of the SDK's own: it ends after
// params.IdleTimeoutSeconds with no change, after 55 minutes, or when ctx
// ends. Behind the sandbox-file-watch feature flag, which may be off for
// the account.
func (s *FilesService) Watch(ctx context.Context, sandboxID string, params WatchFilesParams, opts ...RequestOption) (*FileWatch, error) {
	if err := pathIDs("sandboxID", sandboxID); err != nil {
		return nil, err
	}
	resp, err := s.c.send(ctx, call{opts: opts, safe: true, timeout: noTimeout, accept: "text/event-stream", build: func(server string) (*http.Request, error) { //nolint:bodyclose // the returned FileWatch owns the body and closes it
		return apigen.NewWatchFilesRequest(server, sandboxID, &params)
	}})
	if err != nil {
		return nil, err
	}
	return &FileWatch{body: resp.Body, sse: sseReader{reader: bufio.NewReaderSize(resp.Body, 64<<10)}, client: s.c, header: resp.Header}, nil
}

// FileWatchEvent is one event of a [FileWatch].
type FileWatchEvent struct {
	// Event is "ready", "created", "modified", "deleted" or "end".
	Event string
	// Entry is the entry that changed, on created, modified and deleted. A
	// deleted entry is as it was last read.
	Entry *FileEntry
	// Path and Entries are the directory and its first count, on ready.
	Path    string
	Entries int
	// Reason says why the watch ended, on end: "idle_timeout",
	// "max_duration" or "sandbox_stopped".
	Reason string
}

// Format prints the event's fields.
func (e FileWatchEvent) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprintf(f, "meadow.FileWatchEvent{Event: %q, Entry: %v, Path: %q, Entries: %d, Reason: %q}", e.Event, e.Entry, e.Path, e.Entries, e.Reason)
}

// FileWatch reads the changes of [FilesService.Watch] as server-sent
// events:
//
//	defer watch.Close()
//	for watch.Next() { ev := watch.Event(); ... }
//	if err := watch.Err(); err != nil { ... }
type FileWatch struct {
	body   io.ReadCloser
	sse    sseReader
	client *Client
	header http.Header
	event  FileWatchEvent
	ended  bool
	closed bool
	err    error
}

// Format prints the watch's state, never the client's key.
func (w FileWatch) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprintf(f, "meadow.FileWatch{Ended: %t, Closed: %t, Err: %v}", w.ended, w.closed, w.err)
}

// Next reads the next event. It returns false after the end event, at the
// end of the stream, or on an error. Events with other names are skipped.
func (w *FileWatch) Next() bool {
	for !w.ended && w.err == nil {
		name, data, err := w.sse.next()
		if err != nil {
			w.fail(err)
			return false
		}
		switch name {
		case "ready":
			var ready struct {
				Path    string `json:"path"`
				Entries int    `json:"entries"`
			}
			_ = json.Unmarshal([]byte(data), &ready)
			w.event = FileWatchEvent{Event: name, Path: ready.Path, Entries: ready.Entries}
			return true
		case "created", "modified", "deleted":
			var entry FileEntry
			if json.Unmarshal([]byte(data), &entry) != nil {
				w.err = &StreamError{Message: "a change event is not a file entry; the watch was closed"}
				_ = w.Close()
				return false
			}
			w.event = FileWatchEvent{Event: name, Entry: &entry}
			return true
		case "end":
			var end struct {
				Reason string `json:"reason"`
			}
			_ = json.Unmarshal([]byte(data), &end)
			w.event = FileWatchEvent{Event: name, Reason: sanitize(end.Reason, nil, maxFieldRune)}
			w.ended = true
			return true
		case "error":
			w.err = &StreamError{Message: "the server ended the watch with an error", Err: streamError(data, w.header, w.client.secrets(requestValues{}))}
			return false
		}
	}
	return false
}

func (w *FileWatch) fail(err error) {
	var streamErr *StreamError
	switch {
	case errors.As(err, &streamErr):
		w.err = err
		_ = w.Close()
	case errors.Is(err, io.EOF):
		w.err = &StreamError{Message: "the watch ended with no end event"}
	default:
		w.err = readError(err)
	}
}

// Event returns the event Next read.
func (w *FileWatch) Event() FileWatchEvent { return w.event }

// Err returns the error that stopped the watch, or nil after the end event.
func (w *FileWatch) Err() error { return w.err }

// Close ends the request and frees the connection. It is safe to call more
// than once.
func (w *FileWatch) Close() error {
	if w.closed {
		return nil
	}
	w.closed = true
	if err := w.body.Close(); err != nil && w.err == nil {
		return closeError(err)
	}
	return nil
}

// SandboxFiles is the file operations of one sandbox: the methods of
// [FilesService] without the sandbox id. Read it from [Sandbox.Files].
type SandboxFiles struct {
	service   *FilesService
	sandboxID string
}

// Format prints the sandbox id, never the client.
func (f SandboxFiles) Format(st fmt.State, _ rune) {
	_, _ = fmt.Fprintf(st, "meadow.SandboxFiles{SandboxID: %q}", f.sandboxID)
}

// Write writes content to path. See [FilesService.Write].
func (f *SandboxFiles) Write(ctx context.Context, path string, content []byte, opts ...RequestOption) error {
	return f.service.Write(ctx, f.sandboxID, path, content, opts...)
}

// Upload writes what r holds to path. See [FilesService.Upload].
func (f *SandboxFiles) Upload(ctx context.Context, path string, r io.Reader, opts ...RequestOption) error {
	return f.service.Upload(ctx, f.sandboxID, path, r, opts...)
}

// UploadTar unpacks a tar stream into dir. See [FilesService.UploadTar].
func (f *SandboxFiles) UploadTar(ctx context.Context, dir string, tar io.Reader, opts ...RequestOption) error {
	return f.service.UploadTar(ctx, f.sandboxID, dir, tar, opts...)
}

// Download reads the file at path as a stream. See [FilesService.Download].
func (f *SandboxFiles) Download(ctx context.Context, path string, opts ...RequestOption) (io.ReadCloser, error) {
	return f.service.Download(ctx, f.sandboxID, path, opts...)
}

// DownloadTar reads dir as a tar stream. See [FilesService.DownloadTar].
func (f *SandboxFiles) DownloadTar(ctx context.Context, dir string, opts ...RequestOption) (io.ReadCloser, error) {
	return f.service.DownloadTar(ctx, f.sandboxID, dir, opts...)
}

// Read reads the file at path into memory. See [FilesService.Read].
func (f *SandboxFiles) Read(ctx context.Context, path string, opts ...RequestOption) ([]byte, error) {
	return f.service.Read(ctx, f.sandboxID, path, opts...)
}

// List returns the first page of a directory. See [FilesService.List].
func (f *SandboxFiles) List(ctx context.Context, params ListFilesParams, opts ...RequestOption) (*Page[FileEntry], error) {
	return f.service.List(ctx, f.sandboxID, params, opts...)
}

// Stat describes one path. See [FilesService.Stat].
func (f *SandboxFiles) Stat(ctx context.Context, path string, opts ...RequestOption) (*FileEntry, error) {
	return f.service.Stat(ctx, f.sandboxID, path, opts...)
}

// Mkdir makes a directory and its parents. See [FilesService.Mkdir].
func (f *SandboxFiles) Mkdir(ctx context.Context, path string, opts ...RequestOption) error {
	return f.service.Mkdir(ctx, f.sandboxID, path, opts...)
}

// Move moves or renames a path. See [FilesService.Move].
func (f *SandboxFiles) Move(ctx context.Context, params MoveFileParams, opts ...RequestOption) error {
	return f.service.Move(ctx, f.sandboxID, params, opts...)
}

// Delete deletes a path. See [FilesService.Delete].
func (f *SandboxFiles) Delete(ctx context.Context, params DeleteFileParams, opts ...RequestOption) error {
	return f.service.Delete(ctx, f.sandboxID, params, opts...)
}

// Chmod sets a path's permission bits. See [FilesService.Chmod].
func (f *SandboxFiles) Chmod(ctx context.Context, params ChmodFileParams, opts ...RequestOption) error {
	return f.service.Chmod(ctx, f.sandboxID, params, opts...)
}

// SetPermissions sets permissions or the owner. See
// [FilesService.SetPermissions].
func (f *SandboxFiles) SetPermissions(ctx context.Context, body FilePermissionsRequest, opts ...RequestOption) error {
	return f.service.SetPermissions(ctx, f.sandboxID, body, opts...)
}

// Symlink creates a symbolic link. See [FilesService.Symlink].
func (f *SandboxFiles) Symlink(ctx context.Context, body FileSymlinkRequest, opts ...RequestOption) error {
	return f.service.Symlink(ctx, f.sandboxID, body, opts...)
}

// Copy copies a file or directory. See [FilesService.Copy].
func (f *SandboxFiles) Copy(ctx context.Context, body FileCopyRequest, opts ...RequestOption) error {
	return f.service.Copy(ctx, f.sandboxID, body, opts...)
}

// SearchContents finds files that contain a string. See
// [FilesService.SearchContents].
func (f *SandboxFiles) SearchContents(ctx context.Context, params SearchFileContentsParams, opts ...RequestOption) (*FileContentSearchResult, error) {
	return f.service.SearchContents(ctx, f.sandboxID, params, opts...)
}

// Search finds files and directories by name. See [FilesService.Search].
func (f *SandboxFiles) Search(ctx context.Context, body FileSearchRequest, opts ...RequestOption) (*FileSearchResult, error) {
	return f.service.Search(ctx, f.sandboxID, body, opts...)
}

// Find searches text inside files. See [FilesService.Find].
func (f *SandboxFiles) Find(ctx context.Context, body FileFindRequest, opts ...RequestOption) (*FileFindResult, error) {
	return f.service.Find(ctx, f.sandboxID, body, opts...)
}

// Replace replaces literal text across files. See [FilesService.Replace].
func (f *SandboxFiles) Replace(ctx context.Context, body FileReplaceRequest, opts ...RequestOption) (*FileReplaceResult, error) {
	return f.service.Replace(ctx, f.sandboxID, body, opts...)
}

// WriteMany writes many files. See [FilesService.WriteMany].
func (f *SandboxFiles) WriteMany(ctx context.Context, body FileBulkWriteRequest, opts ...RequestOption) (*FileBulkWriteResponse, error) {
	return f.service.WriteMany(ctx, f.sandboxID, body, opts...)
}

// ReadMany reads many files. See [FilesService.ReadMany].
func (f *SandboxFiles) ReadMany(ctx context.Context, body FileBulkReadRequest, opts ...RequestOption) (*FileBulkReadResponse, error) {
	return f.service.ReadMany(ctx, f.sandboxID, body, opts...)
}

// SignLink returns a single-use file link. See [FilesService.SignLink].
func (f *SandboxFiles) SignLink(ctx context.Context, body FileLinkRequest, opts ...RequestOption) (*FileLink, error) {
	return f.service.SignLink(ctx, f.sandboxID, body, opts...)
}

// RevokeLinks revokes every signed file link. See
// [FilesService.RevokeLinks].
func (f *SandboxFiles) RevokeLinks(ctx context.Context, opts ...RequestOption) (*FileLinkRevocation, error) {
	return f.service.RevokeLinks(ctx, f.sandboxID, opts...)
}

// Watch streams the changes of a directory. See [FilesService.Watch].
func (f *SandboxFiles) Watch(ctx context.Context, params WatchFilesParams, opts ...RequestOption) (*FileWatch, error) {
	return f.service.Watch(ctx, f.sandboxID, params, opts...)
}
