package gpxfile

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"dgs-toolbox/internal/atomicfile"
	"dgs-toolbox/internal/geo"
	"dgs-toolbox/internal/verifiedcopy"
)

// ErrExists is returned by Create when the file is already there.
var ErrExists = fmt.Errorf("file already exists: %w", fs.ErrExist)

// Creator identifies GPX files written by dgs and eligible for in-place edits.
const Creator = "dgs-toolbox"

// EncodeTracks writes tracks as <trk> elements, each segment a <trkseg>. Only
// what a Point holds is written: position, and elevation, time, satellites and
// HDOP when present, and the source of a point that was not recorded.
func EncodeTracks(w io.Writer, tracks []Track) error {
	var b bytes.Buffer
	for _, trk := range tracks {
		b.WriteString("  <trk>\n")
		if trk.Name != "" {
			b.WriteString("    <name>")
			_ = xml.EscapeText(&b, []byte(trk.Name))
			b.WriteString("</name>\n")
		}
		if trk.Type != "" {
			b.WriteString("    ")
			writeType(&b, trk.Type)
			b.WriteString("\n")
		}
		writeExtensions(&b, "    ", trk.Lang, trk.Translations)
		for _, seg := range trk.Segments {
			b.WriteString("    <trkseg>\n")
			for _, pt := range seg.Points {
				fmt.Fprintf(&b, `      <trkpt lat="%s" lon="%s">`, coordinate(pt.Lat), coordinate(pt.Lon))
				if pt.HasElevation {
					fmt.Fprintf(&b, "<ele>%s</ele>", strconv.FormatFloat(pt.Elevation, 'f', -1, 64))
				}
				if !pt.Time.IsZero() {
					fmt.Fprintf(&b, "<time>%s</time>", pt.Time.UTC().Format(time.RFC3339Nano))
				}
				if pt.Source != "" {
					b.WriteString("<src>")
					_ = xml.EscapeText(&b, []byte(pt.Source))
					b.WriteString("</src>")
				}
				if pt.HasSatellites {
					fmt.Fprintf(&b, "<sat>%d</sat>", pt.Satellites)
				}
				if pt.HasHDOP {
					fmt.Fprintf(&b, "<hdop>%s</hdop>", strconv.FormatFloat(pt.HDOP, 'f', -1, 64))
				}
				b.WriteString("</trkpt>\n")
			}
			b.WriteString("    </trkseg>\n")
		}
		b.WriteString("  </trk>\n")
	}
	_, err := w.Write(b.Bytes())
	return err
}

// coordinate keeps seven decimals, about a centimetre.
func coordinate(degrees float64) string { return strconv.FormatFloat(degrees, 'f', 7, 64) }

// Create writes a new GPX 1.1 file holding tracks. It refuses to replace a
// file that is already there.
func Create(path string, name string, tracks []Track) error {
	return CreateWith(path, name, nil, tracks)
}

// CreateWith writes a new GPX 1.1 file holding routes, then tracks, as GPX
// orders them. It refuses to replace a file that is already there.
func CreateWith(path string, name string, routes []Route, tracks []Track) error {
	return CreateAll(path, name, nil, routes, tracks)
}

// CreateAll writes a new GPX 1.1 file holding waypoints, routes and tracks,
// in the order GPX gives them. It refuses to replace a file that is already
// there.
func CreateAll(path string, name string, waypoints []Waypoint, routes []Route, tracks []Track) error {
	return CreateNamed(path, File{Name: name}, waypoints, routes, tracks)
}

