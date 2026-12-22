package web

import (
	"context"
	"dgs-toolbox/internal/webui"
	"errors"
	"net/http"
	"path/filepath"

	"dgs-toolbox/internal/doc/cases"
	"dgs-toolbox/internal/doc/export"
	"dgs-toolbox/internal/doc/tree"
	"dgs-toolbox/internal/doc/view"
)

type caseJSON struct {
	cases.Case
	// Missing are the entries whose Item, or recorded revision, the tree no
	// longer has.
	Missing []string `json:"missing"`
}

func (s server) caseList(w http.ResponseWriter, _ *http.Request) {
	out := struct {
		Cases []caseJSON `json:"cases"`
		Error string     `json:"error,omitempty"`
	}{Cases: []caseJSON{}}
	all, err := cases.Load(s.documents)
	if err != nil {
		out.Error = err.Error()
	}
	items, _ := s.items.Items()
	for _, c := range all {
		_, missing := c.Items(items)
		if missing == nil {
			missing = []string{}
		}
		out.Cases = append(out.Cases, caseJSON{Case: c, Missing: missing})
	}
	webui.WriteJSON(w, http.StatusOK, out)
}

// caseChange is one change to a Case, named by Op.
type caseChange struct {
	Name     string `json:"name"`
	Previous string `json:"previous"`
	Op       string `json:"op"`
	Title    string `json:"title"`
	Notes    string `json:"notes"`
	Layout   string `json:"layout"`
	Item     string `json:"item"`
	Note     string `json:"note"`
	Text     string `json:"text"`
	Need     int    `json:"need"`
}

// caseChange reads the Case, changes it and writes it back. An Item put in
// must be one the tree has.
func (s server) caseChange(w http.ResponseWriter, r *http.Request) {
	var request caseChange
	if !decode(w, r, &request) {
		return
	}
	s.writing.Lock()
	defer s.writing.Unlock()
	if err := s.documents.Require(); err != nil {
		webui.WriteJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	now := s.now()
	if request.Op == "new" {
		c, err := cases.New(request.Name, request.Title, now)
		if err == nil {
			err = cases.Save(s.documents, c, true)
		}
		s.answerCase(w, c, err)
		return
	}
	previous := request.Name
	if request.Previous != "" {
		previous = request.Previous
	}
	c, err := cases.Find(s.documents, previous)
	if err != nil {
		webui.WriteJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	items, err := s.items.Items()
	if err != nil {
		webui.WriteJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	known := func(id string) error {
		for _, item := range items {
			if item.ID == id {
				return nil
			}
		}
		return errors.New("no Item " + id + " in the tree")
	}
	switch request.Op {
	case "edit":
		if c.Status == cases.Archived {
			err = errors.New("the Case is archived: reopen it to change it")
			break
		}
		c.Title, c.Notes, c.Layout = request.Title, request.Notes, request.Layout
		c.Name = request.Name
	case "add":
		if err = known(request.Item); err == nil {
			err = c.Add(request.Item, request.Note, now)
		}
	case "remove":
		err = c.Remove(request.Item)
	case "need":
		err = c.AddNeed(request.Text, now)
	case "meet":
		if err = known(request.Item); err == nil {
			err = c.Meet(request.Need, request.Item, now)
		}
	case "drop":
		err = c.DropNeed(request.Need)
	case "archive":
		err = c.Archive(items, now)
	case "reopen":
		err = c.Reopen()
	default:
		err = errors.New("no change " + request.Op)
	}
	if err == nil {
		err = cases.SaveAs(s.documents, previous, c, now)
	}
	s.answerCase(w, c, err)
}

func (s server) answerCase(w http.ResponseWriter, c cases.Case, err error) {
	if err != nil {
		webui.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	items, _ := s.items.Items()
	_, missing := c.Items(items)
	if missing == nil {
		missing = []string{}
	}
	webui.WriteJSON(w, http.StatusOK, caseJSON{Case: c, Missing: missing})
}

type caseExportRequest struct {
	Name     string `json:"name"`
	Previous string `json:"previous"`
	Folder   string `json:"folder"`
}

// casePlan is what exporting a Case into a folder would do: its Items, at
// the revisions it takes, named by its layout. An entry whose Item is gone
// stops it, as does anything that stops an Outline's export.
func (s server) casePlan(ctx context.Context, request caseExportRequest) (exportPlanJSON, []tree.Item, int, error) {
	out := exportPlanJSON{Jobs: []export.JobPlan{}, Problems: []string{}}
	if !filepath.IsAbs(request.Folder) {
		return out, nil, http.StatusBadRequest, errors.New("the folder to export to must be an absolute path")
	}
	previous := request.Name
	if request.Previous != "" {
		previous = request.Previous
	}
	c, err := cases.Find(s.documents, previous)
	if err != nil {
		return out, nil, http.StatusNotFound, err
	}
	all, err := s.items.Items()
	if err != nil {
		return out, nil, http.StatusConflict, err
	}
	items, missing := c.Items(all)
	for _, id := range missing {
		out.Problems = append(out.Problems, "Item "+id+" is in the Case but no longer in the tree, at the revision it had")
	}
	if len(items) == 0 && len(missing) == 0 {
		out.Problems = append(out.Problems, "the Case has no Items to export")
	}
	templates, err := s.documents.LoadTemplates()
	if err != nil {
		return out, nil, http.StatusConflict, err
	}
	plan, err := c.Plan(items, view.TypesOf(templates))
	if err != nil {
		return out, nil, http.StatusConflict, err
	}
	jobs := []export.Job{{Path: filepath.Clean(request.Folder), Owner: c.Owner(), Combined: view.Combine(map[string]view.Plan{c.Owner(): plan})}}
	if out.Jobs, err = export.PlanJobs(ctx, s.documents, jobs, items); err != nil {
		return out, nil, http.StatusConflict, err
	}
	export.AgainstOthers(out.Jobs, Others(s.trees, s.root))
	out.Ready = len(out.Problems) == 0
	for _, j := range out.Jobs {
		out.Ready = out.Ready && j.Ready()
	}
	return out, items, http.StatusOK, nil
}

func (s server) caseExportPlan(w http.ResponseWriter, r *http.Request) {
	var request caseExportRequest
	if !decode(w, r, &request) {
		return
	}
	out, _, status, err := s.casePlan(r.Context(), request)
	if err != nil {
		webui.WriteError(w, status, err)
		return
	}
	webui.WriteJSON(w, http.StatusOK, out)
}

// caseExportRun plans again and writes only when nothing stops it.
func (s server) caseExportRun(w http.ResponseWriter, r *http.Request) {
	var request caseExportRequest
	if !decode(w, r, &request) {
		return
	}
	s.writing.Lock()
	defer s.writing.Unlock()
	out, items, status, err := s.casePlan(r.Context(), request)
	if err != nil {
		webui.WriteError(w, status, err)
		return
	}
	if !out.Ready {
		webui.WriteJSON(w, http.StatusConflict, map[string]any{"error": "the export has problems: nothing was written", "plan": out})
		return
	}
	j := out.Jobs[0]
	result, err := s.applyExport(r, j, items, nil, nil)
	result.Name = ""
	results := []exportResultJSON{result}
	if err != nil {
		webui.WriteJSON(w, http.StatusConflict, map[string]any{"error": j.Path + ": " + err.Error(), "results": results})
		return
	}
	webui.WriteJSON(w, http.StatusOK, map[string]any{"results": results})
}
