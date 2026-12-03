package geo

import (
	"encoding/json"
	"fmt"
	"io"

	dgsapp "dgs-toolbox/internal/app"
	"dgs-toolbox/internal/desktop/location"
)

func locationAction() dgsapp.Action {
	return dgsapp.Action{ID: "location", Description: "Print this device's current location (macOS).", Flags: []dgsapp.Flag{
		{Name: "json", Shorthand: "j", Kind: dgsapp.KindBool, Usage: "output all location and address fields as JSON"},
		{Name: "format", Shorthand: "f", Default: location.DefaultFormat, Usage: "format with %latitude, %longitude, %altitude, %direction, %speed, %h_accuracy, %v_accuracy, %time, %address, %name, %isoCountryCode, %country, %postalCode, %administrativeArea, %subAdministrativeArea, %locality, %subLocality, %thoroughfare, %subThoroughfare, %region, %timeZone, %time_local"},
		{Name: "verbose", Shorthand: "v", Kind: dgsapp.KindBool, Usage: "print system capabilities and authorization diagnostics"},
		{Name: "version", Kind: dgsapp.KindBool, Usage: "print location command version"},
	}, Run: runLocation}
}

var getLocation = location.Get

func runLocation(_ io.Reader, out io.Writer, _ []string, flags dgsapp.Flags) error {
	if flags.Bool("version") {
		_, err := fmt.Fprintln(out, "dgs geo location version 1")
		return err
	}
	format := flags.String("format")
	result, err := getLocation(flags.Bool("json") || location.NeedsPlacemark(format))
	if flags.Bool("verbose") {
		for _, line := range result.Diagnostics {
			if _, e := fmt.Fprintln(out, line); e != nil {
				return e
			}
		}
	}
	if err != nil {
		return err
	}
	if flags.Bool("json") {
		return json.NewEncoder(out).Encode(result.Values)
	}
	_, err = fmt.Fprintln(out, location.Format(format, result.Values))
	return err
}
