package photo

import (
	"dgs-toolbox/internal/apps/photo/photofile"
	"path/filepath"
	"strings"

	"dgs-toolbox/internal/apps/photo/postprocess"
)

// captureDays reads one capture day per shot under root, keyed by photofile.PairKey:
// a RAW and its JPG are one shot, dated by the JPG when there is one. A shot
// whose date cannot be read maps to "".
func captureDays(root string, files []scannedFile) map[string]string {
	chosen := map[string]string{}
	for _, file := range files {
		if !postprocess.IsPhoto(file.path) {
			continue
		}
		key := photofile.PairKey(file.path)
		if prior, ok := chosen[key]; !ok || (!isJPEGName(prior) && isJPEGName(file.path)) {
			chosen[key] = file.path
		}
	}
	days := make(map[string]string, len(chosen))
	for key, path := range chosen {
		taken, err := postprocess.CaptureDate(filepath.Join(root, filepath.FromSlash(path)))
		if err == nil {
			days[key] = taken.Format(photofile.DayLayout)
		} else {
			days[key] = ""
		}
	}
	return days
}

func isJPEGName(path string) bool {
	extension := strings.ToUpper(filepath.Ext(path))
	return extension == ".JPG" || extension == ".JPEG"
}

// withinRange keeps the files whose shot was taken in r. Files with no
// readable capture day — videos, or photos without EXIF — are left out and
// returned, since their day is unknown.
func withinRange(files []scannedFile, days map[string]string, r photofile.DateRange) (in []scannedFile, undated []string) {
	for _, file := range files {
		day := days[photofile.PairKey(file.path)]
		switch {
		case day == "":
			undated = append(undated, file.path)
		case r.Contains(day):
			in = append(in, file)
		}
	}
	return in, undated
}
