package meadow

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

const maxErrorBody = 1 << 20

// ErrResponseTooLarge is wrapped by the error a call returns when a response
// or a download is larger than the client allows ([WithMaxResponseBytes],
// [WithMaxDownloadBytes]).
var ErrResponseTooLarge = errors.New("meadow: response too large")

// Error is an error response from the API. Meadow writes every error outside
// the model routes in one envelope:
//
//	{"error":{"type":"not_found","code":"sandbox_not_found","message":"..."},"request_id":"req_..."}
//
// Branch on StatusCode and Code with [errors.As]:
//
//	var apiErr *meadow.Error
//	if errors.As(err, &apiErr) && apiErr.Code == "sandbox_not_running" { ... }
type Error struct {
	// StatusCode is the HTTP status. It is 0 on the error of an exec
	// stream's error event, which has no status of its own.
	StatusCode int `json:"status_code"`
	// Type is the class of the failure, such as "not_found" or "rate_limited".
	Type string `json:"type,omitempty"`
	// Code is the stable name of the failure, such as "sandbox_not_running".
	Code string `json:"code,omitempty"`
	// Param names the field, query parameter or header at fault, when there is one.
	Param string `json:"param,omitempty"`
	// Message is for people. It can change.
	Message string `json:"message,omitempty"`
	// RequestID is Meadow's id for the request. Quote it to support.
	RequestID string `json:"request_id,omitempty"`
	// Attempts lists the providers Meadow tried, when it tried any.
	Attempts []Attempt `json:"attempts,omitempty"`
	// ProviderStatus is the HTTP status a sandbox provider answered with on a
	// route that called the provider, or 0 when absent.
	ProviderStatus int `json:"provider_status,omitempty"`
	// ProviderCode is the provider error code paired with ProviderStatus,
	// sanitized as Code is, or empty when absent.
	ProviderCode string `json:"provider_code,omitempty"`
	// Hint says what to do about the failure, when the API sent one. It is
	// sanitized as Message is, and empty when the API sent none.
	Hint string `json:"hint,omitempty"`
	// DocsURL links to the docs page about the failure, when the API sent
	// one. Only an http or https URL is kept.
	DocsURL string `json:"docs_url,omitempty"`
	// Details holds the error's details object, when the API sent one, such
	// as the providers a create left out (details.excluded) with
	// no_eligible_provider. Each string in it is sanitized as Message is.
	Details map[string]any `json:"details,omitempty"`
	// Header holds the response headers. It is raw: fmt and encoding/json
	// leave it out.
	Header http.Header `json:"-"`
	// Body is the raw response body, at most 1 MiB. It is not sanitized, and
	// fmt and encoding/json leave it out: do not log it where a credential
	// must not appear.
	Body []byte `json:"-"`
}

// Type, Code, Param, Message and RequestID come from the server. Each is
// sanitized before it is stored: a value that is not a JSON string is
// dropped; the values the request sent (see sentValues), the client's key and
// anything shaped like a credential become [redacted]; control characters are
// escaped as \uXXXX; and the result is cut to 500 characters for Message and
// 128 for the others.

const (
	redacted       = "[redacted]"
	maxMessageRune = 500
	maxFieldRune   = 128
)

var credentialShapes = regexp.MustCompile(strings.Join([]string{
	`mdw_[A-Za-z0-9_-]{8,}`,
	`sk-ant-[A-Za-z0-9_-]{8,}`,
	`sk-(?:proj-)?[A-Za-z0-9_-]{16,}`,
	`Bearer\s+\S+`,
	`gh[pousr]_[A-Za-z0-9]{20,}`,
	`AKIA[0-9A-Z]{16}`,
	`AIza[0-9A-Za-z_-]{20,}`,
	`xai-[A-Za-z0-9]{16,}`,
	`ak-[A-Za-z0-9]{10,}`,
	`as-[A-Za-z0-9]{10,}`,
	`dtn_[A-Za-z0-9]{8,}`,
	`whsec_[A-Za-z0-9+/=_-]{8,}`,
	`-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*?(?:-----END [A-Z ]*PRIVATE KEY-----|$)`,
}, "|"))

