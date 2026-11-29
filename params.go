package meadow

import "errors"

// ErrInvalidParam is wrapped by the error a method returns, before any
// request, when an id or a port it would put in the URL is not valid. The
// error names the parameter and never repeats its value.
var ErrInvalidParam = errors.New("meadow: invalid path parameter")

const maxIDLength = 256

// pathIDs checks name and value pairs before they go into a URL path, where
// the generated request builders percent-encode them once. An id is 1 to 256
// characters from [A-Za-z0-9._:-], and not "." or "..". Every method that
// puts an id in a path calls it first; lint_test.go checks that.
func pathIDs(pairs ...string) error {
	for i := 0; i+1 < len(pairs); i += 2 {
		if !validID(pairs[i+1]) {
			return invalidParam(pairs[i], "must be 1 to 256 characters of letters, digits, '.', '_', ':' and '-', and not '.' or '..'")
		}
	}
	return nil
}

func validID(id string) bool {
	if id == "" || len(id) > maxIDLength || id == "." || id == ".." {
		return false
	}
	for i := 0; i < len(id); i++ {
		if !idByte(id[i]) {
			return false
		}
	}
	return true
}

func idByte(c byte) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	default:
		return c == '.' || c == '_' || c == ':' || c == '-'
	}
}

// pathPort checks a port before it goes into a URL path.
func pathPort(port int) error {
	if port < 1 || port > 65535 {
		return invalidParam("port", "must be from 1 to 65535")
	}
	return nil
}
