// Package projectfiles reads the files of the project in the working directory.
package projectfiles

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
)

// Files reads files.
type Files struct{}

// NewFiles returns a Files.
func NewFiles() *Files {
	return &Files{}
}

// Text gives what the file at path holds, which is nothing when there is no
// file.
func (f *Files) Text(path string) (string, error) {
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.EISDIR) || errors.Is(err, syscall.ENOTDIR) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", path, err)
	}
	return string(content), nil
}

// IsFile reports whether path names a regular file, following a symbolic link.
func (f *Files) IsFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// Exists reports whether anything is at path, following a symbolic link.
func (f *Files) Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