// invalidParam is the error of a path parameter. It names the parameter and
// states the rule, never the value.
func invalidParam(name, rule string) error {
	return fmt.Errorf("%w: %s %s", ErrInvalidParam, name, rule)
}

// tooLarge is the error of a response or download past its limit.
func tooLarge(what string, limit int64) error {
	return fmt.Errorf("%w: %s larger than %d bytes", ErrResponseTooLarge, what, limit)
}

// sandboxEnded is the error of a wait on a sandbox that will not run. It does
// not name the sandbox.
func sandboxEnded(status SandboxStatus, reason *SandboxFailureReason, secrets []string) error {
	text := "the sandbox is " + string(status)
	if reason != nil {
		text += ": " + string(*reason)
	}
	return fmt.Errorf("meadow: %s", sanitize(text, secrets, maxMessageRune))
}

// sandboxWaitEnded is the error of a wait for a sandbox to run that ended
// while the sandbox was still creating.
func sandboxWaitEnded() error {
	return errors.New("meadow: the sandbox was still creating when the wait ended")
}

// snapshotEnded is the error of a wait on a snapshot that will not become
// ready. It does not name the snapshot.
func snapshotEnded(status string, detail *string, secrets []string) error {
	text := "the snapshot is " + status
	if detail != nil && *detail != "" {
		text += ": " + *detail
	}
	return fmt.Errorf("meadow: %s", sanitize(text, secrets, maxMessageRune))
}

// snapshotWaitEnded is the error of a wait for a snapshot that ended while
// the snapshot was not yet ready.
func snapshotWaitEnded() error {
	return errors.New("meadow: the snapshot was not ready when the wait ended")
}

// readError translates a failed read of a response body: past the call's
// deadline it is a [*TimeoutError], otherwise a [*ConnectionError]. Both
// print a fixed message; the raw cause is reached only through Unwrap.
func readError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return newTimeoutError(err)
	}
	return newConnectionError(err)
}

// closeError translates a failed Close of a response body into a
// [*ConnectionError] with a fixed message.
func closeError(err error) error {
	return &ConnectionError{Err: err, msg: msgCloseFailed}
}

// safeAttempts sanitizes every string of every attempt.
func safeAttempts(attempts []Attempt, secrets []string) []Attempt {
	if attempts == nil {
		return nil
	}
	out := make([]Attempt, len(attempts))
	for i, a := range attempts {
		a.Provider = ProviderSlug(sanitize(string(a.Provider), secrets, maxFieldRune))
		a.Outcome = AttemptOutcome(sanitize(string(a.Outcome), secrets, maxFieldRune))
		if a.Reason != nil {
			a.Reason = Ptr(AttemptReason(sanitize(string(*a.Reason), secrets, maxFieldRune)))
		}
		if a.Detail != nil {
			a.Detail = Ptr(sanitize(*a.Detail, secrets, maxMessageRune))
		}
		if a.SpendCode != nil {
			a.SpendCode = Ptr(AttemptSpendCode(sanitize(string(*a.SpendCode), secrets, maxFieldRune)))
		}
		if a.Model != nil {
			a.Model = Ptr(sanitize(*a.Model, secrets, maxFieldRune))
		}
		if a.ProviderCode != nil {
			a.ProviderCode = Ptr(sanitize(*a.ProviderCode, secrets, maxFieldRune))
		}
		if a.ProviderKey != nil {
			a.ProviderKey = Ptr(sanitize(*a.ProviderKey, secrets, maxFieldRune))
		}
		if a.ProviderKeyID != nil {
			a.ProviderKeyID = Ptr(sanitize(*a.ProviderKeyID, secrets, maxFieldRune))
		}
		if a.ProviderKeyName != nil {
			a.ProviderKeyName = Ptr(sanitize(*a.ProviderKeyName, secrets, maxFieldRune))
		}
		if a.ProviderRequestID != nil {
			a.ProviderRequestID = Ptr(sanitize(*a.ProviderRequestID, secrets, maxFieldRune))
		}
		out[i] = a
	}
	return out
}

