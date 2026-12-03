package organizer

import (
	"dgs-toolbox/internal/atomicfile"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// RecordFilename is the organizer's own file inside a Capture directory. It
// sits beside index.json and is named for who writes it: index.json is the
// producer's record of what was captured, organize.json is this tool's record
// of how it was organized. Completion is determined by its latest run.
const RecordFilename = "organize.json"

// Record is the Capture's organizing history, written back into the Capture
// directory so the decisions outlive the session. It is deliberately not the
// Capture's index: the index stays the producer's, untouched.
//
// A Capture may be organized more than once — a new Action appears, or the
// first pass turns out to have been wrong — so the record holds a list of runs
// rather than one decision. Later runs are appended; nothing is overwritten.
type Record struct {
	Schema string `json:"schema"`
	Runs   []Run  `json:"runs"`
	// Discard marks a Capture to be set aside while organizing it — a
	// duplicate, a position on the map somewhere it never was — so Archive
	// rejects it rather than keeping it. It is a mark rather than a move: the reader is in the middle
	// of organizing, and deciding where a Capture goes is Archive's job.
	Discard *Discard `json:"discard,omitempty"`
}

// Discard is when a Capture was marked to discard.
type Discard struct {
	DiscardedAt string `json:"discardedAt"`
}

// Discarded reports whether the Capture has been marked to discard.
func (r Record) Discarded() bool { return r.Discard != nil }

// Run is one pass over the Capture: what was decided, and what it would have
// done, at that moment.
type Run struct {
	OrganizedAt string           `json:"organizedAt"`
	Recipe      RecipeID         `json:"recipe"`
	RecipeName  string           `json:"recipeName"`
	Actions     []RecordedAction `json:"actions"`
	Fields      map[FieldID]any  `json:"fields,omitempty"`
}

// Complete reports whether every Action of this run was carried out. A Capture
// counts as organized only when its most recent pass finished: a run that
// failed part way through is history, not a state to move on from.
func (r Run) Complete() bool {
	if len(r.Actions) == 0 {
		return false
	}
	for _, action := range r.Actions {
		if !action.Executed {
			return false
		}
	}
	return true
}

// Organized reports whether the Capture's most recent pass finished.
func (r Record) Organized() bool {
	latest, ok := r.Latest()
	return ok && latest.Complete()
}

// Latest is the most recent run, which is what a caller shows when it has room
// for one. A record always carries at least one run in practice, but an
// externally edited file may not.
func (r Record) Latest() (Run, bool) {
	if len(r.Runs) == 0 {
		return Run{}, false
	}
	return r.Runs[len(r.Runs)-1], true
}

// RecordedAction is the recorded outcome of one Action in a run.
type RecordedAction struct {
	Action   ActionID `json:"action"`
	Target   string   `json:"target"`
	Executed bool     `json:"executed"`
	// Skipped marks an Action that found its work already done, which is a
	// success with a different meaning, and Reason says what it found. Both are
	// recorded: a reader coming back to a run that wrote nothing asks why, and
	// the note it would have written to may have been edited since.
	Skipped bool   `json:"skipped,omitempty"`
	Reason  string `json:"reason,omitempty"`
	// Error is why an Action did not run, kept so a failed pass explains
	// itself later rather than only in the session that attempted it.
	Error string `json:"error,omitempty"`
	// Parameters are the values the Action ran with. Recorded because where a
	// Capture was written is part of what happened: a reader coming back to
	// this months later would otherwise assume the default.
	Parameters map[string]string `json:"parameters,omitempty"`
}

// NewRun records a decision and what became of it. The results say which
// Actions actually ran, so the record distinguishes what was decided from what
// happened — a later pass need not guess from the file's existence.
func NewRun(recipe Recipe, selection Selection, results []Result, at time.Time) Run {
	actions := make([]RecordedAction, 0, len(results))
	for _, result := range results {
		action := RecordedAction{Action: result.Action, Target: result.Target, Executed: result.Executed}
		if parameters := selection.Parameters[result.Action]; len(parameters) > 0 {
			action.Parameters = make(map[string]string, len(parameters))
			for name, value := range parameters {
				action.Parameters[name] = value
			}
		}
		if result.Err != nil {
			action.Error = result.Err.Error()
		}
		if result.Skipped {
			action.Skipped, action.Reason = true, result.Reason
		}
		actions = append(actions, action)
	}
	fields := make(map[FieldID]any, len(selection.Enrichment))
	for field, value := range selection.Enrichment {
		fields[field] = value
	}
	if len(fields) == 0 {
		fields = nil
	}
	return Run{
		OrganizedAt: at.Format(time.RFC3339),
		Recipe:      recipe.ID,
		RecipeName:  recipe.Name,
		Actions:     actions,
		Fields:      fields,
	}
}

// AppendRun adds a run to the Capture's record, creating the record if this is
// the first one, and returns the record as it now stands. Organizing a Capture
// again adds to its history rather than replacing it, so a pass made against an
// older set of Actions stays visible next to the one that followed it.
func AppendRun(dir string, run Run) (Record, error) {
	record, _, err := ReadRecord(dir)
	if err != nil {
		return Record{}, err
	}
	record.Schema = "v1"
	record.Runs = append(record.Runs, run)
	return record, writeRecord(dir, record)
}

// SetDiscard marks the Capture to discard, or takes the mark away, and returns the
// record as it now stands. A record that held only the mark is removed with
// it, so taking a mark back leaves a Capture nobody organized as it was.
func SetDiscard(dir string, discarded bool, at time.Time) (Record, error) {
	record, _, err := ReadRecord(dir)
	if err != nil {
		return Record{}, err
	}
	record.Schema = "v1"
	if discarded {
		record.Discard = &Discard{DiscardedAt: at.Format(time.RFC3339)}
	} else {
		record.Discard = nil
	}
	if !discarded && len(record.Runs) == 0 {
		err := os.Remove(filepath.Join(dir, RecordFilename))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return record, fmt.Errorf("remove record: %w", err)
		}
		return Record{}, nil
	}
	return record, writeRecord(dir, record)
}

func writeRecord(dir string, record Record) error {
	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return fmt.Errorf("encode record: %w", err)
	}
	path := filepath.Join(dir, RecordFilename)
	if err := atomicfile.Write(path, append(data, '\n'), atomicfile.Options{Mode: atomicfile.ModeOf(path, 0o600), Durability: atomicfile.Truth}); err != nil {
		return fmt.Errorf("write record: %w", err)
	}
	return nil
}

// ReadRecord reports whether a record exists separately from its completion
// state. Invalid or unreadable records are errors and must not be overwritten.
func ReadRecord(dir string) (Record, bool, error) {
	path := filepath.Join(dir, RecordFilename)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Record{Schema: "v1"}, false, nil
	}
	if err != nil {
		return Record{}, false, fmt.Errorf("read record: %w", err)
	}
	var record Record
	if err := json.Unmarshal(data, &record); err != nil {
		return Record{}, true, fmt.Errorf("read record: %w", err)
	}
	if record.Schema != "v1" {
		return Record{}, true, fmt.Errorf("unsupported record schema %q", record.Schema)
	}
	return record, true, nil
}
