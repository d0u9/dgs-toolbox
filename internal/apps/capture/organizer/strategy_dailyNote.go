package organizer

type dailyNoteAction struct{}

func (dailyNoteAction) id() ActionID { return ActionDailyAppend }

func (dailyNoteAction) definition() ActionDefinition {
	return ActionDefinition{

		Label: "Daily note",
		Effects: []string{
			"Re-encodes the Capture's JPEG pictures, shrunk to the configured size, into the note's picture folder in the vault",
			"Appends the Capture under the configured section as one nested entry that shows those pictures, adding that heading when the note has none",
			"Creates the note from the configured template when the day has none",
			"Refuses a Capture holding a picture that is not a JPEG, before anything is written",
			"Writes nothing the second time: an entry carries the Capture's id and is added once",
		},
		Required: []FieldRequirement{
			{Field: FieldCreatedAt, Label: "Created", Required: true, Input: InputText},
			optional(multiline(FieldContent, "Note")),
		},
		Parameters: []ParameterDefinition{{
			Name:    ParameterSection,
			Label:   "Section",
			Input:   InputText,
			Default: func(settings Settings) string { return settings.section() },
		}},
	}
}

func (dailyNoteAction) target(ctx Context) string {
	target, _ := dailyNotePath(ctx)
	return target
}

func (dailyNoteAction) run(ctx Context, plan ActionPlan) (string, error) {
	return appendToDailyNote(ctx, plan)
}
