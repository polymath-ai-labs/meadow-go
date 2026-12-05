package meadow

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// DefaultBaseURL is the address a client calls when neither [WithBaseURL] nor
// MEADOW_BASE_URL sets one.
const DefaultBaseURL = "https://api.usemeadow.ai"

const (
	defaultMaxRetries       = 2
	defaultTimeout          = 60 * time.Second
	defaultMaxResponseBytes = 32 << 20
	defaultMaxDownloadBytes = 2 << 30
	retryBaseDelay          = 500 * time.Millisecond
	maxRetryDelay           = 60 * time.Second
)

// credentialSpace is what [NewClient] trims from both ends of an API key or
// session token.
const credentialSpace = " \t\r\n"

// ErrNoAPIKey is returned by [NewClient] when no credential is set: no API key
// and no session token. A key or token of only spaces, tabs and line breaks
// counts as none.
var ErrNoAPIKey = errors.New("meadow: no API key: set MEADOW_API_KEY, or pass meadow.WithAPIKey or meadow.WithSessionToken")

// Client calls the Meadow API. It is safe for concurrent use. It holds no
// resources of its own beyond its [http.Client], so it needs no Close.
type Client struct {
	// Sandboxes creates, lists and deletes sandboxes, runs commands in them,
	// copies files to and from them, pauses them and takes snapshots.
	Sandboxes *SandboxesService
	// Snapshots lists, reads and deletes the snapshots of sandboxes.
	Snapshots *SnapshotsService
	// Volumes creates, lists and deletes volumes, storage that outlives a
	// sandbox.
	Volumes *VolumesService
	// Providers lists the sandbox providers and what each can do.
	Providers *ProvidersService
	// Files holds the file operations of a sandbox. [Sandbox.Files] holds
	// the same ones for one sandbox.
	Files *FilesService
	// Models lists the models a key can reach. Model calls use the
	// official OpenAI, Anthropic and Google SDKs: see [Client.OpenAIBaseURL].
	Models *ModelsService
	// Sidecars starts, stops, reads and runs commands in the sidecars of a
	// sandbox. [Sandbox.Sidecars] holds the same ones for one sandbox.
	Sidecars *SidecarsService
	// Code runs code in a sandbox's interpreter and manages its contexts.
	// [Sandbox.Code] holds the same ones for one sandbox.
	Code *CodeService
	// Recordings records the desktop of a sandbox. [Sandbox.Recordings]
	// holds the same ones for one sandbox.
	Recordings *RecordingsService
	// Accessibility reads and drives a sandbox's desktop through its
	// accessibility tree. [Sandbox.Accessibility] holds the same ones.
	Accessibility *AccessibilityService
	// Networks makes, lists and deletes private networks for sandboxes.
	Networks *NetworksService
	// EgressSecrets stores the header values a sandbox's outbound requests
	// get, without the sandbox seeing them.
	EgressSecrets *EgressSecretsService
	// MCPSecrets stores the keys of the MCP servers a sandbox's MCP gateway
	// calls.
	MCPSecrets *MCPSecretsService
	// ProviderTemplates lists and cleans up the templates Meadow built in
	// a provider account, and their tags.
	ProviderTemplates *ProviderTemplatesService
	// ProviderWebhooks makes and removes the receivers of a provider's
	// sandbox lifecycle webhooks.
	ProviderWebhooks *ProviderWebhooksService
	// Images builds and lists sandbox images and uploads build contexts.
	Images *ImagesService
	// Projects manages the projects of the account.
	Projects *ProjectsService
	// Keys mints, lists, updates and revokes Meadow API keys.
	Keys *KeysService
	// ProviderKeys stores and removes the provider credentials Meadow uses.
	ProviderKeys *ProviderKeysService
	// AgentCredentials stores the coding agent sign-ins a sandbox can start
	// with.
	AgentCredentials *AgentCredentialsService
	// Usage reports the usage and cost of the account.
	Usage *UsageService
	// Budgets sets and reads the spend budgets of the account and its projects.
	Budgets *BudgetsService
	// AuditLogs reads the audit log of the account.
	AuditLogs *AuditLogsService
	// Members lists the people of the account, changes their roles and
	// removes them. It needs a session token.
	Members *MembersService
	// Invites invites people to the account and accepts invites. Most of it
	// needs a session token.
	Invites *InvitesService
	// Me reads the signed-in person and their preferences. It needs a session
	// token.
	Me *MeService
	// AccessRequests asks for access to the private beta. It needs no key.
	AccessRequests *AccessRequestsService

	// credential is what the client sends as its bearer token: the API key, or
	// the session token of [WithSessionToken].
	credential   string
	apiKeySet    bool
	sessionToken string
	sessionSet   bool
	session      bool
	header       http.Header
	baseURL      string
	httpClient   *http.Client
	maxRetries   int
	timeout      time.Duration
	timeoutSet   bool
	userAgent    string
	baseDelay    time.Duration
	maxDelay     time.Duration
	insecure     bool

	maxResponseBytes int64
	maxDownloadBytes int64
	optErr           error
}

