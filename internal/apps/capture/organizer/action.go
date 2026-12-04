package organizer

import (
	"fmt"
	"slices"
	"strings"

	"dgs-toolbox/internal/timeline"
)

// ActionID identifies one concrete execution unit. A Recipe expands into
// Actions; a Recipe is never itself an Action.
type ActionID string

const (
	ActionDailyAppend     ActionID = "obsidian.daily.append"
	ActionCaptureArchive  ActionID = "capture.archive"
	ActionAppleNoteCreate ActionID = "apple.notes.create"
	ActionReminderCreate  ActionID = "apple.reminders.create"
	ActionReminderAtPlace ActionID = "apple.reminders.at_place"
	ActionCalendarCreate  ActionID = "apple.calendar.create"
	ActionGPXAppend       ActionID = "gpx.daily.append"
)

// ActionDefinition says what an Action is: its label, what it requires, and how
// it names the thing it will write. It says nothing about any one Capture.
type ActionDefinition struct {
	ID    ActionID
	Label string
	// Effects say what this Action does outside the Capture, in the terms a
	// reader needs before running it: what it creates, what it changes, and
	// what it does not undo. Declared here rather than written into a screen,
	// so the TUI and the generated reference say the same thing.
	Effects  []string
	Required []FieldRequirement
	// Parameters are how the Action behaves rather than what it needs: a
	// default answers for almost every Capture, and the occasional one wants
	// something else. Declared here so a new Action arrives with its own,
	// without the screens that show them learning anything about it.
	Parameters []ParameterDefinition
	// Target resolves the concrete destination for one Capture, relative to
	// whatever root the Action writes under. It returns an empty string when
	// the inputs it needs are still missing, so an unresolved target stays
	// visible instead of being invented.
	Target func(Context) string
	// Run carries the Action out. It returns a reason when there was nothing
	// left to do, and the empty string when it wrote: an Action that writes
	// nothing owes the reader why, and "skipped" on its own is not an answer
	// anyone can act on months later. An unavailable Action plans and
	// explains itself, and refuses execution.
	Run         func(Context, ActionPlan) (skipped string, err error)
	Unavailable bool
	// UsesPosition says the Action writes the Capture's position somewhere,
	// whether or not it names coordinates as a requirement: the location note
	// draws it from a template. A caller offers a map for the position when an
	// enabled Action uses it, since that is when a wrong one does harm.
	UsesPosition bool
}

// ParameterDefinition is one knob of an Action. Default reads the configured
// value, so the layers stay ordered: what the Action ships with, what the
// configuration says, and what this one Capture was given.
type ParameterDefinition struct {
	Name    string
	Label   string
	Input   InputType
	Default func(Settings) string
}

// ParameterSection is the heading a Capture is written under. It is the same
// name in the Action, the record, and a Recipe file.
const ParameterSection = "section"

// ActionPlan is what one enabled Action will do to one Capture. Definition is
// the what; Plan is the where and the with-what.
type ActionPlan struct {
	Action  ActionID
	Label   string
	Target  string
	Missing []FieldRequirement
}

// Ready reports whether every requirement of this Action is met.
func (p ActionPlan) Ready() bool { return len(p.Missing) == 0 }

type actionStrategy interface {
	id() ActionID
	definition() ActionDefinition
	target(Context) string
	run(Context, ActionPlan) (string, error)
}

// The list is the display order. Zero-value strategies contain no
// initialization dependency on the actions they resolve at runtime.
var actionStrategies = []actionStrategy{
	dailyNoteAction{},
	dailyGPXAction{},
	reminderAction{},
	placeReminderAction{},
	appleNoteAction{},
	calendarAction{},
}

type unavailableAction struct{}

func (unavailableAction) run(Context, ActionPlan) (string, error) {
	return "", fmt.Errorf("action is not implemented")
}

func bindAction(strategy actionStrategy) ActionDefinition {
	def := strategy.definition()
	def.ID = strategy.id()
	def.Target = strategy.target
	def.Run = strategy.run
	return def
}

// reminderListParameter is the list a reminder is written into. Empty is the
// list Reminders files new reminders in.
func reminderListParameter() ParameterDefinition {
	return ParameterDefinition{
		Name:    ParameterList,
		Label:   "List",
		Input:   InputText,
		Default: func(settings Settings) string { return settings.ReminderList },
	}
}

// Actions lists the registered strategies in display order.
func Actions() []ActionDefinition {
	definitions := make([]ActionDefinition, 0, len(actionStrategies))
	for _, strategy := range actionStrategies {
		definitions = append(definitions, bindAction(strategy))
	}
	return definitions
}

// UsesPosition reports whether any of the enabled Actions of a Recipe writes
// the Capture's position.
func UsesPosition(recipe Recipe, enabled []ActionID) bool {
	for _, id := range recipe.Actions {
		if def, ok := LookupAction(id); ok && def.UsesPosition && slices.Contains(enabled, id) {
			return true
		}
	}
	return false
}

// LookupAction returns the definition of an Action: a registered one, or a
// timeline's, which exists for any name the timelines file may hold.
func LookupAction(id ActionID) (ActionDefinition, bool) {
	for _, strategy := range actionStrategies {
		if strategy.id() == id {
			return bindAction(strategy), true
		}
	}
	if name, ok := strings.CutPrefix(string(id), TimelineActionPrefix); ok && timeline.ValidName(name) {
		return timelineAction(name), true
	}
	return ActionDefinition{}, false
}

// dayOf takes the date half of an RFC 3339 timestamp without converting it to
// local time, matching how Capture renders timestamps elsewhere.
func (p ActionPlan) String() string {
	return fmt.Sprintf("%s -> %s", p.Action, p.Target)
}
