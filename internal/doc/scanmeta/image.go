package scanmeta

import (
	"bytes"
	"dgs-toolbox/internal/imaging"
	"fmt"
	"image"
	"image/color"
	"strings"

	// Registered for image.DecodeConfig, which reads a header rather than the
	// pixels: the size and colour model of a scan come out of a few hundred
	// bytes, not out of decoding a 40-megapixel photograph.
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	"github.com/rwcarlsen/goexif/exif"
	"github.com/rwcarlsen/goexif/tiff"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

// ReadImage reads a camera or scanner image — the remaining 1% of an archive.
//
// An image is never converted to PDF. A conversion rewrites the bytes, which
// throws away the original and changes the digest that identifies it.
//
// It holds one page, has no paper size, and is its own single image stream: the
// file's bytes are what the second digest and both thumbnails are made from.
func ReadImage(data []byte) (Info, error) {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		// A format this build cannot decode is still a file worth filing. It
		// keeps its metadata from EXIF, is marked as having no render, and the
		// inbox stays drainable.
		info := Info{Kind: KindImage, Pages: 1, ImageError: fmt.Sprintf("read image header: %v", err)}
		applyEXIF(&info, data)
		return info, nil
	}
	info := Info{
		Kind:  KindImage,
		Pages: 1,
		Images: []Image{{
			Page:       1,
			Width:      config.Width,
			Height:     config.Height,
			Bits:       colorModelBits(config),
			ColorSpace: colorModelName(config),
			Format:     strings.ToLower(format),
			Bytes:      data,
			// An image is its own render: the file already holds a picture an
			// image library reads, so there is nothing to decode it into.
			Rendered:       data,
			RenderedFormat: strings.ToLower(format),
		}},
	}
	applyEXIF(&info, data)
	return info, nil
}

// applyEXIF fills in what the camera or scanner recorded. A file with no EXIF
// at all is ordinary — a screenshot, a re-saved scan — and leaves the fields
// empty rather than failing the read.
func applyEXIF(info *Info, data []byte) {
	decoded, _ := exif.Decode(bytes.NewReader(data))
	if decoded == nil {
		return
	}
	info.Producer = strings.TrimSpace(strings.Join(nonEmpty(
		stringTag(decoded, exif.Make),
		stringTag(decoded, exif.Model),
	), " "))
	if captured, err := imaging.EXIFCaptureTime(decoded); err == nil {
		info.CreatedAt = captured.String()
	}
}

func stringTag(decoded *exif.Exif, name exif.FieldName) string {
	tag, err := decoded.Get(name)
	if err != nil {
		return ""
	}
	if tag.Format() == tiff.StringVal {
		value, err := tag.StringVal()
		if err != nil {
			return ""
		}
		return strings.TrimRight(strings.TrimSpace(value), "\x00")
	}
	return strings.Trim(tag.String(), `"`)
}

func nonEmpty(values ...string) []string {
	kept := make([]string, 0, len(values))
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			kept = append(kept, strings.TrimSpace(value))
		}
	}
	return kept
}

func colorModelName(config image.Config) string {
	switch config.ColorModel {
	case color.GrayModel, color.Gray16Model:
		return "DeviceGray"
	case color.CMYKModel:
		return "DeviceCMYK"
	default:
		return "DeviceRGB"
	}
}

func colorModelBits(config image.Config) int {
	switch config.ColorModel {
	case color.Gray16Model, color.RGBA64Model, color.NRGBA64Model:
		return 16
	default:
		return 8
	}
}
