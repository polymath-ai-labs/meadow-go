package meadow

import (
	"encoding/json"
	"testing"
	"time"
)

func TestDateJSON(t *testing.T) {
	var got struct {
		Checked Date            `json:"checked"`
		AsOf    map[string]Date `json:"as_of"`
	}
	if err := json.Unmarshal([]byte(`{"checked":"2026-01-02","as_of":{"modal":"2026-01-03"}}`), &got); err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC); !got.Checked.Equal(want) {
		t.Errorf("Checked = %v, want %v", got.Checked, want)
	}
	if s := got.AsOf["modal"].String(); s != "2026-01-03" {
		t.Errorf("AsOf[modal] = %q", s)
	}
	out, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"checked":"2026-01-02","as_of":{"modal":"2026-01-03"}}`; string(out) != want {
		t.Errorf("Marshal = %s, want %s", out, want)
	}
	if err := json.Unmarshal([]byte(`{"checked":"2026-01-02T00:00:00Z"}`), &got); err == nil {
		t.Error("a timestamp read as a Date")
	}
}