// CreateNamed is CreateAll with the file named as named is: its Name, the
// Lang of it, which is the file's default, and its Translations, written in
// its <metadata>. Nothing else of named is read.
func CreateNamed(path string, named File, waypoints []Waypoint, routes []Route, tracks []Track) error {
	name, lang, translated := named.Name, named.Lang, named.Translations
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<gpx version="1.1" creator="` + Creator + `" xmlns="http://www.topografix.com/GPX/1/1">` + "\n")
	if name != "" || hasTranslations(lang, translated) {
		b.WriteString("  <metadata>")
		if name != "" {
			b.WriteString("<name>")
			_ = xml.EscapeText(&b, []byte(name))
			b.WriteString("</name>")
		}
		writeExtensions(&b, "", lang, translated)
		b.WriteString("</metadata>\n")
	}
	for _, wpt := range waypoints {
		writeWaypoint(&b, wpt)
	}
	for _, rte := range routes {
		writeRoute(&b, rte)
	}
	if err := EncodeTracks(&b, tracks); err != nil {
		return err
	}
	b.WriteString("</gpx>\n")
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("%s: %w", path, ErrExists)
	}
	// A recording cannot be made again, so its bytes and its name are
	// flushed before CreateNamed reports success.
	options := atomicfile.Options{Pattern: "." + filepath.Base(path) + ".*.tmp", Mode: 0o644, Umask: true, Durability: atomicfile.Truth}
	return atomicfile.WithStaged(filepath.Dir(path), b.Bytes(), options, func(staged string) error {
		err := verifiedcopy.Publish(staged, path, verifiedcopy.RequireExclusive)
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%s: %w", path, ErrExists)
		}
		if err != nil {
			return err
		}
		return options.Published(filepath.Dir(path))
	})
}

func writeWaypoint(b *bytes.Buffer, wpt Waypoint) {
	fmt.Fprintf(b, "  <wpt lat=\"%s\" lon=\"%s\">", coordinate(wpt.Lat), coordinate(wpt.Lon))
	if wpt.HasElevation {
		fmt.Fprintf(b, "<ele>%s</ele>", strconv.FormatFloat(wpt.Elevation, 'f', -1, 64))
	}
	if !wpt.Time.IsZero() {
		b.WriteString("<time>" + wpt.Time.UTC().Format(time.RFC3339) + "</time>")
	}
	if wpt.Name != "" {
		b.WriteString("<name>")
		_ = xml.EscapeText(b, []byte(wpt.Name))
		b.WriteString("</name>")
	}
	if wpt.Description != "" {
		b.WriteString("<desc>")
		_ = xml.EscapeText(b, []byte(wpt.Description))
		b.WriteString("</desc>")
	}
	writeLinks(b, wpt.Links)
	if wpt.CaptureID != "" || hasTranslations(wpt.Lang, wpt.Translations) {
		b.WriteString("<extensions>")
		writeTranslations(b, wpt.Lang, wpt.Translations)
		if wpt.CaptureID != "" {
			b.WriteString(`<dgs:captureId xmlns:dgs="urn:dgs-toolbox:capture">`)
			_ = xml.EscapeText(b, []byte(wpt.CaptureID))
			b.WriteString("</dgs:captureId>")
		}
		b.WriteString("</extensions>")
	}
	b.WriteString("</wpt>\n")
}

func writeRoute(b *bytes.Buffer, rte Route) {
	b.WriteString("  <rte>\n")
	if rte.Name != "" {
		b.WriteString("    <name>")
		_ = xml.EscapeText(b, []byte(rte.Name))
		b.WriteString("</name>\n")
	}
	writeExtensions(b, "    ", rte.Lang, rte.Translations)
	for _, pt := range rte.Points {
		fmt.Fprintf(b, "    <rtept lat=\"%s\" lon=\"%s\"></rtept>\n", coordinate(pt.Lat), coordinate(pt.Lon))
	}
	b.WriteString("  </rte>\n")
}

// writeExtensions writes an element's translations in an <extensions> of
// their own, on a line at indent; nothing when there are none.
func writeExtensions(b *bytes.Buffer, indent, lang string, names map[string]string) {
	if !hasTranslations(lang, names) {
		return
	}
	b.WriteString(indent + "<extensions>")
	writeTranslations(b, lang, names)
	b.WriteString("</extensions>")
	if indent != "" {
		b.WriteString("\n")
	}
}

func writeLinks(b *bytes.Buffer, links []Link) {
	for _, link := range links {
		b.WriteString(`<link href="`)
		_ = xml.EscapeText(b, []byte(link.Href))
		b.WriteString(`">`)
		if link.Text != "" {
			b.WriteString("<text>")
			_ = xml.EscapeText(b, []byte(link.Text))
			b.WriteString("</text>")
		}
		if link.Type != "" {
			b.WriteString("<type>")
			_ = xml.EscapeText(b, []byte(link.Type))
			b.WriteString("</type>")
		}
		b.WriteString("</link>")
	}
}