// sanitize hides, in this order, every value in secrets (longest first: the
// values the request sent, then the client's key) and every credential shape
// in a server string. Then it escapes the control characters and cuts the
// result to limit characters.
func sanitize(s string, secrets []string, limit int) string {
	for _, secret := range secrets {
		if secret != "" {
			s = strings.ReplaceAll(s, secret, redacted)
		}
	}
	s = credentialShapes.ReplaceAllString(s, redacted)
	var b strings.Builder
	for _, r := range s {
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) {
			fmt.Fprintf(&b, `\u%04x`, r)
			continue
		}
		b.WriteRune(r)
	}
	s = b.String()
	if r := []rune(s); len(r) > limit {
		s = string(r[:limit]) + "..."
	}
	return s
}

// errorFields fills the displayed fields of e from a Meadow error envelope.
// A field that is not a JSON string stays empty.
func (e *Error) errorFields(data []byte, secrets []string) bool {
	var env struct {
		Error     map[string]json.RawMessage `json:"error"`
		RequestID json.RawMessage            `json:"request_id"`
	}
	if json.Unmarshal(data, &env) != nil || env.Error == nil {
		return false
	}
	text := func(raw json.RawMessage, limit int) string {
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return ""
		}
		return sanitize(s, secrets, limit)
	}
	e.Type = text(env.Error["type"], maxFieldRune)
	e.Code = text(env.Error["code"], maxFieldRune)
	e.Param = text(env.Error["param"], maxFieldRune)
	e.Message = text(env.Error["message"], maxMessageRune)
	e.Hint = text(env.Error["hint"], maxMessageRune)
	e.DocsURL = docsURL(text(env.Error["docs_url"], maxMessageRune))
	var providerStatus int
	if raw, ok := env.Error["provider_status"]; ok && json.Unmarshal(raw, &providerStatus) == nil && providerStatus > 0 {
		e.ProviderStatus = providerStatus
	}
	e.ProviderCode = text(env.Error["provider_code"], maxFieldRune)
	if id := text(env.RequestID, maxFieldRune); id != "" {
		e.RequestID = id
	}
	var attempts []Attempt
	if raw, ok := env.Error["attempts"]; ok && json.Unmarshal(raw, &attempts) == nil {
		e.Attempts = safeAttempts(attempts, secrets)
	}
	var details map[string]any
	if raw, ok := env.Error["details"]; ok && json.Unmarshal(raw, &details) == nil && len(details) > 0 {
		e.Details, _ = safeDetails(details, secrets).(map[string]any)
	}
	return true
}

// docsURL keeps an absolute http or https link with no user info, and drops
// anything else, so the error text never carries another kind of value.
func docsURL(s string) string {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil ||
		strings.ContainsAny(s, " \t\n") || strings.Contains(s, redacted) {
		return ""
	}
	return s
}

// safeDetails sanitizes every string inside a details value, keys included.
func safeDetails(v any, secrets []string) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, inner := range t {
			out[sanitize(k, secrets, maxFieldRune)] = safeDetails(inner, secrets)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, inner := range t {
			out[i] = safeDetails(inner, secrets)
		}
		return out
	case string:
		return sanitize(t, secrets, maxMessageRune)
	default:
		return t
	}
}

// detailsText is the compact JSON of sanitized details, cut to
// maxMessageRune characters.
func detailsText(details map[string]any) string {
	raw, err := json.Marshal(details)
	if err != nil {
		return ""
	}
	return sanitize(string(raw), nil, maxMessageRune)
}

