package gpxedit

import (
	"dgs-toolbox/internal/geo/gpxfile"
	"dgs-toolbox/internal/geo/sidecar"
	"regexp"
	"strings"
)

// photoName is how a published photo is named: the first 12 hex digits of
// its SHA-256 and .webp.
var photoName = regexp.MustCompile(`^[0-9a-f]{12}\.webp$`)

// SplitLinks parts a waypoint's links into its photos — those into the GPX's
// own photo folder — and the rest, which are kept as they are.
func SplitLinks(links []gpxfile.Link, dir string) (others []gpxfile.Link, photos []sidecar.Photo) {
	for _, link := range links {
		name, ok := strings.CutPrefix(link.Href, dir+"/")
		if ok && photoName.MatchString(name) {
			photos = append(photos, sidecar.Photo{Name: name, Caption: link.Text})
		} else {
			others = append(others, link)
		}
	}
	return others, photos
}

// PhotoLinks are the links a waypoint is written with: the ones it keeps, and
// one per photo in order.
func PhotoLinks(others []gpxfile.Link, photos []sidecar.Photo, dir string) []gpxfile.Link {
	links := append([]gpxfile.Link(nil), others...)
	for _, photo := range photos {
		links = append(links, gpxfile.Link{Href: dir + "/" + photo.Name, Text: photo.Caption, Type: "image/webp"})
	}
	return links
}

func ValidPhotoName(name string) bool { return photoName.MatchString(name) }
