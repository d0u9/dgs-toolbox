package organizer

type reminderAction struct{}

func (reminderAction) id() ActionID { return ActionReminderCreate }

func (reminderAction) definition() ActionDefinition {
	return ActionDefinition{

		Label: "Reminder",
		Effects: []string{
			"Creates a reminder in Apple Reminders, due at the given time, with the Capture's text as its notes",
			"Writes nothing the second time: the reminder's notes carry the Capture's id, and a list already holding it is left alone",
			"Never edits or deletes a reminder; deleting it is how it is created again",
		},
		Required: []FieldRequirement{
			text(FieldTitle, "Title"),
			{Field: FieldDueAt, Label: "Due", Required: true, Input: InputDateTime},
		},
		Parameters: []ParameterDefinition{reminderListParameter()},
	}
}

func (reminderAction) target(ctx Context) string {
	return reminderTarget(ctx, ActionReminderCreate, ctx.String(FieldDueAt))
}

func (reminderAction) run(ctx Context, plan ActionPlan) (string, error) {
	return createReminder(ctx, plan)
}