// Format prints the sanitized fields only, never Header or Body. It has a
// value receiver, so an Error and a *Error print the same.
func (e Error) Format(f fmt.State, verb rune) {
	if verb == 'v' && (f.Flag('+') || f.Flag('#')) {
		_, _ = fmt.Fprintf(f, "meadow.Error{StatusCode: %d, Type: %q, Code: %q, Param: %q, Message: %q, ProviderStatus: %d, ProviderCode: %q, Hint: %q, DocsURL: %q, RequestID: %q, Attempts: %d, Details: %s}",
			e.StatusCode, e.Type, e.Code, e.Param, e.Message, e.ProviderStatus, e.ProviderCode, e.Hint, e.DocsURL, e.RequestID, len(e.Attempts), detailsText(e.Details))
		return
	}
	_, _ = io.WriteString(f, e.Error())
}

// GoString prints the sanitized fields only, never Header or Body.
func (e Error) GoString() string { return fmt.Sprintf("%#v", e) }

// String prints the sanitized fields only, never Header or Body.
func (e Error) String() string { return e.Error() }

// MarshalJSON writes the sanitized fields, attempts and details, never
// Header or Body.
func (e Error) MarshalJSON() ([]byte, error) {
	type safe struct {
		StatusCode     int            `json:"status_code"`
		Type           string         `json:"type,omitempty"`
		Code           string         `json:"code,omitempty"`
		Param          string         `json:"param,omitempty"`
		Message        string         `json:"message,omitempty"`
		ProviderStatus int            `json:"provider_status,omitempty"`
		ProviderCode   string         `json:"provider_code,omitempty"`
		Hint           string         `json:"hint,omitempty"`
		DocsURL        string         `json:"docs_url,omitempty"`
		RequestID      string         `json:"request_id,omitempty"`
		Attempts       []Attempt      `json:"attempts,omitempty"`
		Details        map[string]any `json:"details,omitempty"`
	}
	var details map[string]any
	if e.Details != nil {
		details, _ = safeDetails(e.Details, nil).(map[string]any)
	}
	return json.Marshal(safe{e.StatusCode, e.Type, e.Code, e.Param, e.Message, e.ProviderStatus, e.ProviderCode, e.Hint, e.DocsURL, e.RequestID, safeAttempts(e.Attempts, nil), details})
}

// Error returns the status, the code, the message, the details, hint and
// docs link when there are any, and the request id, such as
// "404 sandbox_not_found: no such sandbox (request_id: req_123)". An error
// with no status, from an exec stream's error event, starts at the code.
func (e *Error) Error() string {
	var head []string
	if e.StatusCode != 0 {
		head = append(head, strconv.Itoa(e.StatusCode))
	}
	if e.Code != "" {
		head = append(head, e.Code)
	}
	message := e.Message
	if message == "" {
		message = "(no message)"
	}
	var b strings.Builder
	if len(head) > 0 {
		b.WriteString(strings.Join(head, " ") + ": ")
	}
	b.WriteString(message)
	if len(e.Details) > 0 {
		b.WriteString(" details: " + detailsText(e.Details))
	}
	if e.Hint != "" {
		b.WriteString(" hint: " + e.Hint)
	}
	if e.DocsURL != "" {
		b.WriteString(" docs: " + e.DocsURL)
	}
	if e.RequestID != "" {
		b.WriteString(" (request_id: " + e.RequestID + ")")
	}
	return b.String()
}

// newError reads an error answer. secrets are the values the request sent
// and the client's key, longest first (Client.secrets).
func newError(resp *http.Response, secrets []string) *Error {
	body, _ := readBounded(resp.Body, maxErrorBody)
	e := &Error{
		StatusCode: resp.StatusCode,
		Header:     resp.Header,
		Body:       body,
		RequestID:  sanitize(resp.Header.Get("X-Request-Id"), secrets, maxFieldRune),
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		e.Type, e.Code = "redirect", "redirect_not_followed"
		e.Message = sanitize(fmt.Sprintf("Meadow answered with a redirect (%d) to %s; redirects are not followed",
			resp.StatusCode, locationOrigin(resp)), secrets, maxMessageRune)
		return e
	}
	// A body that is not Meadow's error envelope, such as a proxy's page,
	// gives its text as the message.
	if !e.errorFields(body, secrets) {
		e.Message = sanitize(strings.TrimSpace(string(body)), secrets, maxMessageRune)
	}
	return e
}

