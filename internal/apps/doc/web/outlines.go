package web

import (
	"dgs-toolbox/internal/webui"
	"net/http"
	"sort"
	"time"

	"dgs-toolbox/internal/doc/country"
	"dgs-toolbox/internal/doc/expr"
	"dgs-toolbox/internal/doc/outline"
	"dgs-toolbox/internal/doc/snapshot"
	"dgs-toolbox/internal/doc/tree"
	"dgs-toolbox/internal/doc/view"
	"dgs-toolbox/internal/homepath"
)

type outlineJSON struct {
	outline.Outline
	// Default is the Outline's own folder on this machine, ~ made home.
	Default string `json:"default"`
}

type outlinesJSON struct {
	Outlines []outlineJSON `json:"outlines"`
	// Keys is every key a layout can use with the tree's Items: the
	// Templates' fields and the keys every Item has.
	Keys []string `json:"keys"`
	// Countries maps each country's every form to its alpha-3 code, so the
	// page shows CN and 中国 as one condition value.
	Countries map[string]string `json:"countries"`
	// CountryForms is each country, by its alpha-3 code, in every format,
	// so the page writes {country:alpha2} as the server does.
	CountryForms map[string]map[country.Format]string `json:"countryForms"`
	// Rules are every rule in the tree, and Used the Outlines using each.
	Rules []view.View         `json:"rules"`
	Used  map[string][]string `json:"used"`
	Error string              `json:"error,omitempty"`
}

// builtIn are the keys every Item has, and those derived from its fields.
var builtIn = []string{"type", "kind", "id", "revision", "ext", "year", "month", "date"}

// outlineList answers every Outline, and every rule.
func (s server) outlineList(w http.ResponseWriter, _ *http.Request) {
	out := outlinesJSON{Outlines: []outlineJSON{}, Countries: map[string]string{}, CountryForms: map[string]map[country.Format]string{}}
	for _, c := range country.All() {
		out.CountryForms[c.Alpha3] = map[country.Format]string{}
		for _, f := range country.Formats {
			out.Countries[c.In(f)] = c.Alpha3
			out.CountryForms[c.Alpha3][f] = c.In(f)
		}
	}
	seen := map[string]bool{}
	var fields []string
	if templates, err := s.documents.LoadTemplates(); err == nil {
		for _, t := range templates {
			for _, f := range t.Fields {
				if !seen[f.Key] {
					seen[f.Key] = true
					fields = append(fields, f.Key)
				}
			}
		}
	}
	sort.Strings(fields)
	for _, k := range builtIn {
		if !seen[k] {
			out.Keys = append(out.Keys, k)
		}
	}
	out.Keys = append(fields, out.Keys...)
	entries, err := outline.Load(s.documents)
	if err != nil {
		out.Error = err.Error()
	}
	out.Rules, out.Used = []view.View{}, map[string][]string{}
	if rules, used, err := outline.Rules(s.documents); err == nil {
		out.Rules, out.Used = rules, used
	}
	for _, o := range entries {
		j := outlineJSON{Outline: o}
		if o.Folder != "" {
			j.Default = homepath.Expand(o.Folder, home())
		}
		out.Outlines = append(out.Outlines, j)
	}
	webui.WriteJSON(w, http.StatusOK, out)
}

// outlineGroup plans an Outline, saved or not, and nests the PDFs its rules
// and Snapshots place into folders. It writes nothing. The Rules page plans
// one rule by sending an Outline of it alone.
func (s server) outlineGroup(w http.ResponseWriter, r *http.Request) {
	var o outline.Outline
	if !decode(w, r, &o) {
		return
	}
	in, ok := s.planning(w, &o)
	if !ok {
		return
	}
	g, err := outline.GroupAt(o, in.snapshots, in.items, in.names, s.now())
	if err != nil {
		webui.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	webui.WriteJSON(w, http.StatusOK, g)
}

// outlineExplain is how an Outline, saved or not, places one Item's PDFs,
// or why it does not, each explanation with its text. It writes nothing.
func (s server) outlineExplain(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Outline outline.Outline `json:"outline"`
		Item    string          `json:"item"`
	}
	if !decode(w, r, &request) {
		return
	}
	in, ok := s.planning(w, &request.Outline)
	if !ok {
		return
	}
	xs, err := outline.ExplainAt(request.Outline, in.snapshots, in.items, in.names, request.Item, s.now())
	if err != nil {
		webui.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	type explained struct {
		view.Explanation
		Text string `json:"text"`
	}
	out := make([]explained, len(xs))
	for i, x := range xs {
		out[i] = explained{x, x.Text()}
	}
	webui.WriteJSON(w, http.StatusOK, out)
}

// planned is what an Outline is planned over.
type planned struct {
	items     []tree.Item
	snapshots []snapshot.Snapshot
	names     view.Types
}

// planning checks o, its rules HEAD-only unless they say, and loads what
// it is planned over; when it cannot, it has answered w.
func (s server) planning(w http.ResponseWriter, o *outline.Outline) (planned, bool) {
	if s.documents.OutlineVersion() == 2 {
		if o.Mount == nil {
			webui.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "doc 2 Outline needs mount"})
			return planned{}, false
		}
		rules, err := outline.LoadRules(s.documents)
		if err != nil {
			webui.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return planned{}, false
		}
		// The Rules page previews an unsaved rule; supplied definitions win.
		for _, r := range o.Rules {
			rules[r.Name] = r
		}
		o.Rules = nil
		seen := map[string]bool{}
		for _, m := range o.Mount {
			if m.Rule != "" && !seen[m.Rule] {
				r, ok := rules[m.Rule]
				if !ok {
					webui.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "no such rule"})
					return planned{}, false
				}
				o.Rules = append(o.Rules, r)
				seen[m.Rule] = true
			}
		}
	}
	for i := range o.Rules {
		if o.Rules[i].Folders != nil {
			continue
		}
		if o.Rules[i].Selection == "" {
			o.Rules[i].Selection = view.Head
		}
		o.Rules[i] = o.Rules[i].Upgrade()
	}
	if err := o.Validate(); err != nil {
		webui.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return planned{}, false
	}
	items, err := s.items.Items()
	if err != nil {
		webui.WriteJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return planned{}, false
	}
	templates, err := s.documents.LoadTemplates()
	if err != nil {
		webui.WriteJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return planned{}, false
	}
	snapshots, err := snapshot.Load(s.documents)
	if err != nil {
		webui.WriteJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return planned{}, false
	}
	return planned{items: items, snapshots: snapshots, names: view.TypesOf(templates)}, true
}

