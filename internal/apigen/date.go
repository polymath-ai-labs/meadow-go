package apigen

import (
	"encoding/json"
	"time"
)

// DateLayout is the layout of a [Date] in JSON: the day, with no time.
const DateLayout = "2006-01-02"

// Date is a calendar day, such as the day a price was checked. JSON writes
// it as "2026-01-01". The time of day is midnight UTC.
type Date struct {
	time.Time
}

// String returns the day as "2026-01-01".
func (d Date) String() string { return d.Time.Format(DateLayout) }

// MarshalText writes the day as "2026-01-01".
func (d Date) MarshalText() ([]byte, error) { return []byte(d.String()), nil }

// UnmarshalText reads a day written as "2026-01-01".
func (d *Date) UnmarshalText(text []byte) error {
	t, err := time.Parse(DateLayout, string(text))
	if err != nil {
		return err
	}
	d.Time = t
	return nil
}

// MarshalJSON writes the day as the JSON string "2026-01-01".
func (d Date) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

// UnmarshalJSON reads a day written as the JSON string "2026-01-01".
func (d *Date) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	return d.UnmarshalText([]byte(s))
}