// locationOrigin is the origin redirectGuard left on a refused redirect. The
// caller sanitizes the message it goes into.
func locationOrigin(resp *http.Response) string {
	if origin := resp.Header.Get(redirectOriginHeader); origin != "" {
		return origin
	}
	var base *url.URL
	if resp.Request != nil {
		base = resp.Request.URL
	}
	return redirectOrigin(base, resp.Header.Get("Location"))
}

func statusIs(err error, match func(int) bool) bool {
	var e *Error
	return errors.As(err, &e) && match(e.StatusCode)
}

// IsBadRequest reports whether err is a 400 from the API.
func IsBadRequest(err error) bool { return statusIs(err, func(s int) bool { return s == 400 }) }

// IsAuthentication reports whether err is a 401: the key is missing, unknown,
// revoked or expired.
func IsAuthentication(err error) bool { return statusIs(err, func(s int) bool { return s == 401 }) }

// IsPermissionDenied reports whether err is a 403: the key lacks a scope, a
// limit is used up, or the project is locked.
func IsPermissionDenied(err error) bool { return statusIs(err, func(s int) bool { return s == 403 }) }

// IsNotFound reports whether err is a 404.
func IsNotFound(err error) bool { return statusIs(err, func(s int) bool { return s == 404 }) }

// IsConflict reports whether err is a 409: the current state refuses the
// request, such as a command sent to a sandbox that is not running.
func IsConflict(err error) bool { return statusIs(err, func(s int) bool { return s == 409 }) }

// IsUnprocessable reports whether err is a 422: no stored provider key can
// serve the request.
func IsUnprocessable(err error) bool { return statusIs(err, func(s int) bool { return s == 422 }) }

// IsRateLimited reports whether err is a 429.
func IsRateLimited(err error) bool { return statusIs(err, func(s int) bool { return s == 429 }) }

// IsInternalServer reports whether err is a 5xx.
func IsInternalServer(err error) bool { return statusIs(err, func(s int) bool { return s >= 500 }) }

// The fixed messages of the transport errors. None of them includes the
// cause, which a custom transport or a proxy can fill with a header, a key or
// a request body.
const (
	msgConnectionFailed = "meadow: connection failed"
	msgConnectionReset  = "meadow: connection reset"
	msgCloseFailed      = "meadow: closing the connection failed"
	msgTimedOut         = "meadow: request timed out"
)

// ConnectionError is returned when no response arrived: the connection could
// not be opened ("connection failed") or was lost ("connection reset"), or
// closing a response failed. Error and fmt print that fixed message only.
// Err is the raw cause, unsanitized: [errors.Is] and [errors.As] reach it
// through Unwrap. Do not log Err where a credential must not appear.
type ConnectionError struct {
	Err error
	msg string
}

func newConnectionError(err error) *ConnectionError {
	if connectFailed(err) {
		return &ConnectionError{Err: err, msg: msgConnectionFailed}
	}
	return &ConnectionError{Err: err, msg: msgConnectionReset}
}

// connectFailed reports whether err happened before a connection was open:
// a failed dial or a failed TLS handshake.
func connectFailed(err error) bool {
	var (
		recordErr   tls.RecordHeaderError
		verifyErr   *tls.CertificateVerificationError
		authorityEr x509.UnknownAuthorityError
		hostnameErr x509.HostnameError
	)
	return neverSent(err) || errors.As(err, &recordErr) || errors.As(err, &verifyErr) ||
		errors.As(err, &authorityEr) || errors.As(err, &hostnameErr)
}

// Error returns the fixed message, never the cause.
func (e *ConnectionError) Error() string {
	if e.msg == "" {
		return msgConnectionFailed
	}
	return e.msg
}

