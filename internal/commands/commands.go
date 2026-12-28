// Package commands runs the commands a policy names, in the working directory.
package commands

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os/exec"
)

// Commands runs shell commands.
type Commands struct {
	stderr io.Writer
}

// NewCommands returns a Commands that sends what the commands print to standard
// error to stderr.
func NewCommands(stderr io.Writer) *Commands {
	return &Commands{stderr: stderr}
}

// Output gives what command prints when run with sh -c, whether or not it
// succeeds.
func (c *Commands) Output(command string) (string, error) {
	shell := exec.Command("sh", "-c", command)
	var stdout bytes.Buffer
	shell.Stdout, shell.Stderr = &stdout, c.stderr
	err := shell.Run()
	if _, ok := errors.AsType[*exec.ExitError](err); err != nil && !ok {
		return "", fmt.Errorf("running %s: %w", command, err)
	}
	return stdout.String(), nil
}
