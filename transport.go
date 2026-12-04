package meadow

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	codeServerRestarting    = "server_restarting"
	codeDatabaseUnavailable = "database_unavailable"
	noTimeout               = time.Duration(-1)
	// maxRetryAfterSeconds bounds a Retry-After before it becomes a
	// [time.Duration]. Any value above the client's 60 second ceiling is
	// returned as the error, so the bound only has to be finite.
	maxRetryAfterSeconds = 86400
)

// call is one API operation. build makes a fresh request for each try.
type call struct {
	// safe marks an operation that may be sent again after a 5xx or a lost
	// connection. A call past its deadline is never sent again.
	safe bool
	// public marks an operation that needs no credential: the request
	// carries no Authorization header.
	public bool
	// timeout is the deadline of the whole call: 0 is the client's timeout,
	// noTimeout is none. WithRequestTimeout replaces it.
	timeout time.Duration
	// ownDefault, when set, replaces the client's default deadline for this
	// call. WithTimeout and WithRequestTimeout replace it.
	ownDefault time.Duration
	// idle makes the timeout bound the wait for the answer and then each wait
	// inside a Read of the body, instead of the whole call. It is for a download, which can take longer
	// than any fixed deadline while its bytes keep coming.
	idle bool
	// files marks UploadFile and DownloadFile (which DownloadFileBytes
	// calls), the calls that take WithArchive.
	files bool
	// exec marks the calls that run a command, which take WithCheck, and
	// stream marks ExecStream, which also takes WithStdout and WithStderr.
	exec, stream bool
	build        func(server string) (*http.Request, error)
	accept       string
	opts         []RequestOption
}

// deadline is the SDK's own deadline of one call. It ends the call's context
// when it fires, and tells a timeout apart from the caller's cancel.
type deadline struct {
	ctx    context.Context
	cancel context.CancelFunc
	timer  *time.Timer
	d      time.Duration
	fired  atomic.Bool
}

func newDeadline(parent context.Context, d time.Duration) *deadline {
	ctx, cancel := context.WithCancel(parent)
	t := &deadline{ctx: ctx, cancel: cancel, d: d}
	if d > 0 {
		t.timer = time.AfterFunc(d, func() {
			t.fired.Store(true)
			cancel()
		})
	}
	return t
}

// arm restarts an idle deadline when a read starts.
func (t *deadline) arm() {
	if t.timer != nil && !t.fired.Load() {
		t.timer.Reset(t.d)
	}
}

// pause stops an idle deadline while the caller is not reading, so a slow
// consumer is never mistaken for a stalled server.
func (t *deadline) pause() {
	if t.timer != nil {
		t.timer.Stop()
	}
}

func (t *deadline) stop() {
	if t.timer != nil {
		t.timer.Stop()
	}
	t.cancel()
}

// timedOut reports whether the SDK's deadline ended the call, rather than
// the caller's context.
func (t *deadline) timedOut(parent context.Context) bool {
	return t.fired.Load() && parent.Err() == nil
}

