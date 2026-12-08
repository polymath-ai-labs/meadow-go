package meadow

import (
	"errors"
	"net/http"
	"strings"
	"time"
)

// RequestOption configures one call. Every method takes any number of them
// after its own arguments:
//
//	key, err := client.Keys.Create(ctx, body, meadow.WithIdempotencyKey(myKey))
type RequestOption func(*requestConfig)

type requestConfig struct {
	idempotencyKey string
	header         http.Header
	timeout        time.Duration
	timeoutSet     bool
	maxRetries     int
	maxRetriesSet  bool
	requestID      *string
	archive        string
	err            error
}

func resolveOptions(opts []RequestOption) requestConfig {
	var cfg requestConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return cfg
}

// WithIdempotencyKey sets the Idempotency-Key header of the call. Use it to
// send a create again yourself after an error, with the same key, so the
// server does not make a second key, project, image, machine or background
// command. The SDK keeps the key the same across its own retries.
//
// A create takes the first key set of: IdempotencyKey in the params of
// [MachinesService.Create] and [ImagesService.Create], this option, and an
// Idempotency-Key header set with [WithHeader]. With none, it gets a random
// key, except on a client with a session token, which sends none.
func WithIdempotencyKey(key string) RequestOption {
	return func(c *requestConfig) { c.idempotencyKey = key }
}

// WithHeader adds a header to the call, replacing any value the SDK would
// send. It cannot set Authorization: the client sets it from its key, and
// the call returns an error before any request.
func WithHeader(name, value string) RequestOption {
	return func(c *requestConfig) {
		if strings.EqualFold(strings.TrimSpace(name), "Authorization") {
			c.err = errors.New("meadow: WithHeader cannot set Authorization; the client sends its own key")
			return
		}
		if c.header == nil {
			c.header = http.Header{}
		}
		c.header.Set(name, value)
	}
}

// WithRequestTimeout replaces the deadline of the call: [WithTimeout] for most
// calls, and the longer deadline a blocking command or a create with Wait
// gets. The deadline covers the whole call, every try, the waits between
// them and the read of the response. 0 or less means no deadline of the
// SDK's own: only the context ends the call. For
// [MachinesService.DownloadFile] it is the most time one Read of the file
// may wait.
func WithRequestTimeout(d time.Duration) RequestOption {
	return func(c *requestConfig) { c.timeout, c.timeoutSet = d, true }
}

// WithRequestMaxRetries replaces [WithMaxRetries] for the call. 0 sends it
// once. A call the SDK sends once anyway, such as running a command, is not
// retried after a 5xx or a timeout whatever n is. A value below 0 makes the
// call return an error before any request.
func WithRequestMaxRetries(n int) RequestOption {
	return func(c *requestConfig) {
		if n < 0 {
			c.err = errors.New("meadow: WithRequestMaxRetries must be 0 or more")
			return
		}
		c.maxRetries, c.maxRetriesSet = n, true
	}
}

// WithRequestID stores the x-request-id of the call's last response in dst,
// on a success and on an error answer. Quote it to support. It is left as it
// was when no response arrived. A list that fetches more pages stores the id
// of the page fetched last.
func WithRequestID(dst *string) RequestOption {
	return func(c *requestConfig) { c.requestID = dst }
}

// WithArchive sends or receives a directory as an archive, for
// [MachinesService.UploadFile], [MachinesService.DownloadFile],
// [MachinesService.DownloadFileBytes] and the same methods of [Machine].
// The API takes "tar": an uncompressed tar whose entries are relative to the
// path, with no top-level folder.
//
//	err := client.Machines.UploadFile(ctx, id, "/work", tarBytes, meadow.WithArchive("tar"))
//
// Any other method returns an error before it sends anything.
func WithArchive(format string) RequestOption {
	return func(c *requestConfig) {
		if format == "" {
			c.err = errors.New("meadow: WithArchive needs a format, such as \"tar\"")
			return
		}
		c.archive = format
	}
}

// archive returns the format set with WithArchive, or nil.
func archive[T ~string](opts []RequestOption) *T {
	if a := resolveOptions(opts).archive; a != "" {
		v := T(a)
		return &v
	}
	return nil
}

// idempotencyKey picks the Idempotency-Key of a create: the params value,
// then WithIdempotencyKey, then an Idempotency-Key set with WithHeader, then a
// random one. A client with a session token gets no random one, because the
// server refuses Idempotency-Key on a session (400 header_invalid): it
// returns nil, and a key the caller set is still sent as given.
func (c *Client) idempotencyKey(fromParams *string, opts []RequestOption) *string {
	if fromParams != nil {
		return fromParams
	}
	cfg := resolveOptions(opts)
	if k := cfg.idempotencyKey; k != "" {
		return &k
	}
	if k := cfg.header.Get("Idempotency-Key"); k != "" {
		return &k
	}
	if c.session {
		return nil
	}
	return Ptr(newIdempotencyKey())
}
