package imaging

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/rwcarlsen/goexif/exif"
	"github.com/rwcarlsen/goexif/tiff"
)

const cameraClock = "2006:01:02 15:04:05"

var ErrNoCaptureTime = errors.New("no readable capture date")

// CaptureTime keeps a camera's clock reading and whether it declared an offset.
// An offset-free value uses UTC internally only to carry the wall clock.
type CaptureTime struct {
	Time      time.Time
	hasOffset bool
}

func ParseCaptureTime(date, offset string) (CaptureTime, error) {
	date, offset = strings.TrimSpace(date), strings.TrimSpace(offset)
	if offset != "" {
		if value, err := time.Parse(cameraClock+"-07:00", date+offset); err == nil {
			return CaptureTime{Time: value, hasOffset: true}, nil
		}
	}
	value, err := time.Parse(cameraClock, date)
	if err != nil {
		return CaptureTime{}, fmt.Errorf("%w: %v", ErrNoCaptureTime, err)
	}
	return CaptureTime{Time: value}, nil
}

func (c CaptureTime) String() string {
	if c.hasOffset {
		return c.Time.Format(time.RFC3339)
	}
	return c.Time.Format("2006-01-02T15:04:05")
}

func (c CaptureTime) EXIF() (date, offset string) {
	if c.Time.IsZero() {
		return "", ""
	}
	if c.hasOffset {
		offset = c.Time.Format("-07:00")
	}
	return c.Time.Format(cameraClock), offset
}

func EXIFCaptureTime(decoded *exif.Exif) (CaptureTime, error) {
	date := exifString(decoded, exif.DateTimeOriginal)
	generic, original := exifOffsets(decoded)
	if date == "" {
		return ParseCaptureTime(exifString(decoded, exif.DateTime), generic)
	}
	if original == "" {
		original = generic
	}
	return ParseCaptureTime(date, original)
}

func exifString(decoded *exif.Exif, field exif.FieldName) string {
	tag, err := decoded.Get(field)
	if err != nil {
		return ""
	}
	value, _ := tag.StringVal()
	return strings.TrimSpace(strings.TrimRight(value, "\x00"))
}

// The pinned goexif decoder does not assign names to these EXIF 2.31 tags.
func exifOffsets(decoded *exif.Exif) (generic, original string) {
	pointer, err := decoded.Get(exif.ExifIFDPointer)
	if err != nil {
		return "", ""
	}
	offset, err := pointer.Int(0)
	if err != nil || offset < 0 || offset >= len(decoded.Raw) {
		return "", ""
	}
	reader := bytes.NewReader(decoded.Raw)
	_, _ = reader.Seek(int64(offset), io.SeekStart)
	ifd, _, err := tiff.DecodeDir(reader, decoded.Tiff.Order)
	if err != nil {
		return "", ""
	}
	for _, tag := range ifd.Tags {
		if tag.Id == 0x9010 {
			generic, _ = tag.StringVal()
		}
		if tag.Id == 0x9011 {
			original, _ = tag.StringVal()
		}
	}
	return strings.TrimRight(generic, "\x00"), strings.TrimRight(original, "\x00")
}

type exifReader struct {
	io.Reader
	err error
}

func (r *exifReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		r.err = err
	}
	return n, err
}

// ReadCaptureTime reads EXIF from JPEG, TIFF, or a raw EXIF block and keeps
// transport errors separate from files without metadata.
func ReadCaptureTime(input io.Reader) (CaptureTime, error) {
	reader := &exifReader{Reader: input}
	metadata, err := exif.Decode(reader)
	if reader.err != nil {
		return CaptureTime{}, reader.err
	}
	if metadata == nil {
		return CaptureTime{}, fmt.Errorf("%w: %v", ErrNoCaptureTime, err)
	}
	return EXIFCaptureTime(metadata)
}
