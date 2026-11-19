// Package gsd formats times as Galactic Standard Dates (see docs/glossary.md).
package gsd

import (
	"fmt"
	"time"
)

// Format returns t as a Galactic Standard Date: (year + 1000) plus the
// fraction of the UTC year elapsed, truncated to 3 decimals, e.g. "3026.882".
func Format(t time.Time) string {
	t = t.UTC()
	start := time.Date(t.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(1, 0, 0) // so leap years count 366 days
	// Integer maths in seconds: truncates (Dec 31 stays .999), avoids float rounding,
	// and doesn't overflow (a year in nanoseconds × 1000 would exceed int64).
	elapsed, year := int64(t.Sub(start)/time.Second), int64(end.Sub(start)/time.Second)
	thousandths := elapsed * 1000 / year
	return fmt.Sprintf("%d.%03d", t.Year()+1000, thousandths)
}
