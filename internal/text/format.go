package text

import (
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"time"
)

func Bytes(size int64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}
	units := []string{"KiB", "MiB", "GiB", "TiB"}
	value := float64(size)
	unit := "B"
	for _, candidate := range units {
		value /= 1024
		unit = candidate
		if value < 1024 {
			break
		}
	}
	return fmt.Sprintf("%.1f %s", value, unit)
}

func ClockDuration(duration time.Duration) string {
	seconds := int64(duration.Round(time.Second) / time.Second)
	if seconds < 0 {
		seconds = 0
	}
	hours, remainder := seconds/3600, seconds%3600
	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, remainder/60, remainder%60)
	}
	return fmt.Sprintf("%d:%02d", remainder/60, remainder%60)
}

func MinuteDuration(d time.Duration) string {
	if d <= 0 {
		return "no time"
	}
	d = d.Round(time.Minute)
	return fmt.Sprintf("%dh %02dm", int(d.Hours()), int(d.Minutes())%60)
}

// Truncate clips at terminal cell boundaries, with a trailing ellipsis.
func Truncate(s string, width int) string {
	if width < 1 {
		return ""
	}
	return ansi.Truncate(s, width, "…")
}