// SetWaypointLinks replaces the <desc> and every <link> of the index-th <wpt>
// of a file written by this program, keeping every other byte. The new ones
// go after the waypoint's <ele>, <time> or <name>, as GPX 1.1 orders them. A file created by something else is refused.
func SetWaypointLinks(path string, index int, description string, links []Link) error {
	data, parsed, err := readOurs(path)
	if err != nil {
		return err
	}
	if index < 0 || index >= len(parsed.Waypoints) {
		return fmt.Errorf("%s: no waypoint %d", path, index)
	}
	start, end, err := partSpan(data, PartWaypoint, index)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	element := data[start:end]
	open := bytes.IndexByte(element, '>')
	if open < 0 || element[open-1] == '/' {
		return fmt.Errorf("%s: waypoint %d holds nothing to keep its links in", path, index)
	}
	// Only the waypoint's own children are looked at, not its <extensions>.
	limit := len(element) - len("</wpt>")
	if at := bytes.Index(element, []byte("<extensions")); at >= 0 {
		limit = at
	}
	var kept []byte
	for at := open + 1; at < limit; {
		from, to := childSpan(element[at:limit])
		if from < 0 {
			kept = append(kept, element[at:limit]...)
			break
		}
		kept = append(kept, element[at:at+from]...)
		at += to
	}
	insert := 0
	for _, tag := range []string{"ele", "time", "name"} {
		if at := bytes.Index(kept, []byte("</"+tag+">")); at >= 0 {
			insert = max(insert, at+len("</"+tag+">"))
		}
	}
	var b bytes.Buffer
	b.Write(data[:start])
	b.Write(element[:open+1])
	b.Write(kept[:insert])
	if description != "" {
		b.WriteString("<desc>")
		_ = xml.EscapeText(&b, []byte(description))
		b.WriteString("</desc>")
	}
	writeLinks(&b, links)
	b.Write(kept[insert:])
	b.Write(element[limit:])
	b.Write(data[end:])
	return replaceFile(path, b.Bytes())
}

// childSpan finds the first <desc> or <link> element in data, answering where
// it starts and ends, or -1 when there is none.
func childSpan(data []byte) (int, int) {
	from, to := -1, -1
	for _, tag := range []string{"<desc", "<link"} {
		at := bytes.Index(data, []byte(tag))
		if at < 0 || (from >= 0 && at > from) {
			continue
		}
		open := bytes.IndexByte(data[at:], '>')
		if open < 0 {
			continue
		}
		end := at + open + 1
		if data[end-2] != '/' {
			closing := bytes.Index(data[at:], []byte("</"+tag[1:]+">"))
			if closing < 0 {
				continue
			}
			end = at + closing + len(tag) + 2
		}
		from, to = at, end
	}
	return from, to
}

// Append adds tracks after the last element of an existing GPX file: before
// its closing </gpx>, or before the file's own <extensions>, which GPX 1.1
// requires to come last. The rest of the file is kept byte for byte — its waypoints,
// routes, tracks and anything this package does not read — and the file is
// replaced in one step. A file that does not parse as GPX is refused.
func Append(path string, tracks []Track) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if _, err := Parse(bytes.NewReader(data)); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	end := bytes.LastIndex(data, []byte("</gpx>"))
	if end < 0 {
		return fmt.Errorf("%s: no closing </gpx>", path)
	}
	// A root <extensions> opens after the last track, route and waypoint closes.
	if ext := bytes.LastIndex(data[:end], []byte("<extensions")); ext >= 0 {
		last := max(
			bytes.LastIndex(data[:end], []byte("</trk>")),
			bytes.LastIndex(data[:end], []byte("</rte>")),
			bytes.LastIndex(data[:end], []byte("</wpt>")),
			bytes.LastIndex(data[:end], []byte("</metadata>")),
		)
		if ext > last {
			end = bytes.LastIndex(data[:ext], []byte("\n")) + 1
		}
	}
	var b bytes.Buffer
	b.Write(data[:end])
	if end > 0 && data[end-1] != '\n' {
		b.WriteByte('\n')
	}
	if err := EncodeTracks(&b, tracks); err != nil {
		return err
	}
	b.Write(data[end:])
	return replaceFile(path, b.Bytes())
}

// IsOurs reports whether a parsed file was written by this program, and so
// may be edited in place rather than through a sidecar.
func (f *File) IsOurs() bool { return f != nil && f.Creator == Creator }

// RenameTrack replaces the <name> of the index-th <trk> of a file written by
// this program, keeping every other byte, and replaces the file in one step.
// A file created by something else is refused, so a recording is never
// rewritten.
func RenameTrack(path string, index int, name string) error {
	return RenamePart(path, PartTrack, index, name)
}