// Unwrap returns the raw cause.
func (e *ConnectionError) Unwrap() error { return e.Err }

// Format prints what Error returns, whatever the verb.
func (e ConnectionError) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, e.Error()) }

// MarshalJSON writes the fixed message only, never the raw cause.
func (e ConnectionError) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]string{"type": "connection_error", "message": e.Error()})
}

// TimeoutError is returned when a call runs past its deadline
// ([WithTimeout], [WithRequestTimeout]), which covers every try and the read
// of the last byte of the response, and when a Read of a download waits
// longer than the timeout. Error and fmt print "meadow: request timed out"
// only. Err is the raw cause, unsanitized, as for [ConnectionError].
type TimeoutError struct {
	Err error
}

func newTimeoutError(err error) *TimeoutError {
	return &TimeoutError{Err: err}
}

// Error returns "meadow: request timed out", never the cause.
func (e *TimeoutError) Error() string { return msgTimedOut }

// Unwrap returns the raw cause.
func (e *TimeoutError) Unwrap() error { return e.Err }

// Format prints what Error returns, whatever the verb.
func (e TimeoutError) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, e.Error()) }

// MarshalJSON writes the fixed message only, never the raw cause.
func (e TimeoutError) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]string{"type": "timeout_error", "message": e.Error()})
}

// ExitError is the error of a command run with [WithCheck] that exited with
// a code other than 0. fmt and Error print the exit code and the length of
// each output, never the output itself, which can hold secrets: read Stdout
// and Stderr for it.
type ExitError struct {
	// ExitCode is the command's exit code, from 1 to 255.
	ExitCode int
	// TimedOut is true when the command was killed at its timeout.
	TimedOut bool
	// Stdout is what the command wrote to stdout, up to 4 MiB.
	Stdout string
	// Stderr is what the command wrote to stderr, up to 4 MiB.
	Stderr string
	// StdoutTruncated is true when Stdout holds only the first 4 MiB.
	StdoutTruncated bool
	// StderrTruncated is true when Stderr holds only the first 4 MiB.
	StderrTruncated bool
}

// Error returns the exit code and the size of each output, such as
// "meadow: the command exited with code 2 (stdout: 0 bytes, stderr: 31
// bytes)".
func (e *ExitError) Error() string {
	how := "exited with code " + strconv.Itoa(e.ExitCode)
	if e.TimedOut {
		how = "timed out, exit code " + strconv.Itoa(e.ExitCode)
	}
	return fmt.Sprintf("meadow: the command %s (stdout: %d bytes, stderr: %d bytes)", how, len(e.Stdout), len(e.Stderr))
}

// Format prints what Error returns, whatever the verb.
func (e ExitError) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, e.Error()) }

// MarshalJSON writes the exit code and the size of each output, never the
// output itself.
func (e ExitError) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]any{
		"type": "exit_error", "exit_code": e.ExitCode, "timed_out": e.TimedOut,
		"stdout_bytes": len(e.Stdout), "stderr_bytes": len(e.Stderr),
	})
}

// StreamError is returned by [ExecStream.Err] when a stream ends with an
// error event, or ends with no exit event.
//
// The stream's response was a 200, and an error event carries no status of
// its own, so Err.StatusCode is 0 and [IsInternalServer], [IsNotFound] and
// the other status helpers report false. Branch on Err.Type and Err.Code.
type StreamError struct {
	// Message says what happened.
	Message string
	// Err is the error the server sent in the stream, when it sent one.
	Err *Error
}

// Format prints what Error returns, whatever the verb.
func (e StreamError) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, e.Error()) }

// MarshalJSON writes what Error returns, never the raw body of the event.
func (e StreamError) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]string{"type": "stream_error", "message": e.Error()})
}

// Error returns the sanitized error the server sent, or the message.
func (e *StreamError) Error() string {
	if e.Err != nil {
		return "meadow: exec stream: " + e.Err.Error()
	}
	return "meadow: exec stream: " + e.Message
}

