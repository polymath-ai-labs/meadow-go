package meadow

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestNewClientTrimsTheCredential(t *testing.T) {
	for name, opts := range map[string]func(base string) []Option{
		"WithAPIKey": func(base string) []Option {
			return []Option{WithAPIKey(" \t" + testKey + "\r\n"), WithBaseURL(base)}
		},
		"MEADOW_API_KEY": func(base string) []Option {
			t.Setenv("MEADOW_API_KEY", testKey+"\n")
			return []Option{WithBaseURL(base)}
		},
		"WithSessionToken": func(base string) []Option {
			return []Option{WithSessionToken("\n" + testKey + " "), WithBaseURL(base)}
		},
	} {
		t.Run(name, func(t *testing.T) {
			f, _ := newFakeAPI(t, reply(200, `{"object":"retention","usage_records_days":90,"audit_log_days":null}`))
			c, err := NewClient(opts(f.server.URL)...)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := c.Usage.GetRetention(context.Background()); err != nil {
				t.Fatal(err)
			}
			if got := f.calls[0].Header.Get("Authorization"); got != "Bearer "+testKey {
				t.Fatalf("sent Authorization %q", got)
			}
		})
	}
}

func TestNewClientWhitespaceIsNoCredential(t *testing.T) {
	t.Setenv("MEADOW_API_KEY", "")
	for name, opts := range map[string][]Option{
		"WithAPIKey":       {WithAPIKey(" \t\r\n")},
		"WithSessionToken": {WithSessionToken("\n")},
	} {
		if _, err := NewClient(opts...); !errors.Is(err, ErrNoAPIKey) {
			t.Errorf("%s: got %v, want ErrNoAPIKey", name, err)
		}
	}
	t.Setenv("MEADOW_API_KEY", "  \n")
	if _, err := NewClient(); !errors.Is(err, ErrNoAPIKey) {
		t.Errorf("MEADOW_API_KEY: got %v, want ErrNoAPIKey", err)
	}
}

func TestNewClientRefusesALineBreakInside(t *testing.T) {
	t.Setenv("MEADOW_API_KEY", "")
	const secret = "mdw_0000secret0000"
	for _, inside := range []string{"\r", "\n", "\r\n", "\x00"} {
		bad := secret[:8] + inside + secret[8:]
		for name, opt := range map[string]Option{"WithAPIKey": WithAPIKey(bad), "WithSessionToken": WithSessionToken(bad)} {
			_, err := NewClient(opt)
			if err == nil || errors.Is(err, ErrNoAPIKey) {
				t.Fatalf("%s(%q): got %v, want an error", name, inside, err)
			}
			for _, part := range []string{secret[:8], secret[8:]} {
				if strings.Contains(err.Error(), part) {
					t.Fatalf("%s: the error %q holds the credential", name, err)
				}
			}
		}
	}
}