// send runs the call with the retry rules of the SDK and returns a response
// with a 2xx status. One deadline covers every try, the waits between them
// and the read of the body; closing the body ends it. The caller closes the
// body.
func (c *Client) send(ctx context.Context, cl call) (*http.Response, error) {
	cfg := resolveOptions(cl.opts)
	if cfg.err != nil {
		return nil, cfg.err
	}
	if cfg.archive != "" && !cl.files {
		return nil, errors.New("meadow: WithArchive is only for UploadFile, DownloadFile and DownloadFileBytes")
	}
	if cfg.check && !cl.exec {
		return nil, errors.New("meadow: WithCheck is only for Exec and ExecStream")
	}
	if (cfg.onStdout != nil || cfg.onStderr != nil) && !cl.stream {
		return nil, errors.New("meadow: WithStdout and WithStderr are only for ExecStream")
	}
	timeout, maxRetries := c.limits(cl, cfg)
	dead := newDeadline(ctx, timeout)
	fail := func(err error) (*http.Response, error) {
		dead.stop()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if dead.timedOut(ctx) {
			return nil, newTimeoutError(context.DeadlineExceeded)
		}
		return nil, err
	}
	for attempt := 0; ; attempt++ {
		resp, req, err := c.try(ctx, dead, cl, cfg)
		canRetry := attempt < maxRetries
		var buildErr *buildError
		if errors.As(err, &buildErr) {
			dead.stop()
			return nil, err
		}
		if err != nil {
			retry := canRetry && (neverSent(err) || cl.safe)
			if !retry || ctx.Err() != nil || dead.timedOut(ctx) {
				return fail(err)
			}
			if err := sleep(dead.ctx, c.backoff(attempt)); err != nil {
				return fail(err)
			}
			continue
		}
		if cfg.requestID != nil {
			if id := resp.Header.Get("X-Request-Id"); id != "" {
				*cfg.requestID = id
			}
		}
		if resp.StatusCode < 300 {
			resp.Body = underDeadline(ctx, dead, resp.Body, cl.idle)
			return resp, nil
		}
		apiErr := newError(resp, c.secrets(c.sentValues(req)))
		_ = resp.Body.Close()
		if dead.timedOut(ctx) {
			return fail(apiErr)
		}
		if !canRetry || !retriesStatus(cl.safe, apiErr) {
			dead.stop()
			return nil, asFeatureDisabled(apiErr)
		}
		delay := c.backoff(attempt)
		if after, ok := parseRetryAfter(resp.Header.Get("Retry-After"), time.Now()); ok {
			if after > c.maxDelay {
				dead.stop()
				return nil, apiErr
			}
			delay = after
		}
		if err := sleep(dead.ctx, delay); err != nil {
			return fail(err)
		}
	}
}

// limits are the deadline and the retry count of one call: the call's own
// timeout or the client's, then the options of the call.
func (c *Client) limits(cl call, cfg requestConfig) (time.Duration, int) {
	timeout := cl.timeout
	if timeout == 0 {
		timeout = c.timeout
		if cl.ownDefault != 0 && !c.timeoutSet {
			timeout = cl.ownDefault
		}
	}
	if cfg.timeoutSet {
		timeout = cfg.timeout
	}
	maxRetries := c.maxRetries
	if cfg.maxRetriesSet {
		maxRetries = cfg.maxRetries
	}
	return timeout, maxRetries
}

// underDeadline keeps the read of a success body under the call's deadline.
// An idle call, a download, restarts the deadline at each Read instead.
func underDeadline(parent context.Context, dead *deadline, body io.ReadCloser, idle bool) io.ReadCloser {
	b := &cancelOnClose{ReadCloser: body, cancel: dead.stop, timedOut: func() bool { return dead.timedOut(parent) }}
	if idle {
		b.arm, b.pause = dead.arm, dead.pause
		dead.pause()
	}
	return b
}

// retriesStatus reports whether an error answer may be sent again: a 429
// always, a 5xx when the call is safe, and a 503 that says the server is
// restarting for any call.
func retriesStatus(safe bool, e *Error) bool {
	if e.StatusCode == http.StatusTooManyRequests {
		return true
	}
	if e.StatusCode < 500 {
		return false
	}
	if safe {
		return true
	}
	return e.StatusCode == http.StatusServiceUnavailable &&
		strings.EqualFold(e.Header.Get("X-Should-Retry"), "true") &&
		(e.Code == codeServerRestarting || e.Code == codeDatabaseUnavailable)
}

// try sends one request under the call's deadline. It returns the request it
// sent, so an error answer can hide what the request held.
func (c *Client) try(parent context.Context, dead *deadline, cl call, cfg requestConfig) (*http.Response, *http.Request, error) {
	req, err := cl.build(c.baseURL + "/")
	if err != nil {
		return nil, nil, &buildError{err: err}
	}
	req = req.WithContext(dead.ctx)
	// The builder set the Idempotency-Key of a create from its params, which
	// already include WithIdempotencyKey. A typed option wins over a header
	// of the same name.
	idempotency := req.Header.Get("Idempotency-Key")
	if idempotency == "" {
		idempotency = cfg.idempotencyKey
	}
	// Client headers, then call headers: each replaces what came before.
	for name, values := range c.header {
		req.Header[name] = slices.Clone(values)
	}
	for name, values := range cfg.header {
		req.Header[name] = values
	}
	if idempotency != "" {
		req.Header.Set("Idempotency-Key", idempotency)
	}
	req.Header.Del("Authorization")
	if !cl.public {
		req.Header.Set("Authorization", "Bearer "+c.credential)
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", c.userAgent)
	}
	accept := cl.accept
	if accept == "" {
		accept = "application/json"
	}
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		if dead.timedOut(parent) {
			return nil, req, newTimeoutError(err)
		}
		return nil, req, newConnectionError(err)
	}
	return resp, req, nil
}

