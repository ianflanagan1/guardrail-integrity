// Package gitcli lists the files of the project in the working directory with
// git.
package gitcli

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

// Git runs git.
type Git struct{}

// NewGit returns a Git.
func NewGit() *Git {
	return &Git{}
}

// Paths gives the files under the working directory that are tracked, or
// untracked and not ignored.
func (g *Git) Paths() ([]string, error) {
	// Without -z, git puts a name that isn't plain ASCII in quotes, with escapes
	command := exec.Command("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("listing the project's files with git: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return strings.FieldsFunc(string(output), func(character rune) bool { return character == 0 }), nil
}