// Option configures a [Client]. Pass Options to [NewClient].
type Option func(*Client)

// WithAPIKey sets the API key. It overrides MEADOW_API_KEY.
func WithAPIKey(key string) Option { return func(c *Client) { c.credential, c.apiKeySet = key, true } }

// WithSessionToken makes the client call as a signed-in person: it sends the
// session token in place of an API key, in the same Authorization header. The
// people operations ([Client.Members], most of [Client.Invites] and
// [Client.Me]) need one: an API key gets 403 scope_missing there. With a
// session token MEADOW_API_KEY is not read. [NewClient] returns an error when
// [WithAPIKey] is passed too. An empty token passed here is no credential:
// MEADOW_API_KEY is still not read.
func WithSessionToken(token string) Option {
	return func(c *Client) { c.sessionToken, c.sessionSet = token, true }
}

// WithDefaultHeader adds a header to every call. A header set on the call
// with [WithHeader] replaces it, and it replaces any value the SDK would send
// itself, such as User-Agent. It cannot set Authorization: [NewClient] then
// returns an error.
func WithDefaultHeader(name, value string) Option {
	return func(c *Client) {
		if strings.EqualFold(strings.TrimSpace(name), "Authorization") {
			c.optErr = errors.New("meadow: WithDefaultHeader cannot set Authorization; the client sends its own key")
			return
		}
		if c.header == nil {
			c.header = http.Header{}
		}
		c.header.Set(name, value)
	}
}

// WithBaseURL sets the address of the API, with no /v1. It overrides
// MEADOW_BASE_URL. It must use https, except for a loopback host or with
// [WithAllowInsecureHTTP], and must have no user info, query or fragment. The
// base URL receives your key: set it only to a host you trust.
func WithBaseURL(url string) Option { return func(c *Client) { c.baseURL = url } }

// WithAllowInsecureHTTP allows an http base URL on a host that is not a
// loopback address. The key then travels in clear text.
func WithAllowInsecureHTTP() Option { return func(c *Client) { c.insecure = true } }

// WithHTTPClient sets the HTTP client. The client uses a copy of it whose
// CheckRedirect refuses every redirect, so the key and request bodies are
// never sent to another address. Its transport, timeout and cookie jar are
// kept.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.httpClient = hc
		}
	}
}

// WithMaxRetries sets how many times a call is retried after the first try.
// The default is 2, so a call is sent at most 3 times. 0 turns retries off.
// A value below 0 makes [NewClient] return an error.
func WithMaxRetries(n int) Option {
	return func(c *Client) {
		if n < 0 {
			c.optErr = errors.New("meadow: WithMaxRetries must be 0 or more")
			return
		}
		c.maxRetries = n
	}
}

// WithTimeout sets the deadline of a call, 60 seconds by default. One
// deadline covers the whole call: every try, the waits between retries and
// the read of the last byte of the response. A blocking command waits its
// own timeout plus 30 seconds, and a create with Wait its wait plus 30
// seconds. [ImagesService.CreateBuildContext] waits 10 minutes when
// WithTimeout is not given, and the timeout set here otherwise. Two calls
// are the exceptions: [SandboxesService.ExecStream] has no
// deadline of the SDK's own, as the command's timeout ends it, and
// [SandboxesService.DownloadFile] uses the timeout as the most time one Read
// may wait, so a large file can take as long as it keeps arriving.
// [WithRequestTimeout] changes it for one call. 0 or less turns the default
// deadline off, so only the context ends a call that has no deadline of its
// own. Cancel the context to end any call sooner.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) { c.timeout, c.timeoutSet = d, true }
}

// WithMaxResponseBytes sets the largest JSON response the client reads,
// counted after decompression: 32 MiB by default, at most 1 GiB. A larger
// response returns an error wrapping [ErrResponseTooLarge]. A value below 1
// or above 1 GiB makes [NewClient] return an error.
func WithMaxResponseBytes(n int64) Option {
	return func(c *Client) {
		if n < 1 || n > MaxResponseBytesLimit {
			c.optErr = errors.New("meadow: WithMaxResponseBytes must be from 1 to 1073741824")
			return
		}
		c.maxResponseBytes = n
	}
}