type buildError struct{ err error }

func (e *buildError) Error() string { return "meadow: the request could not be built" }

func (e *buildError) Unwrap() error { return e.err }

// cancelOnClose ends the call's deadline when the body is closed. For a
// download, the idle deadline runs only while a Read waits: arm starts it
// and pause stops it. A read that fails after the deadline fired returns
// [context.DeadlineExceeded], so the reader reports a timeout.
type cancelOnClose struct {
	io.ReadCloser
	cancel   context.CancelFunc
	arm      func()
	pause    func()
	timedOut func() bool
}

func (b *cancelOnClose) Read(p []byte) (int, error) {
	if b.arm != nil {
		b.arm()
		defer b.pause()
	}
	n, err := b.ReadCloser.Read(p)
	if err != nil && !errors.Is(err, io.EOF) && b.timedOut != nil && b.timedOut() {
		return n, context.DeadlineExceeded
	}
	return n, err
}

func (b *cancelOnClose) Close() error {
	err := b.ReadCloser.Close()
	b.cancel()
	return err
}

func neverSent(err error) bool {
	var opErr *net.OpError
	return errors.As(err, &opErr) && opErr.Op == "dial"
}

func (c *Client) backoff(attempt int) time.Duration {
	delay := c.baseDelay << min(attempt, 16)
	if delay <= 0 {
		return 0
	}
	delay = min(delay, c.maxDelay)
	half := int64(delay / 2)
	if half == 0 {
		return delay
	}
	jitter, err := rand.Int(rand.Reader, big.NewInt(half))
	if err != nil {
		return delay
	}
	return time.Duration(half + jitter.Int64())
}

