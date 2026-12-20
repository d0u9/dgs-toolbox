//go:build !darwin && !linux && !windows

package logging

import (
	"errors"
	"os"
)

func openPrivate(string, bool) (*os.File, error) {
	return nil, errors.New("private diagnostic logs are unsupported on this platform")
}