// RenamePart replaces the <name> of the index-th <trk>, <rte> or <wpt> of a
// file written by this program, keeping every other byte. A file created by
// something else is refused.
func RenamePart(path string, part Part, index int, name string) error {
	data, parsed, err := readOurs(path)
	if err != nil {
		return err
	}
	if index < 0 || index >= parsed.count(part) {
		return fmt.Errorf("%s: no %s %d", path, part, index)
	}
	start, end, err := partSpan(data, part, index)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	var escaped bytes.Buffer
	if err := xml.EscapeText(&escaped, []byte(name)); err != nil {
		return err
	}
	var b bytes.Buffer
	b.Write(data[:start])
	textFrom, textTo := elementSpan(data[start:end], "name")
	if textFrom < 0 {
		// The part has no <name>: it opens one right after its own tag.
		tag := bytes.IndexByte(data[start:end], '>')
		if tag < 0 {
			return fmt.Errorf("%s: %s %d is not closed", path, part, index)
		}
		b.Write(data[start : start+tag+1])
		if name != "" {
			b.WriteString("\n    <name>")
			b.Write(escaped.Bytes())
			b.WriteString("</name>")
		}
		b.Write(data[start+tag+1 : end])
	} else {
		b.Write(data[start : start+textFrom])
		b.Write(escaped.Bytes())
		b.Write(data[start+textTo : end])
	}
	b.Write(data[end:])
	return replaceFile(path, b.Bytes())
}

// SetTrackType replaces the <type> of the index-th <trk> of a file written by
// this program, keeping every other byte; "" takes it out. A track without
// one gets it where GPX 1.1 puts it: after its other children, before its
// <extensions> and its <trkseg>s. A file created by something else is
// refused.
func SetTrackType(path string, index int, kind string) error {
	data, parsed, err := readOurs(path)
	if err != nil {
		return err
	}
	if index < 0 || index >= len(parsed.Tracks) {
		return fmt.Errorf("%s: no trk %d", path, index)
	}
	start, end, err := partSpan(data, PartTrack, index)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	element := data[start:end]
	open := bytes.IndexByte(element, '>')
	if open < 0 || element[open-1] == '/' {
		return fmt.Errorf("%s: trk %d holds nothing to keep a type in", path, index)
	}
	// The track's own children end where its <extensions> or points start;
	// a <link> holds a <type> of its own, so the search starts after the last.
	limit := len(element) - len("</trk>")
	for _, nested := range []string{"<extensions", "<trkseg"} {
		if at := bytes.Index(element, []byte(nested)); at >= 0 && at < limit {
			limit = at
		}
	}
	from := open + 1
	if at := bytes.LastIndex(element[:limit], []byte("</link>")); at >= 0 {
		from = at + len("</link>")
	}
	var b bytes.Buffer
	b.Write(data[:start])
	at := bytes.Index(element[from:limit], []byte("<type>"))
	switch {
	case at >= 0:
		at += from
		to := bytes.Index(element[at:limit], []byte("</type>"))
		if to < 0 {
			return fmt.Errorf("%s: trk %d: <type> is not closed", path, index)
		}
		to += at + len("</type>")
		if kind == "" {
			// The line it sits on goes with it.
			for at > 0 && (element[at-1] == ' ' || element[at-1] == '\t') {
				at--
			}
			if at > 0 && element[at-1] == '\n' {
				at--
			}
			b.Write(element[:at])
			b.Write(element[to:])
			break
		}
		b.Write(element[:at])
		writeType(&b, kind)
		b.Write(element[to:])
	case kind == "":
		return nil
	default:
		// After the last of the track's own children.
		at := len(bytes.TrimRight(element[:limit], " \t\r\n"))
		b.Write(element[:at])
		b.WriteString("\n    ")
		writeType(&b, kind)
		b.Write(element[at:])
	}
	b.Write(data[end:])
	return replaceFile(path, b.Bytes())
}

func writeType(b *bytes.Buffer, kind string) {
	b.WriteString("<type>")
	_ = xml.EscapeText(b, []byte(kind))
	b.WriteString("</type>")
}

// ErrNotOurs is returned when a file this program did not write would be
// changed in place.
var ErrNotOurs = errors.New("the file was not written by " + Creator)

