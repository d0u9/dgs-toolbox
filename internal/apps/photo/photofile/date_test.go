package photofile

import "testing"

func TestParseDateRangeForms(t *testing.T) {
	for text, want := range map[string]DateRange{
		"":                  {},
		"20261001-20261018": {"20261001", "20261018"},
		"-20261018":         {"", "20261018"},
		"20261001-":         {"20261001", ""},
		"20261001-20261001": {"20261001", "20261001"},
	} {
		if got, err := ParseDateRange(text); err != nil || got != want {
			t.Errorf("%q = %+v, %v", text, got, err)
		}
	}
	for _, text := range []string{"-", "20261001", "2026-10-01", "20261301-", "20261018-20261001", "1-2", "20261001--20261002"} {
		if _, err := ParseDateRange(text); err == nil {
			t.Errorf("%q accepted", text)
		}
	}
	r := DateRange{"20261001", ""}
	if !r.Contains("20261001") || r.Contains("20260930") || !(DateRange{"", "20261001"}).Contains("20261001") {
		t.Error("ends must be inclusive")
	}
}
