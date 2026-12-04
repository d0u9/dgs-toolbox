package diag

// Severity says whether a problem left its file out.
type Severity int

const (
	// Warning leaves the file loaded.
	Warning Severity = iota
	// Error leaves the file out.
	Error
)

func (s Severity) String() string {
	if s == Error {
		return "error"
	}
	return "warning"
}

// Problem is something wrong in the folder.
type Problem struct {
	Severity Severity
	// Path may be relative to the source root.
	Path    string
	Message string
}