// WithMaxDownloadBytes sets the largest file [SandboxesService.DownloadFile]
// reads: 2 GiB by default, at most 1 TiB. Reading past it returns an error
// wrapping [ErrResponseTooLarge]. A value below 1 or above 1 TiB makes
// [NewClient] return an error.
func WithMaxDownloadBytes(n int64) Option {
	return func(c *Client) {
		if n < 1 || n > MaxDownloadBytesLimit {
			c.optErr = errors.New("meadow: WithMaxDownloadBytes must be from 1 to 1099511627776")
			return
		}
		c.maxDownloadBytes = n
	}
}

// The largest values [WithMaxResponseBytes] and [WithMaxDownloadBytes] take.
const (
	MaxResponseBytesLimit int64 = 1 << 30
	MaxDownloadBytesLimit int64 = 1 << 40
)

// NewClient returns a client. It needs one credential: an API key, from
// [WithAPIKey] or MEADOW_API_KEY, or a session token from [WithSessionToken].
// It trims spaces, tabs and line breaks from both ends of the credential, and
// returns an error for one with a line break or a NUL character inside.
// The base URL comes from [WithBaseURL] or MEADOW_BASE_URL, and is
// [DefaultBaseURL] when neither is set.
func NewClient(opts ...Option) (*Client, error) {
	c := &Client{
		credential: os.Getenv("MEADOW_API_KEY"),
		baseURL:    os.Getenv("MEADOW_BASE_URL"),
		httpClient: &http.Client{},
		maxRetries: defaultMaxRetries,
		timeout:    defaultTimeout,
		userAgent:  "meadow-go/" + Version,
		baseDelay:  retryBaseDelay,
		maxDelay:   maxRetryDelay,

		maxResponseBytes: defaultMaxResponseBytes,
		maxDownloadBytes: defaultMaxDownloadBytes,
	}
	for _, opt := range opts {
		opt(c)
	}
	if c.optErr != nil {
		return nil, c.optErr
	}
	// A key copied from a file or a terminal often ends in a line break.
	c.credential = strings.Trim(c.credential, credentialSpace)
	c.sessionToken = strings.Trim(c.sessionToken, credentialSpace)
	if c.sessionSet {
		switch {
		case c.sessionToken != "" && c.apiKeySet && c.credential != "":
			return nil, errors.New("meadow: pass WithAPIKey or WithSessionToken, not both")
		case c.sessionToken != "":
			c.credential, c.sessionToken, c.session = c.sessionToken, "", true
		default:
			// WithSessionToken("") is no credential. It never falls back to
			// MEADOW_API_KEY or to a WithAPIKey key, as in Python and Node.
			c.credential = ""
		}
	}
	if c.credential == "" {
		return nil, ErrNoAPIKey
	}
	if strings.ContainsAny(c.credential, "\r\n\x00") {
		// The message never holds the credential.
		if c.session {
			return nil, errors.New("meadow: the session token has a line break or a NUL character inside it")
		}
		return nil, errors.New("meadow: the API key has a line break or a NUL character inside it")
	}
	if c.baseURL == "" {
		c.baseURL = DefaultBaseURL
	}
	base, err := checkBaseURL(c.baseURL, c.insecure)
	if err != nil {
		return nil, err
	}
	c.baseURL = base
	refusing := *c.httpClient
	refusing.CheckRedirect = refuseRedirect
	refusing.Transport = redirectGuard{base: refusing.Transport}
	c.httpClient = &refusing
	c.Sandboxes = &SandboxesService{c: c}
	c.Snapshots = &SnapshotsService{c: c}
	c.Volumes = &VolumesService{c: c}
	c.Providers = &ProvidersService{c: c}
	c.Files = &FilesService{c: c}
	c.Models = &ModelsService{c: c}
	c.Sidecars = &SidecarsService{c: c}
	c.Code = &CodeService{c: c}
	c.Recordings = &RecordingsService{c: c}
	c.Accessibility = &AccessibilityService{c: c}
	c.Networks = &NetworksService{c: c}
	c.EgressSecrets = &EgressSecretsService{c: c}
	c.MCPSecrets = &MCPSecretsService{c: c}
	c.ProviderTemplates = &ProviderTemplatesService{c: c}
	c.ProviderWebhooks = &ProviderWebhooksService{c: c}
	c.AgentCredentials = &AgentCredentialsService{c: c}
	c.Images = &ImagesService{c: c}
	c.Projects = &ProjectsService{c: c}
	c.Keys = &KeysService{c: c}
	c.ProviderKeys = &ProviderKeysService{c: c}
	c.Usage = &UsageService{c: c}
	c.Budgets = &BudgetsService{c: c}
	c.AuditLogs = &AuditLogsService{c: c}
	c.Members = &MembersService{c: c}
	c.Invites = &InvitesService{c: c}
	c.Me = &MeService{c: c}
	c.AccessRequests = &AccessRequestsService{c: c}
	return c, nil
}

