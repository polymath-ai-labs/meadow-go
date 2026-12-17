package meadow

import (
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"slices"
	"strings"
)

// An answer from the server can echo what the request sent: a provider key, a
// registry password, an environment value. Before anything else, the
// sanitizer hides every such value of the request that the answer is for.
// It matches exact text only. A secret the request did not send still
// depends on the credential shapes in errors.go.
const (
	// minSentLength is the length from which a value of the request is hidden.
	minSentLength = 8
	// minSecretLength is the length from which a value under one of
	// secretFields is hidden.
	minSecretLength = 4
	// maxSentScan bounds the request body read again to list its values.
	maxSentScan = 1 << 20
)

// secretFields are the JSON fields whose value, or whose object's values, is
// a credential: provider key credentials, a registry password or cloud key,
// environment values, a webhook secret, a machine or egress secret value, an
// agent sign-in, a Modal token, a proxy URL or inline MCP credentials.
var secretFields = map[string]bool{
	"credentials": true, "password": true, "env": true, "secret": true,
	"private_key": true, "webhook_secret": true, "token": true, "api_key": true,
	"credential": true, "token_id": true, "token_secret": true,
	"value": true, "aws_secret_access_key": true, "gcp_service_account_json": true,
	"outbound_proxy_url": true, "mcp": true, "code": true,
}

// fixedHeaders are the request headers the SDK sets to public values, and
// Authorization, whose key the client hides itself.
var fixedHeaders = map[string]bool{
	"Accept": true, "Authorization": true, "Content-Length": true, "Content-Type": true, "User-Agent": true,
}

// requestValues are the values a request sent, kept to hide them in a later
// answer. fmt prints their count only.
type requestValues []string

// Format prints the number of values, never the values.
func (v requestValues) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprintf(f, "[%d request values hidden]", len(v))
}

// sentValues lists what req sent that an answer could echo: header values,
// except fixedHeaders; query values; and the strings of a JSON body. A value
// that holds the client's key is left out, since the client hides the key
// itself, so the list never holds the key.
func (c *Client) sentValues(req *http.Request) requestValues {
	var out requestValues
	for name, values := range req.Header {
		if fixedHeaders[http.CanonicalHeaderKey(name)] {
			continue
		}
		for _, v := range values {
			out = c.keep(out, v, minSentLength)
		}
	}
	for _, values := range req.URL.Query() {
		for _, v := range values {
			out = c.keep(out, v, minSentLength)
		}
	}
	if req.GetBody == nil || !isJSON(req.Header.Get("Content-Type")) {
		return out
	}
	body, err := req.GetBody()
	if err != nil {
		return out
	}
	data, err := readBounded(body, maxSentScan)
	_ = body.Close()
	if err != nil {
		return out
	}
	return append(out, c.jsonValues(data)...)
}

// jsonValues lists the strings of a JSON document: every string from
// minSentLength, and every string under one of secretFields from
// minSecretLength.
func (c *Client) jsonValues(data []byte) requestValues {
	var doc any
	if json.Unmarshal(data, &doc) != nil {
		return nil
	}
	var out requestValues
	var walk func(node any, secret bool)
	walk = func(node any, secret bool) {
		switch v := node.(type) {
		case map[string]any:
			for k, inner := range v {
				walk(inner, secret || secretFields[k])
			}
		case []any:
			for _, inner := range v {
				walk(inner, secret)
			}
		case string:
			floor := minSentLength
			if secret {
				floor = minSecretLength
			}
			out = c.keep(out, v, floor)
		}
	}
	walk(doc, false)
	return out
}

func (c *Client) keep(out requestValues, v string, floor int) requestValues {
	if len(v) < floor || (c.credential != "" && strings.Contains(v, c.credential)) {
		return out
	}
	return append(out, v)
}

// secrets is what sanitize hides in an answer: the values the request sent
// and the client's key, longest first, so a value that holds a shorter one
// is hidden whole. The list lives only for one sanitize pass.
func (c *Client) secrets(sent requestValues) []string {
	out := make([]string, 0, len(sent)+1)
	out = append(out, sent...)
	out = append(out, c.credential)
	slices.SortStableFunc(out, func(a, b string) int { return len(b) - len(a) })
	return out
}

func isJSON(contentType string) bool {
	media, _, err := mime.ParseMediaType(contentType)
	return err == nil && (media == "application/json" || strings.HasSuffix(media, "+json"))
}
