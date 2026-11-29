package meadow

// Every example in this module's openapi.yaml is built from synthetic
// patterns, so none reads as captured. The same rules run in the Python and
// Node SDKs.
//
// Under every example and examples key, at any depth:
//
//   - an integer above 20 has one significant digit, except protocol values
//     (status, exit_code, port, sequence and index numbers, version);
//   - a float has one significant digit;
//   - last4 is 0000;
//   - a timestamp is one of the synthetic ones (2026-01-01 to 2026-01-28,
//     whole minutes);
//   - a run of 8 or more letters and digits that mixes both is a made-up id
//     (four or more zeros, then up to four hex digits).
//
// Over the whole file: every timestamp is synthetic, and no note says a value
// was captured or replaced.
//
// The YAML parser is a test dependency only: no file outside a _test.go file
// imports it (TestYAMLIsATestDependency).

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"go.yaml.in/yaml/v3"
)

var (
	keepIntKeys = map[string]bool{"status": true, "exit_code": true, "port": true, "sequence_number": true,
		"output_index": true, "content_index": true, "index": true, "version": true}
	datetimeRun       = regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?(?:Z|[+-]\d\d:\d\d)`)
	syntheticDatetime = regexp.MustCompile(`^2026-01-(0[1-9]|1\d|2[0-8])T\d\d:\d\d:00Z$`)
	mixedRun          = regexp.MustCompile(`[A-Za-z0-9]{8,}`)
	madeUpRun         = regexp.MustCompile(`^0{4,}[0-9a-f]{0,4}$|^0{4,}[0-9A-F]{0,4}$`)
	provenance        = regexp.MustCompile(`REPLACED|(?i:\bcaptured\b|hosted beta|replaced here|replaced\)|shortened|(?:written|added|filled in) by hand)`)
)

// oneDigit reports whether v has one significant digit: 2000 and 0.002 do,
// 1930 and 0.00205 do not. It reads the shortest decimal form of v.
func oneDigit(v float64) bool {
	if v == 0 {
		return true
	}
	mantissa, _, _ := strings.Cut(strconv.FormatFloat(math.Abs(v), 'e', -1, 64), "e")
	return !strings.Contains(mantissa, ".")
}

func intOneDigit(v int64) bool {
	digits := strings.TrimLeft(strconv.FormatInt(v, 10), "-")
	return strings.TrimRight(digits[1:], "0") == ""
}

func exampleViolations(spec any) []string {
	var out []string
	var check func(node any, path string, key string)
	check = func(node any, path string, key string) {
		switch v := node.(type) {
		case map[string]any:
			for _, k := range sortedKeys(v) {
				check(v[k], path+"."+k, k)
			}
		case map[any]any:
			for k, inner := range v {
				name := fmt.Sprint(k)
				check(inner, path+"."+name, name)
			}
		case []any:
			for i, inner := range v {
				check(inner, fmt.Sprintf("%s[%d]", path, i), key)
			}
		case bool, nil:
		case int:
			if !keepIntKeys[key] && (v > 20 || v < -20) && !intOneDigit(int64(v)) {
				out = append(out, fmt.Sprintf("%s: %d", path, v))
			}
		case uint64:
			if !keepIntKeys[key] && !oneDigit(float64(v)) {
				out = append(out, fmt.Sprintf("%s: %d", path, v))
			}
		case float64:
			if !oneDigit(v) {
				out = append(out, fmt.Sprintf("%s: %v", path, v))
			}
		case string:
			if key == "last4" && v != "0000" {
				out = append(out, path+": "+v)
			}
			for _, stamp := range datetimeRun.FindAllString(v, -1) {
				if !syntheticDatetime.MatchString(stamp) {
					out = append(out, path+": "+stamp)
				}
			}
			for _, run := range mixedRun.FindAllString(v, -1) {
				if strings.IndexFunc(run, unicode.IsDigit) >= 0 && strings.IndexFunc(run, unicode.IsLetter) >= 0 && !madeUpRun.MatchString(run) {
					out = append(out, path+": "+run)
				}
			}
		}
	}
	var walk func(node any, path string)
	walk = func(node any, path string) {
		switch v := node.(type) {
		case map[string]any:
			for _, k := range sortedKeys(v) {
				if k == "example" || k == "examples" {
					check(v[k], path+"."+k, "")
				} else {
					walk(v[k], path+"."+k)
				}
			}
		case map[any]any:
			for k, inner := range v {
				name := fmt.Sprint(k)
				if name == "example" || name == "examples" {
					check(inner, path+"."+name, "")
				} else {
					walk(inner, path+"."+name)
				}
			}
		case []any:
			for i, inner := range v {
				walk(inner, fmt.Sprintf("%s[%d]", path, i))
			}
		}
	}
	walk(spec, "$")
	return out
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func textViolations(text string) []string {
	var out []string
	for _, stamp := range datetimeRun.FindAllString(text, -1) {
		if !syntheticDatetime.MatchString(stamp) {
			out = append(out, stamp)
		}
	}
	return append(out, provenance.FindAllString(text, -1)...)
}

func TestEveryExampleIsSynthetic(t *testing.T) {
	text, err := os.ReadFile("openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var spec any
	if err := yaml.Unmarshal(text, &spec); err != nil {
		t.Fatal(err)
	}
	for _, v := range exampleViolations(spec) {
		t.Errorf("an example that is not synthetic: %s", v)
	}
	for _, v := range textViolations(string(text)) {
		t.Errorf("openapi.yaml has %q", v)
	}
}

func TestACapturedLookingExampleFails(t *testing.T) {
	cases := map[string]map[string]any{
		"a measured number":    {"tokens_used": 3120},
		"a precise cost":       {"cost": 0.00205},
		"a key suffix":         {"last4": "e5F6"},
		"a real-looking time":  {"created_at": "2026-11-24T18:02:11Z"},
		"a token-shaped value": {"ref": "x9" + "Lm4Qa7Rk"},
	}
	for why, example := range cases {
		spec := map[string]any{"paths": map[string]any{"/v1/x": map[string]any{"examples": map[string]any{"e": map[string]any{"value": example}}}}}
		if len(exampleViolations(spec)) == 0 {
			t.Errorf("%s passed the check", why)
		}
	}
	planted := "paths:\n  /v1/x:\n    get:\n      responses:\n        '200':\n          content:\n            application/json:\n" +
		"              example:\n                tokens_used: 3120\n                last4: e5F6\n"
	var spec any
	if err := yaml.Unmarshal([]byte(planted), &spec); err != nil {
		t.Fatal(err)
	}
	if got := exampleViolations(spec); len(got) != 2 {
		t.Errorf("a planted YAML example: %v", got)
	}
}

func TestSyntheticExamplesPass(t *testing.T) {
	good := map[string]any{
		"tokens_used": 3000,
		"status":      429,
		"cost":        0.002,
		"last4":       "0000",
		"id":          "prj_0000223e",
		"created_at":  "2026-01-01T00:12:00Z",
	}
	spec := map[string]any{"components": map[string]any{"schemas": map[string]any{"S": map[string]any{"example": good}}}}
	if got := exampleViolations(spec); len(got) != 0 {
		t.Errorf("synthetic examples failed: %v", got)
	}
	if got := textViolations("summary: The secret is replaced here."); len(got) != 1 || got[0] != "replaced here" {
		t.Errorf("text check: %v", got)
	}
	if got := strings.Join(textViolations("note: REPLACED, Captured, written by hand"), "|"); got != "REPLACED|Captured|written by hand" {
		t.Errorf("text check, any case but REPLACED: %v", got)
	}
	if got := textViolations("note: replaced"); len(got) != 0 {
		t.Errorf("a lowercase replaced alone is not a note: %v", got)
	}
}

// TestYAMLIsATestDependency keeps the YAML parser out of the module's code:
// only _test.go files import it.
func TestYAMLIsATestDependency(t *testing.T) {
	s := newScanner(t, ".")
	for _, rel := range s.order {
		for _, imp := range s.files[rel].Imports {
			if strings.Contains(imp.Path.Value, "yaml") {
				t.Errorf("%s imports %s; the YAML parser is for tests only", rel, imp.Path.Value)
			}
		}
	}
}