// AddWaypoint inserts one standalone <wpt> into a dgs-created GPX, preserving
// its tracks, routes and embedded state byte for byte.
func AddWaypoint(path string, waypoint Waypoint) error {
	if math.IsNaN(waypoint.Lat) || math.IsNaN(waypoint.Lon) || math.Abs(waypoint.Lat) > 90 || math.Abs(waypoint.Lon) > 180 {
		return errors.New("waypoint coordinates are outside the globe")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	file, err := Parse(bytes.NewReader(data))
	if err != nil {
		return err
	}
	if !file.IsOurs() {
		return fmt.Errorf("%s: %w", path, ErrNotOurs)
	}
	end := bytes.LastIndex(data, []byte("</gpx>"))
	if end < 0 {
		return errors.New("GPX root is not closed")
	}
	for _, tag := range [][]byte{[]byte("<rte>"), []byte("<trk>")} {
		if at := bytes.Index(data, tag); at >= 0 && at < end {
			end = at
		}
	}
	// A waypoint or the metadata may have its own <extensions>; only the
	// root extension is a boundary for adding another waypoint.
	if ext := bytes.LastIndex(data[:end], []byte("<extensions")); ext >= 0 {
		last := max(bytes.LastIndex(data[:end], []byte("</wpt>")), bytes.LastIndex(data[:end], []byte("</rte>")), bytes.LastIndex(data[:end], []byte("</trk>")), bytes.LastIndex(data[:end], []byte("</metadata>")))
		if ext > last {
			end = ext
		}
	}
	var b bytes.Buffer
	b.Write(data[:end])
	writeWaypoint(&b, waypoint)
	b.Write(data[end:])
	return replaceFile(path, b.Bytes())
}

// elementSpan finds the text of the first <tag> of element, before any nested
// <trkseg>. It returns the offsets its text starts and ends at, or -1 when the
// element has no such child.
func elementSpan(element []byte, tag string) (int, int) {
	limit := len(element)
	// A name inside a point of the element is not the element's own.
	for _, nested := range []string{"<trkseg", "<trkpt", "<rtept"} {
		if at := bytes.Index(element, []byte(nested)); at >= 0 && at < limit {
			limit = at
		}
	}
	from := bytes.Index(element[:limit], []byte("<"+tag+">"))
	if from < 0 {
		return -1, -1
	}
	to := bytes.Index(element[from:limit], []byte("</"+tag+">"))
	if to < 0 {
		return -1, -1
	}
	return from + len("<"+tag+">"), from + to
}

// replaceFile writes data over path through a temporary file in its folder,
// so a reader sees either the old file or the new one.
func replaceFile(path string, data []byte) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	return atomicfile.Write(path, data, atomicfile.Options{
		Pattern: "." + filepath.Base(path) + ".*.tmp", Mode: info.Mode().Perm(), Durability: atomicfile.Truth,
	})
}

// Part names the three kinds of element a file holds one after another.
type Part string

const (
	PartTrack    Part = "trk"
	PartRoute    Part = "rte"
	PartWaypoint Part = "wpt"
)

// RemovePart takes the index-th <trk>, <rte> or <wpt> out of a file written
// by this program, keeping every other byte, and replaces the file in one
// step. A file created by something else is refused, so a recording is never
// rewritten.
func RemovePart(path string, part Part, index int) error {
	data, parsed, err := readOurs(path)
	if err != nil {
		return err
	}
	if index < 0 || index >= parsed.count(part) {
		return fmt.Errorf("%s: no %s %d", path, part, index)
	}
	start, end, err := partSpan(data, part, index)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	// The line the element sits on goes with it, so no blank line is left.
	for start > 0 && (data[start-1] == ' ' || data[start-1] == '\t') {
		start--
	}
	if end < len(data) && data[end] == '\n' {
		end++
	}
	var b bytes.Buffer
	b.Write(data[:start])
	b.Write(data[end:])
	return replaceFile(path, b.Bytes())
}