func parseRetryAfter(v string, now time.Time) (time.Duration, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, false
	}
	if secs, err := strconv.ParseFloat(v, 64); err == nil {
		if math.IsNaN(secs) || math.IsInf(secs, 0) || secs < 0 {
			return 0, false
		}
		secs = min(secs, maxRetryAfterSeconds)
		return time.Duration(secs * float64(time.Second)), true
	}
	if t, err := http.ParseTime(v); err == nil {
		return min(max(t.Sub(now), 0), maxRetryAfterSeconds*time.Second), true
	}
	return 0, false
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// callJSON sends cl and returns its JSON answer as a new T.
func callJSON[T any](ctx context.Context, c *Client, cl call) (*T, error) {
	var out T
	if err := c.doJSON(ctx, cl, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// callMaybeJSON is callJSON for an operation that answers either JSON or 204
// No Content. It returns nil and no error on a 204.
func callMaybeJSON[T any](ctx context.Context, c *Client, cl call) (*T, error) {
	resp, err := c.send(ctx, cl) //nolint:bodyclose // readJSON closes the body
	if err != nil {
		return nil, err
	}
	var out T
	decoded, err := c.readJSON(resp, &out)
	if err != nil || !decoded {
		return nil, err
	}
	return &out, nil
}

// callJSONHeader is callJSON that also returns the response headers, for a
// caller that quotes the x-request-id of a success, such as a create whose
// sandbox failed.
func callJSONHeader[T any](ctx context.Context, c *Client, cl call) (*T, http.Header, error) {
	resp, err := c.send(ctx, cl) //nolint:bodyclose // readJSON closes the body
	if err != nil {
		return nil, nil, err
	}
	var out T
	if _, err := c.readJSON(resp, &out); err != nil {
		return nil, nil, err
	}
	return &out, resp.Header, nil
}

// callBytes sends cl and returns its whole body, at most the client's
// response limit, for an answer that is not JSON, such as a PNG.
func callBytes(ctx context.Context, c *Client, cl call) ([]byte, error) {
	resp, err := c.send(ctx, cl)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := readBounded(resp.Body, c.maxResponseBytes)
	switch {
	case errors.Is(err, ErrResponseTooLarge):
		return nil, tooLarge("response", c.maxResponseBytes)
	case err != nil:
		return nil, readError(err)
	}
	return data, nil
}

// callList sends cl and returns the items of the {"data": [...]} list it
// answers, for a list that has no pages.
func callList[T any](ctx context.Context, c *Client, cl call) ([]T, error) {
	var out listEnvelope[T]
	err := c.doJSON(ctx, cl, &out)
	return out.Data, err
}

// doJSON sends cl and decodes its JSON answer into out. A nil out reads and
// drops the body.
func (c *Client) doJSON(ctx context.Context, cl call, out any) error {
	resp, err := c.send(ctx, cl) //nolint:bodyclose // readJSON closes the body
	if err != nil {
		return err
	}
	_, err = c.readJSON(resp, out)
	return err
}

// readJSON reads a success response and closes it. A 204, or a nil out,
// drains the body within the response limit. Otherwise the body is decoded
// into out. It reports whether the body was decoded. A failed or slow read
// is an error, never a success.
func (c *Client) readJSON(resp *http.Response, out any) (bool, error) {
	defer func() { _ = resp.Body.Close() }()
	data, err := readBounded(resp.Body, c.maxResponseBytes)
	switch {
	case errors.Is(err, ErrResponseTooLarge):
		return false, tooLarge("response", c.maxResponseBytes)
	case err != nil:
		return false, readError(err)
	case out == nil || resp.StatusCode == http.StatusNoContent:
		return false, nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return false, errors.New("meadow: the response is not the JSON the API describes")
	}
	return true, nil
}

func newIdempotencyKey() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// readBounded is the one reader of a whole response body. It reads at most
// limit bytes, counted after any decompression, and returns
// ErrResponseTooLarge, without reading further, when the body is longer.
// Its read errors are raw: callers translate them with readError.
func readBounded(r io.Reader, limit int64) ([]byte, error) {
	if limit <= 0 || limit == math.MaxInt64 {
		return nil, ErrResponseTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return data, err
	}
	if int64(len(data)) > limit {
		return data[:limit], ErrResponseTooLarge
	}
	return data, nil
}

// limitedBody is the one reader of a streamed download. It ends with an
// error once the body passes limit bytes and closes the connection, and it
// translates read and close errors with readError and closeError. It holds
// no key: its errors have fixed messages.
type limitedBody struct {
	body  io.ReadCloser
	left  int64
	limit int64
	what  string
	err   error
}

func newLimitedBody(body io.ReadCloser, limit int64, what string) io.ReadCloser {
	return &limitedBody{body: body, left: limit, limit: limit, what: what}
}

// Format prints the reader's limits and error, never the body.
func (b limitedBody) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprintf(f, "meadow.Download{Limit: %d, Left: %d, Err: %v}", b.limit, b.left, b.err)
}

func (b *limitedBody) Read(p []byte) (int, error) {
	if b.err != nil {
		return 0, b.err
	}
	if b.left <= 0 {
		var probe [1]byte
		n, err := b.body.Read(probe[:])
		if n > 0 {
			b.err = tooLarge(b.what, b.limit)
			_ = b.body.Close()
			return 0, b.err
		}
		return 0, b.translate(err)
	}
	if int64(len(p)) > b.left {
		p = p[:b.left]
	}
	n, err := b.body.Read(p)
	b.left -= int64(n)
	return n, b.translate(err)
}

func (b *limitedBody) translate(err error) error {
	if err == nil || errors.Is(err, io.EOF) {
		return err
	}
	b.err = readError(err)
	return b.err
}

// Close closes the body. A failed close returns the read error that came
// first, when there was one, and otherwise a [*ConnectionError].
func (b *limitedBody) Close() error {
	err := b.body.Close()
	switch {
	case err == nil:
		return nil
	case b.err != nil:
		return b.err
	default:
		return closeError(err)
	}
}