func (s server) outlineSave(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Outline  outline.Outline `json:"outline"`
		Previous string          `json:"previous"`
		// Fresh are the rules made new in this Outline, which must not
		// replace a rule of the same name; Renamed maps a rule's saved
		// name to its new one, renamed in every Outline using it.
		Fresh   []string          `json:"fresh"`
		Renamed map[string]string `json:"renamed"`
	}
	if !decode(w, r, &request) {
		return
	}
	if err := s.documents.Require(); err != nil {
		webui.WriteJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	s.writing.Lock()
	defer s.writing.Unlock()
	fail := func(err error) { webui.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()}) }
	if err := outline.Fresh(s.documents, request.Fresh); err != nil {
		fail(err)
		return
	}
	for from, to := range request.Renamed {
		if err := outline.RenameRule(s.documents, from, to, time.Now()); err != nil {
			fail(err)
			return
		}
	}
	if err := outline.Save(s.documents, request.Previous, request.Outline, time.Now()); err != nil {
		webui.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	webui.WriteJSON(w, http.StatusOK, request.Outline)
}

func (s server) outlineDelete(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &request) {
		return
	}
	if err := s.documents.Require(); err != nil {
		webui.WriteJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	s.writing.Lock()
	defer s.writing.Unlock()
	trash, err := outline.Trash(s.documents, request.Name, time.Now())
	if err != nil {
		webui.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	webui.WriteJSON(w, http.StatusOK, map[string]string{"trash": trash})
}

// ruleLayout parses a layout typed on the Rules page, an old one brought up
// to date, for the page to edit part by part.
func (s server) ruleLayout(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Layout string `json:"layout"`
	}
	if !decode(w, r, &request) {
		return
	}
	layout, err := view.Parse(request.Layout)
	if err != nil {
		webui.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	webui.WriteJSON(w, http.StatusOK, map[string]any{"layout": layout})
}

// ruleIf reads a rule's condition, answering its shape, or why it cannot
// be read.
func (s server) ruleIf(w http.ResponseWriter, r *http.Request) {
	var request struct {
		If string `json:"if"`
	}
	if !decode(w, r, &request) {
		return
	}
	e, err := expr.Parse(request.If)
	if err != nil {
		webui.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	webui.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "tree": expr.Tree(e)})
}

// ruleDelete trashes a rule no Outline uses.
func (s server) ruleDelete(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &request) {
		return
	}
	if err := s.documents.Require(); err != nil {
		webui.WriteJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	s.writing.Lock()
	defer s.writing.Unlock()
	trash, err := outline.TrashRule(s.documents, request.Name, time.Now())
	if err != nil {
		webui.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	webui.WriteJSON(w, http.StatusOK, map[string]string{"trash": trash})
}

// ruleSave writes one rule, renaming it first in every Outline using it
// when Previous names it otherwise. A new rule must not replace another.
func (s server) ruleSave(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Rule     view.View `json:"rule"`
		Previous string    `json:"previous"`
	}
	if !decode(w, r, &request) {
		return
	}
	if err := s.documents.Require(); err != nil {
		webui.WriteJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	s.writing.Lock()
	defer s.writing.Unlock()
	if err := outline.SaveRule(s.documents, request.Previous, request.Rule, time.Now()); err != nil {
		webui.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	webui.WriteJSON(w, http.StatusOK, request.Rule)
}
