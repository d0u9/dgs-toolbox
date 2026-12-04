package organizer

import "fmt"

type placeReminderAction struct{}

func (placeReminderAction) id() ActionID { return ActionReminderAtPlace }

func (placeReminderAction) definition() ActionDefinition {
	return ActionDefinition{

		Label:        "Reminder at place",
		UsesPosition: true,
		Effects: []string{
			"Creates a reminder in Apple Reminders that fires on arriving at, or leaving, the Capture's position",
			"Writes nothing the second time: the reminder's notes carry the Capture's id, and a list already holding it is left alone",
			"Fires on a device that has location access for Reminders, usually the phone, once iCloud has synced it",
		},
		Required: []FieldRequirement{
			text(FieldTitle, "Title"),
			{Field: FieldCoordinates, Label: "Position", Required: true, Input: InputText},
		},
		Parameters: []ParameterDefinition{
			{
				Name:    ParameterProximity,
				Label:   "When (arrive/leave)",
				Input:   InputText,
				Default: func(Settings) string { return "arrive" },
			},
			{
				Name:    ParameterRadius,
				Label:   "Radius (m)",
				Input:   InputText,
				Default: func(settings Settings) string { return settings.reminderRadius() },
			},
			reminderListParameter(),
		},
	}
}

func (placeReminderAction) target(ctx Context) string {
	position, ok := ctx.Position()
	if !ok {
		return ""
	}
	when := fmt.Sprintf("%s %.5f, %.5f", ctx.Parameter(ActionReminderAtPlace, ParameterProximity), position.Latitude, position.Longitude)
	return reminderTarget(ctx, ActionReminderAtPlace, when)
}

func (placeReminderAction) run(ctx Context, plan ActionPlan) (string, error) {
	return createPlaceReminder(ctx, plan)
}
