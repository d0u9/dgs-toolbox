package organizer

type dailyGPXAction struct{}

func (dailyGPXAction) id() ActionID { return ActionGPXAppend }

func (dailyGPXAction) definition() ActionDefinition {
	return ActionDefinition{
		Label: "Daily GPX waypoint", UsesPosition: true,
		Effects: []string{"Adds the Capture's position as a timed waypoint to the day's Capture GPX", "Writes nothing when that GPX already contains this Capture's id", "Refuses to modify a GPX not written by dgs"},
		Required: []FieldRequirement{
			{Field: FieldCreatedAt, Label: "Created", Required: true, Input: InputText},
			{Field: FieldCoordinates, Label: "Position", Required: true, Input: InputText},
			optional(multiline(FieldContent, "Note")),
		},
	}
}

func (dailyGPXAction) target(ctx Context) string {
	return dailyGPXPath(ctx)
}

func (dailyGPXAction) run(ctx Context, plan ActionPlan) (string, error) {
	return appendToDailyGPX(ctx, plan)
}