// Unwrap returns the error the server sent, when it sent one. It returns a
// nil error, not a nil *Error, when there is none.
func (e *StreamError) Unwrap() error {
	if e.Err == nil {
		return nil
	}
	return e.Err
}

// SandboxFailedError is returned when a sandbox ends as failed: by
// [SandboxesService.Create] when the answer holds a failed sandbox, by
// [SandboxesService.WaitRunning] when the sandbox it waits on fails, and by
// [SandboxesService.CreateBatch] when any copy failed or could not be
// created. Match it with [errors.As]:
//
//	var failed *meadow.SandboxFailedError
//	if errors.As(err, &failed) { log.Println(failed.Code, failed.RequestID) }
//
// Every string in it comes from the server and is sanitized as the fields of
// [Error] are.
type SandboxFailedError struct {
	// SandboxID is the id of the sandbox that failed. In a batch it is the
	// first copy that failed, and empty when that copy was never created.
	SandboxID string `json:"sandbox_id,omitempty"`
	// Code is the sandbox's failure_reason, such as "image_pull_failed".
	// For a batch copy that was never created it is that copy's error code.
	Code string `json:"code,omitempty"`
	// Message is the error message of a batch copy that was never created.
	Message string `json:"message,omitempty"`
	// RequestID is the x-request-id of the response that showed the failure.
	RequestID string `json:"request_id,omitempty"`
	// SpendCode is the spend_code of the first attempt that has one, such as
	// "key_spend_limit_exceeded" or "budget_exceeded": the spend check that
	// left a macOS sandbox with no Mac to run on.
	SpendCode string `json:"spend_code,omitempty"`
	// Attempts lists the providers Meadow tried for the failed sandbox.
	Attempts []Attempt `json:"attempts,omitempty"`
	// Failed counts the copies of a batch that failed: 1 outside a batch.
	Failed int `json:"failed"`
	// StartedIDs lists, for a batch, the copies that were created and did not
	// fail. They are still yours: delete them with [SandboxesService.Delete]
	// when you do not want them.
	StartedIDs []string `json:"started_ids,omitempty"`
}

// newSandboxFailedError builds the error of a failed sandbox from its object
// and the x-request-id of the answer that showed it.
func newSandboxFailedError(sb SandboxObject, requestID string, secrets []string) *SandboxFailedError {
	e := &SandboxFailedError{
		SandboxID: sanitize(sb.ID, secrets, maxFieldRune),
		RequestID: sanitize(requestID, secrets, maxFieldRune),
		Failed:    1,
	}
	if sb.FailureReason != nil {
		e.Code = sanitize(string(*sb.FailureReason), secrets, maxFieldRune)
	}
	if sb.Attempts != nil {
		e.Attempts = safeAttempts(*sb.Attempts, secrets)
		for _, a := range e.Attempts {
			if a.SpendCode != nil && *a.SpendCode != "" {
				e.SpendCode = string(*a.SpendCode)
				break
			}
		}
	}
	return e
}

// newBatchItemError builds the error of a batch copy that was never created.
func newBatchItemError(item SandboxBatchError, requestID string, secrets []string) *SandboxFailedError {
	return &SandboxFailedError{
		Code:      sanitize(item.Code, secrets, maxFieldRune),
		Message:   sanitize(item.Message, secrets, maxMessageRune),
		RequestID: sanitize(requestID, secrets, maxFieldRune),
		Failed:    1,
	}
}

