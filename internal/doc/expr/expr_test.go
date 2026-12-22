package expr

import (
	"strings"
	"testing"
)

type env map[string][]string

func (e env) Values(key string) []string { return e[key] }

// Is knows money above bill and utility above 水.
func (e env) Is(key, value, want string) bool {
	above := map[string]string{"bill": "money", "水": "utility"}
	return value == want || above[value] == want
}

func TestEval(t *testing.T) {
	bill := env{"type": {"bill"}, "category": {"水"}, "tags": {"network-5", "paid"}, "name": {"Water Bill"}}
	for s, want := range map[string]bool{
		"type == bill":                                 true,
		"type == money":                                true,
		"type == payment":                              false,
		"category == utility && type == money":         true,
		"tags in [network-6, network-5]":               true,
		"tags == paid && tags != late":                 true,
		"!(type == bill || type == invoice)":           false,
		"name ~ water":                                 true,
		"has(number)":                                  false,
		"!has(number) && has(name)":                    true,
		"number == 1 || type == bill":                  true,
		`name == "Water Bill"`:                         true,
		"type==bill&&(category == 电 || category == 水)": true,
	} {
		e, err := Parse(s)
		if err != nil {
			t.Errorf("%s: %v", s, err)
			continue
		}
		if got := e.Eval(bill); got != want {
			t.Errorf("%s: got %v", s, got)
		}
	}
}

func TestParseErrors(t *testing.T) {
	for s, want := range map[string]string{
		"":                "empty",
		"type bill":       "column 6",
		"type is a":       "column 6",
		"a & b":           "write &&",
		"has number":      "has takes a key",
		"type ==":         "column 8",
		"type in bill":    "in takes a list",
		"type in [a b]":   "expected , or ]",
		"(type == a":      "not closed",
		"type == a b":     "column 11",
		`name == "open`:   "quote",
		"== a":            "expected a key",
		"type == a || ||": "expected a key",
	} {
		_, err := Parse(s)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", s, err, want)
		}
	}
}
