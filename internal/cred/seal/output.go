package seal

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// OutputPath rejects invalid paths before configuration discovery or decryption.
// Publication still checks for racing destination creation.
func OutputPath(kind, source, output string) (string, error) {
	if kind != "encrypt" && kind != "decrypt" {
		return "", fmt.Errorf("unknown operation %q", kind)
	}
	if strings.TrimSpace(source) == "" {
		return "", fmt.Errorf("source path must not be empty")
	}
	info, err := SourceInfo(source, kind == "encrypt")
	if err != nil {
		return "", err
	}
	if output == "" {
		source, err = filepath.EvalSymlinks(source)
		if err != nil {
			return "", err
		}
		if info.IsDir() {
			source, err = filepath.Abs(source)
			if err != nil {
				return "", err
			}
			if filepath.Dir(source) == source {
				return "", fmt.Errorf("cannot infer output for filesystem root; use -o <destination>")
			}
		}
		if kind == "encrypt" {
			output = source + ".age"
			if info.IsDir() {
				output = source + ArchiveSuffix + ".age"
			}
		} else {
			if !strings.HasSuffix(source, ".age") || filepath.Base(source) == ".age" {
				return "", fmt.Errorf("cannot infer output from %q: use -o <destination> or a .age source name", source)
			}
			output = strings.TrimSuffix(source, ".age")
		}
	}
	if strings.TrimSpace(output) == "" || strings.ContainsRune(output, '\x00') {
		return "", fmt.Errorf("output path must not be empty or contain NUL")
	}
	if output == "-" {
		return "", fmt.Errorf("stdout output (-o -) is not supported; choose a destination file")
	}
	if _, err := os.Lstat(output); err == nil {
		return "", fmt.Errorf("output %q already exists; choose another path with -o (nothing was overwritten)", output)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("check output %q: %w", output, err)
	}
	if kind == "encrypt" {
		parent, err := os.Stat(filepath.Dir(output))
		if err != nil {
			return "", fmt.Errorf("output directory: %w (create it first or choose another path with -o)", err)
		}
		if !parent.IsDir() {
			return "", fmt.Errorf("output parent must be a directory")
		}
	}
	return output, nil
}