// MoveWaypoint puts the index-th <wpt> of a file written by this program at
// another position, keeping everything else it holds. A file created by
// something else is refused.
func MoveWaypoint(path string, index int, position geo.LatLon) error {
	if math.IsNaN(position.Lat) || math.IsNaN(position.Lon) || math.Abs(position.Lat) > 90 || math.Abs(position.Lon) > 180 {
		return errors.New("waypoint coordinates are outside the globe")
	}
	data, parsed, err := readOurs(path)
	if err != nil {
		return err
	}
	if index < 0 || index >= len(parsed.Waypoints) {
		return fmt.Errorf("%s: no waypoint %d", path, index)
	}
	start, end, err := partSpan(data, PartWaypoint, index)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	open := bytes.IndexByte(data[start:end], '>')
	if open < 0 {
		return fmt.Errorf("%s: waypoint %d is not closed", path, index)
	}
	tag := string(data[start : start+open+1])
	for attribute, value := range map[string]string{"lat": coordinate(position.Lat), "lon": coordinate(position.Lon)} {
		replaced, err := setAttribute(tag, attribute, value)
		if err != nil {
			return fmt.Errorf("%s: waypoint %d: %w", path, index, err)
		}
		tag = replaced
	}
	var b bytes.Buffer
	b.Write(data[:start])
	b.WriteString(tag)
	b.Write(data[start+open+1:])
	return replaceFile(path, b.Bytes())
}

// AddRoute inserts one <rte> into a file written by this program, before its
// tracks, as GPX orders a document. A file created by something else is
// refused.
func AddRoute(path string, route Route) error {
	data, _, err := readOurs(path)
	if err != nil {
		return err
	}
	end := bytes.LastIndex(data, []byte("</gpx>"))
	if end < 0 {
		return fmt.Errorf("%s: no closing </gpx>", path)
	}
	for _, tag := range [][]byte{[]byte("<trk>"), []byte("<trk ")} {
		if at := bytes.Index(data, tag); at >= 0 && at < end {
			end = at
		}
	}
	// Only the root's own <extensions>, after every part, bounds the routes;
	// a waypoint or the metadata may hold one of its own.
	if ext := bytes.LastIndex(data[:end], []byte("<extensions")); ext >= 0 {
		last := max(bytes.LastIndex(data[:end], []byte("</wpt>")), bytes.LastIndex(data[:end], []byte("</rte>")), bytes.LastIndex(data[:end], []byte("</metadata>")))
		if ext > last {
			end = ext
		}
	}
	for end > 0 && (data[end-1] == ' ' || data[end-1] == '\t') {
		end--
	}
	var b bytes.Buffer
	b.Write(data[:end])
	writeRoute(&b, route)
	b.Write(data[end:])
	return replaceFile(path, b.Bytes())
}

// readOurs reads a GPX this program wrote, refusing any other file so a
// recording is never rewritten.
func readOurs(path string) ([]byte, *File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	parsed, err := Parse(bytes.NewReader(data))
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	if !parsed.IsOurs() {
		return nil, nil, fmt.Errorf("%s: %w", path, ErrNotOurs)
	}
	return data, parsed, nil
}

func (f *File) count(part Part) int {
	switch part {
	case PartTrack:
		return len(f.Tracks)
	case PartRoute:
		return len(f.Routes)
	}
	return len(f.Waypoints)
}

// setAttribute replaces the value of one attribute of an opening tag.
func setAttribute(tag, name, value string) (string, error) {
	at := strings.Index(tag, " "+name+"=")
	if at < 0 {
		return "", fmt.Errorf("no %s attribute", name)
	}
	quote := at + len(name) + 2
	if quote >= len(tag) || (tag[quote] != '"' && tag[quote] != '\'') {
		return "", fmt.Errorf("the %s attribute is not quoted", name)
	}
	end := strings.IndexByte(tag[quote+1:], tag[quote])
	if end < 0 {
		return "", fmt.Errorf("the %s attribute is not closed", name)
	}
	return tag[:quote+1] + value + tag[quote+1+end:], nil
}

// partSpan returns the byte range of the index-th <trk>, <rte> or <wpt>
// element, from its opening angle bracket to the end of its closing tag. The
// elements nested inside them — <trkseg>, <trkpt>, <rtept> — start with the
// same letters and are passed over.
func partSpan(data []byte, part Part, index int) (int, int, error) {
	open, seen := []byte("<"+string(part)), 0
	at := 0
	for {
		next := bytes.Index(data[at:], open)
		if next < 0 {
			return 0, 0, fmt.Errorf("no %s %d", part, index)
		}
		start := at + next
		after := data[start+len(open):]
		at = start + len(open)
		if len(after) == 0 || (after[0] != '>' && after[0] != '/' && after[0] != ' ' && after[0] != '\t' && after[0] != '\n' && after[0] != '\r') {
			continue // <trkseg>, <trkpt> or <rtept>
		}
		if seen != index {
			seen++
			continue
		}
		tag := bytes.IndexByte(data[start:], '>')
		if tag < 0 {
			return 0, 0, fmt.Errorf("%s %d is not closed", part, index)
		}
		// An element written as <wpt … /> holds nothing and ends with its tag.
		if data[start+tag-1] == '/' {
			return start, start + tag + 1, nil
		}
		stop := bytes.Index(data[start:], []byte("</"+string(part)+">"))
		if stop < 0 {
			return 0, 0, fmt.Errorf("%s %d is not closed", part, index)
		}
		return start, start + stop + len("</"+string(part)+">"), nil
	}
}

