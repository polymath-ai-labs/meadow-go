package meadow

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"net/url"
	"testing"
)

const tSbx = "sbx_0000000000000000000000a1"

func tarOf(t *testing.T, name, body string) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func query(t *testing.T, raw string) url.Values {
	t.Helper()
	q, err := url.ParseQuery(raw)
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func TestUploadFileArchive(t *testing.T) {
	archive := tarOf(t, "main.go", "package main\n")
	f, c := newFakeAPI(t, reply(204, ""), reply(204, ""))
	ctx := context.Background()
	if err := c.Sandboxes.UploadFile(ctx, tSbx, "/work", archive, WithArchive("tar")); err != nil {
		t.Fatal(err)
	}
	if err := c.Sandboxes.UploadFile(ctx, tSbx, "/work/a.txt", []byte("a")); err != nil {
		t.Fatal(err)
	}
	if q := query(t, f.calls[0].Query); q.Get("archive") != "tar" || q.Get("path") != "/work" {
		t.Fatalf("archive upload sent ?%s", f.calls[0].Query)
	}
	if f.calls[0].Body != string(archive) {
		t.Fatal("the archive upload did not send the tar as its body")
	}
	if q := query(t, f.calls[1].Query); q.Has("archive") || q.Get("path") != "/work/a.txt" {
		t.Fatalf("plain upload sent ?%s", f.calls[1].Query)
	}
}

func TestDownloadFileArchive(t *testing.T) {
	archive := tarOf(t, "out.txt", "done\n")
	f, c := newFakeAPI(t, reply(200, string(archive)))
	h := &Sandbox{SandboxObject: SandboxObject{ID: tSbx}, service: c.Sandboxes}
	got, err := h.DownloadFileBytes(context.Background(), "/work", WithArchive("tar"))
	if err != nil {
		t.Fatal(err)
	}
	if q := query(t, f.calls[0].Query); q.Get("archive") != "tar" || q.Get("path") != "/work" {
		t.Fatalf("sent ?%s", f.calls[0].Query)
	}
	hdr, err := tar.NewReader(bytes.NewReader(got)).Next()
	if err != nil || hdr.Name != "out.txt" {
		t.Fatalf("read back %v, %v", hdr, err)
	}
}

func TestDownloadFileBytes(t *testing.T) {
	f, c := newFakeAPI(t, reply(200, "hello"))
	got, err := c.Sandboxes.DownloadFileBytes(context.Background(), tSbx, "/tmp/f")
	if err != nil || string(got) != "hello" {
		t.Fatalf("got %q, %v", got, err)
	}
	if f.calls[0].Header.Get("Accept") != "application/octet-stream" {
		t.Fatalf("Accept %q", f.calls[0].Header.Get("Accept"))
	}
}

func TestDownloadFileBytesKeepsTheDownloadLimit(t *testing.T) {
	f, _ := newFakeAPI(t, reply(200, "0123456789"))
	c, err := NewClient(WithAPIKey(testKey), WithBaseURL(f.server.URL), WithMaxDownloadBytes(4))
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.Sandboxes.DownloadFileBytes(context.Background(), tSbx, "/tmp/f")
	if !errors.Is(err, ErrResponseTooLarge) || got != nil {
		t.Fatalf("got %q, %v; want ErrResponseTooLarge", got, err)
	}
}

func TestWithArchiveOnlyForFiles(t *testing.T) {
	f, c := newFakeAPI(t)
	if _, err := c.Keys.GetCurrent(context.Background(), WithArchive("tar")); err == nil {
		t.Fatal("Keys.GetCurrent took WithArchive")
	}
	if err := c.Sandboxes.UploadFile(context.Background(), tSbx, "/w", nil, WithArchive("")); err == nil {
		t.Fatal(`WithArchive("") was accepted`)
	}
	if len(f.calls) != 0 {
		t.Fatalf("%d requests sent", len(f.calls))
	}
}
