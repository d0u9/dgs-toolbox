package view

import (
	"fmt"
	"strings"
)

// What became of one revision in an Outline: Explanation.Result.
const (
	Placed      = "placed"
	NotSelected = "not selected"
	Lacking     = "lacking"
	Clashing    = "clash"
)

// Explanation is where an Outline places one revision of an Item, or why
// it does not. Rule names the rule or Snapshot.
type Explanation struct {
	Rule     string `json:"rule"`
	Item     string `json:"item"`
	Digest   string `json:"digest"`
	Revision int    `json:"revision"`
	Result   string `json:"result"`
	// Path is where it is, when placed or clashing.
	Path    string   `json:"path,omitempty"`
	Lacking []string `json:"lacking,omitempty"`
	// Clash is the files wanting Path, or a folder of its name.
	Clash []File `json:"clash,omitempty"`
}

// Text writes x for reading.
func (x Explanation) Text() string {
	var b strings.Builder
	if x.Rule != "" {
		fmt.Fprintf(&b, "%s, revision %d: ", x.Rule, x.Revision)
	}
	b.WriteString(x.Result)
	switch x.Result {
	case Placed:
		fmt.Fprintf(&b, "\n  at %s", x.Path)
	case Clashing:
		fmt.Fprintf(&b, "\n  at %s, which these want:", x.Path)
		for _, f := range x.Clash {
			fmt.Fprintf(&b, "\n    %s  %s, revision %d (%s)", f.Path, f.Item, f.Revision, f.View)
		}
	case Lacking:
		fmt.Fprintf(&b, ": %s", strings.Join(x.Lacking, ", "))
	}
	return b.String() + "\n"
}
