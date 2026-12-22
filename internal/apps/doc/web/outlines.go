package web

import (
	"dgs-toolbox/internal/webui"
	"net/http"
	"time"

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
	// Rules are every rule in the tree, and Used the Outlines using each.
	Rules []view.View         `json:"rules"`
	Used  map[string][]string `json:"used"`
	Error string              `json:"error,omitempty"`
}

// outlineList answers every Outline, and every rule.
func (s server) outlineList(w http.ResponseWriter, _ *http.Request) {
	out := outlinesJSON{Outlines: []outlineJSON{}}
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
	in, status, err := s.planning(&o)
	if err != nil {
		webui.WriteJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	g, err := outline.Group(o, in.snapshots, in.items, in.names, s.now())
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
	in, status, err := s.planning(&request.Outline)
	if err != nil {
		webui.WriteJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	xs, err := outline.Explain(request.Outline, in.snapshots, in.items, in.names, request.Item, s.now())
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

// planning finds the rules o names and loads what it is planned over; with
// an error, the status to answer.
func (s server) planning(o *outline.Outline) (planned, int, error) {
	rules, err := outline.LoadRules(s.documents)
	if err != nil {
		return planned{}, http.StatusBadRequest, err
	}
	// The Rules page previews an unsaved rule; supplied definitions win.
	for _, r := range o.Rules {
		rules[r.Name] = r
	}
	if *o, err = o.WithRules(rules); err != nil {
		return planned{}, http.StatusBadRequest, err
	}
	items, err := s.items.Items()
	if err != nil {
		return planned{}, http.StatusConflict, err
	}
	templates, err := s.documents.LoadTemplates()
	if err != nil {
		return planned{}, http.StatusConflict, err
	}
	snapshots, err := snapshot.Load(s.documents)
	if err != nil {
		return planned{}, http.StatusConflict, err
	}
	return planned{items: items, snapshots: snapshots, names: view.TypesOf(templates)}, http.StatusOK, nil
}

func (s server) outlineSave(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Outline  outline.Outline `json:"outline"`
		Previous string          `json:"previous"`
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
