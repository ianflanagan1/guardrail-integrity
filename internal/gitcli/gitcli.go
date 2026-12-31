// Package gitcli asks git about the project in the working directory.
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
	output, err := run("ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return nil, fmt.Errorf("listing the project's files with git: %w", err)
	}
	return strings.FieldsFunc(output, func(character rune) bool { return character == 0 }), nil
}

// Directory gives the directory git runs hooks from, from the top of the
// repository's working tree when it is inside it. Git reads a relative
// core.hooksPath from there, and the project may be a directory below it.
func (g *Git) Directory() (string, error) {
	top, err := run("rev-parse", "--show-toplevel")
	if err != nil {
		return "", fmt.Errorf("asking git where the repository is: %w", err)
	}
	output, err := run("-C", strings.TrimSuffix(top, "\n"), "rev-parse", "--git-path", "hooks")
	if err != nil {
		return "", fmt.Errorf("asking git where its hooks are: %w", err)
	}
	return strings.TrimSuffix(output, "\n"), nil
}

// run gives what git prints, and fails with its error message.
func run(arguments ...string) (string, error) {
	command := exec.Command("git", arguments...)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return string(output), nil
}
