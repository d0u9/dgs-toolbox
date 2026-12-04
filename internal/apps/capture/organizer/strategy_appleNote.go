package organizer

type appleNoteAction struct{ unavailableAction }

func (appleNoteAction) id() ActionID { return ActionAppleNoteCreate }

func (appleNoteAction) definition() ActionDefinition {
	return ActionDefinition{

		Label:   "Apple note",
		Effects: []string{"Creates a new note in Apple Notes", "Never edits an existing note, so running twice makes two"},
		Required: []FieldRequirement{
			text(FieldTitle, "Title"),
			multiline(FieldContent, "Body"),
		},
		Unavailable: true,
	}
}

func (appleNoteAction) target(ctx Context) string {
	return ctx.String(FieldTitle)
}
