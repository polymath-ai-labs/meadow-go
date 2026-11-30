package meadow

import "github.com/polymath-ai-labs/meadow-go/internal/apigen"

// Date is a calendar day, such as the day a price was checked. JSON writes
// it as "2026-01-01". It embeds [time.Time] at midnight UTC.
type Date = apigen.Date