// ReorderParts puts the <trk>, <rte> or <wpt> elements of a file written by
// this program in another order, keeping every byte of each element. order is
// the current index of the element that goes first, then second, and so on,
// so it names every element of that kind exactly once. A file created by
// something else is refused, so a recording is never rewritten.
//
// Only whitespace may separate the elements: anything else between them — a
// comment, an extension — belongs to a place in the file this cannot keep, so
// the file is left as it is.
func ReorderParts(path string, part Part, order []int) error {
	data, parsed, err := readOurs(path)
	if err != nil {
		return err
	}
	count := parsed.count(part)
	if len(order) != count {
		return fmt.Errorf("%s: %d %s in the file, %d in the order", path, count, part, len(order))
	}
	seen := make([]bool, count)
	for _, index := range order {
		if index < 0 || index >= count || seen[index] {
			return fmt.Errorf("%s: the order does not name every %s once", path, part)
		}
		seen[index] = true
	}
	// The elements as they are on disk, each with the indentation before it.
	type span struct{ start, end int }
	spans := make([]span, count)
	for i := range spans {
		start, end, err := partSpan(data, part, i)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		for start > 0 && (data[start-1] == ' ' || data[start-1] == '\t') {
			start--
		}
		spans[i] = span{start, end}
	}
	if count < 2 {
		return nil
	}
	for i := 1; i < count; i++ {
		if spans[i].start < spans[i-1].end {
			return fmt.Errorf("%s: the %s elements overlap", path, part)
		}
		if between := bytes.TrimSpace(data[spans[i-1].end:spans[i].start]); len(between) > 0 {
			return fmt.Errorf("%s: something sits between the %s elements; they are left as they are", path, part)
		}
	}
	same := true
	for i, index := range order {
		if i != index {
			same = false
			break
		}
	}
	if same {
		return nil
	}
	var b bytes.Buffer
	b.Write(data[:spans[0].start])
	for i, index := range order {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.Write(data[spans[index].start:spans[index].end])
	}
	b.Write(data[spans[count-1].end:])
	return replaceFile(path, b.Bytes())
}

// SetName replaces the <metadata><name> of a file written by this program,
// keeping every other byte. A file without <metadata> or <name> gets one;
// an empty name leaves an empty <name>. A file created by something else is
// refused.
func SetName(path, name string) error {
	data, _, err := readOurs(path)
	if err != nil {
		return err
	}
	var escaped bytes.Buffer
	if err := xml.EscapeText(&escaped, []byte(name)); err != nil {
		return err
	}
	var b bytes.Buffer
	if open := bytes.Index(data, []byte("<metadata>")); open >= 0 {
		end := bytes.Index(data[open:], []byte("</metadata>"))
		if end < 0 {
			return fmt.Errorf("%s: <metadata> is not closed", path)
		}
		body := open + len("<metadata>")
		from, to := elementSpan(data[body:open+end], "name")
		if from < 0 {
			b.Write(data[:body])
			b.WriteString("<name>")
			b.Write(escaped.Bytes())
			b.WriteString("</name>")
			b.Write(data[body:])
		} else {
			b.Write(data[:body+from])
			b.Write(escaped.Bytes())
			b.Write(data[body+to:])
		}
		return replaceFile(path, b.Bytes())
	}
	root := bytes.Index(data, []byte("<gpx"))
	if root < 0 {
		return fmt.Errorf("%s: no <gpx> element", path)
	}
	tag := bytes.IndexByte(data[root:], '>')
	if tag < 0 {
		return fmt.Errorf("%s: <gpx> is not closed", path)
	}
	at := root + tag + 1
	b.Write(data[:at])
	b.WriteString("\n  <metadata><name>")
	b.Write(escaped.Bytes())
	b.WriteString("</name></metadata>")
	b.Write(data[at:])
	return replaceFile(path, b.Bytes())
}