// BaseURL returns the address the client calls.
func (c *Client) BaseURL() string { return c.baseURL }

// String describes the client without its API key.
func (c Client) String() string {
	return fmt.Sprintf("meadow.Client{BaseURL: %q, APIKey: %q}", displayOrigin(c.baseURL), redacted)
}

// MarshalJSON writes the origin of the base URL only, never the key.
func (c Client) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]string{"base_url": displayOrigin(c.baseURL), "api_key": redacted})
}

// displayOrigin is the one way the client prints its base URL: scheme, host
// and port only, never a path, user info or query, which can hold a token.
func displayOrigin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "[unprintable]"
	}
	return (&url.URL{Scheme: u.Scheme, Host: u.Host}).String()
}

// GoString describes the client without its API key, for %#v.
func (c Client) GoString() string { return c.String() }

// Format prints the client without its API key, whatever the verb.
func (c Client) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, c.String()) }

func refuseRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// redirectOriginHeader carries scheme://host[:port] of a refused redirect, or
// "an unreadable location", from redirectGuard to the error.
const redirectOriginHeader = "X-Meadow-Sdk-Redirect-Origin"

// redirectGuard takes the Location header off every 3xx answer, so net/http
// neither parses nor follows it, and leaves only its origin. The raw value
// stays readable in Error.Header as Meadow-Sdk-Original-Location.
type redirectGuard struct{ base http.RoundTripper }

func (g redirectGuard) RoundTrip(r *http.Request) (*http.Response, error) {
	base := g.base
	if base == nil {
		base = http.DefaultTransport
	}
	resp, err := base.RoundTrip(r)
	if err != nil || resp.StatusCode < 300 || resp.StatusCode > 399 {
		return resp, err
	}
	loc := resp.Header.Get("Location")
	resp.Header.Del("Location")
	if loc != "" {
		resp.Header.Set("Meadow-Sdk-Original-Location", loc)
	}
	resp.Header.Set(redirectOriginHeader, redirectOrigin(r.URL, loc))
	return resp, nil
}

// redirectOrigin is scheme://host[:port] of loc resolved against base, never
// its user info, path or query. A Location that is empty, does not parse, or
// is not http or https is "an unreadable location".
func redirectOrigin(base *url.URL, loc string) string {
	const unreadable = "an unreadable location"
	if loc == "" || base == nil {
		return unreadable
	}
	u, err := base.Parse(loc)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return unreadable
	}
	return (&url.URL{Scheme: u.Scheme, Host: u.Host}).String()
}

// checkBaseURL returns the base URL with no trailing slash, or the rule it
// breaks.
func checkBaseURL(raw string, insecure bool) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", errors.New("meadow: base URL is not a valid URL")
	}
	switch {
	case u.User != nil || strings.Contains(u.Host, "@"):
		return "", errors.New("meadow: base URL must not include a user name or password; pass the key with WithAPIKey or MEADOW_API_KEY")
	case u.RawQuery != "" || u.ForceQuery:
		return "", errors.New("meadow: base URL must not include a query")
	case u.Fragment != "" || strings.Contains(raw, "#"):
		return "", errors.New("meadow: base URL must not include a fragment")
	case u.Host == "" || u.Opaque != "":
		return "", errors.New("meadow: base URL needs a scheme and a host, such as " + DefaultBaseURL)
	case u.Scheme == "https":
	case u.Scheme == "http" && (insecure || isLoopback(u.Hostname())):
	case u.Scheme == "http":
		return "", errors.New("meadow: base URL uses http, which sends the key in clear text; use https, a loopback host, or meadow.WithAllowInsecureHTTP()")
	default:
		return "", errors.New("meadow: base URL must use https")
	}
	return strings.TrimRight(u.String(), "/"), nil
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Ptr returns a pointer to v, for the optional fields of request types.
func Ptr[T any](v T) *T { return &v }
