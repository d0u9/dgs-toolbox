package photofile

import (
	"fmt"
	"strings"
	"time"
)

// DateRange selects shots by capture day, inclusive at both ends:
// YYYYMMDD-YYYYMMDD, -YYYYMMDD (up to) or YYYYMMDD- (from). An empty end is
// open. Days are the camera's own clock, as organizing names its folders.
type DateRange struct{ from, to string }

const DayLayout = "20060102"

func ParseDateRange(text string) (DateRange, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return DateRange{}, nil
	}
	from, to, ok := strings.Cut(text, "-")
	if !ok || (from == "" && to == "") || strings.Contains(to, "-") {
		return DateRange{}, fmt.Errorf("range %q must be YYYYMMDD-YYYYMMDD, -YYYYMMDD or YYYYMMDD-", text)
	}
	for _, day := range []string{from, to} {
		if day == "" {
			continue
		}
		if parsed, err := time.Parse(DayLayout, day); err != nil || parsed.Format(DayLayout) != day {
			return DateRange{}, fmt.Errorf("range: %q is not a date as YYYYMMDD", day)
		}
	}
	if from != "" && to != "" && from > to {
		return DateRange{}, fmt.Errorf("range: %s is after %s", from, to)
	}
	return DateRange{from, to}, nil
}

func (r DateRange) Set() bool { return r.from != "" || r.to != "" }

func (r DateRange) Contains(day string) bool {
	return (r.from == "" || day >= r.from) && (r.to == "" || day <= r.to)
}
