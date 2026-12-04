package organizer

type calendarAction struct{ unavailableAction }

func (calendarAction) id() ActionID { return ActionCalendarCreate }

func (calendarAction) definition() ActionDefinition {
	return ActionDefinition{

		Label:   "Calendar event",
		Effects: []string{"Creates a calendar event", "Never edits an existing event, so running twice makes two"},
		Required: []FieldRequirement{
			text(FieldTitle, "Title"),
			// An all-day event needs no start time, so the requirement is
			// conditional rather than always asked for.
			{
				Field:    FieldStartAt,
				Label:    "Start",
				Required: true,
				Input:    InputDateTime,
				When:     func(ctx Context) bool { return ctx.String(FieldAllDay) != "true" },
			},
		},
		Unavailable: true,
	}
}

func (calendarAction) target(ctx Context) string {
	return ctx.String(FieldTitle)
}
