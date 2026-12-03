// Package photofile describes files handled by photo import and organization.
package photofile

import "strings"

// ExtensionKey returns the uppercase lookup key for a file extension, with or
// without its leading dot.
func ExtensionKey(extension string) string {
	return strings.ToUpper(strings.TrimPrefix(extension, "."))
}
