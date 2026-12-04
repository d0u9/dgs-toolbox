package photoencode

import (
	"bytes"
	"encoding/binary"
	"testing"

	"dgs-toolbox/internal/imaging"
)

func TestCompactExifKeepsCameraClockAndOffset(t *testing.T) {
	for _, test := range []struct {
		offset, want string
	}{{"+12:00", "2026-10-01T00:15:00+12:00"}, {"", "2026-10-01T00:15:00"}} {
		raw := compactExif(binary.LittleEndian, "2026:10:01 00:15:00", test.offset, nil)
		captured, err := imaging.ReadCaptureTime(bytes.NewReader(raw))
		if err != nil || captured.String() != test.want {
			t.Fatalf("capture time = %q, %v, want %q", captured.String(), err, test.want)
		}
		var m metadata
		m.exif = raw[6:]
		if err := m.readExif(); err != nil || m.offset != test.offset || m.date != "2026:10:01 00:15:00" {
			t.Fatalf("encoder metadata = %q %q: %v", m.date, m.offset, err)
		}
	}
}