// Error returns, for example, "meadow: sandbox sbx_123 failed:
// image_pull_failed (request id req_456): daytona: the image was not found".
func (e *SandboxFailedError) Error() string {
	var b strings.Builder
	b.WriteString("meadow: ")
	if e.Failed > 1 {
		b.WriteString(strconv.Itoa(e.Failed) + " sandboxes of the batch failed; first: ")
	}
	b.WriteString("sandbox ")
	if e.SandboxID != "" {
		b.WriteString(e.SandboxID + " ")
	}
	b.WriteString("failed")
	if e.Code != "" {
		b.WriteString(": " + e.Code)
	}
	if e.SpendCode != "" {
		b.WriteString(" (spend code " + e.SpendCode + ")")
	}
	if e.RequestID != "" {
		b.WriteString(" (request id " + e.RequestID + ")")
	}
	var details []string
	if e.Message != "" {
		details = append(details, e.Message)
	}
	for _, a := range e.Attempts {
		text := string(a.Outcome)
		switch {
		case a.Detail != nil && *a.Detail != "":
			text = *a.Detail
		case a.Reason != nil && *a.Reason != "":
			text = string(*a.Reason)
		}
		details = append(details, string(a.Provider)+": "+text)
	}
	if len(details) > 0 {
		b.WriteString(": " + strings.Join(details, "; "))
	}
	if len(e.StartedIDs) > 0 {
		b.WriteString(" (" + strconv.Itoa(len(e.StartedIDs)) + " other copies started: " + strings.Join(e.StartedIDs, ", ") + ")")
	}
	return b.String()
}

// Format prints what Error returns, whatever the verb.
func (e SandboxFailedError) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, e.Error()) }

// MarshalJSON writes the sanitized fields and attempts.
func (e SandboxFailedError) MarshalJSON() ([]byte, error) {
	type safe SandboxFailedError
	out := safe(e)
	out.Attempts = safeAttempts(e.Attempts, nil)
	return json.Marshal(out)
}

// FeatureDisabledError is returned for a 403 feature_disabled: a feature
// flag the call needs is off for the account or project, such as
// "provider-blaxel" or "desktop-stream". Match it with [errors.As]:
//
//	var off *meadow.FeatureDisabledError
//	if errors.As(err, &off) { log.Println("turned off:", off.Feature) }
//
// Its Err is the [*Error] of the response, so [errors.As] to *Error,
// [IsPermissionDenied] and the other status helpers still match it.
// [Client.Keys] GetCurrent returns the flags in Features.
type FeatureDisabledError struct {
	// Feature is the key of the flag that is off, from details.feature, or
	// from the message when details has none.
	Feature string
	// Err is the 403 the API sent.
	Err *Error
}

// featureText finds "(feature name)" at the end of a message.
var featureText = regexp.MustCompile(`\(feature ([A-Za-z0-9._-]+)\)`)

// asFeatureDisabled returns e as a [*FeatureDisabledError] when its code is
// feature_disabled, and e itself otherwise.
func asFeatureDisabled(e *Error) error {
	if e.Code != "feature_disabled" {
		return e
	}
	feature, _ := e.Details["feature"].(string)
	if feature == "" {
		if m := featureText.FindStringSubmatch(e.Message); m != nil {
			feature = m[1]
		}
	}
	return &FeatureDisabledError{Feature: sanitize(feature, nil, maxFieldRune), Err: e}
}

// Error names the feature, then gives the text of the 403, such as
// "meadow: feature provider-blaxel is turned off: 403 feature_disabled:
// ... (request_id: req_123)".
func (e *FeatureDisabledError) Error() string {
	head := "meadow: a feature is turned off: "
	if e.Feature != "" {
		head = "meadow: feature " + e.Feature + " is turned off: "
	}
	if e.Err == nil {
		return strings.TrimSuffix(head, ": ")
	}
	return head + e.Err.Error()
}

// Unwrap returns the 403 as an [*Error], or nil when there is none.
func (e *FeatureDisabledError) Unwrap() error {
	if e.Err == nil {
		return nil
	}
	return e.Err
}

// Format prints what Error returns, whatever the verb.
func (e FeatureDisabledError) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, e.Error()) }

// MarshalJSON writes the feature and the sanitized 403.
func (e FeatureDisabledError) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Feature string `json:"feature,omitempty"`
		Err     *Error `json:"error,omitempty"`
	}{e.Feature, e.Err})
}
