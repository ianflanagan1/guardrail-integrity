// Package cli is guardrail-integrity's command line: its subcommands, which
// clikit runs.
package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/ianflanagan1/clikit"
	"github.com/ianflanagan1/guardrail-integrity/internal/integrity"
)

// Dependencies is what the subcommands need: the orchestrators of the use cases.
type Dependencies struct {
	Checker *integrity.Checker
	Lister  *integrity.Lister
}

// NewCommands returns guardrail-integrity's subcommands, in the order usage
// lists them.
func NewCommands() []clikit.Command[Dependencies] {
	return []clikit.Command[Dependencies]{
		{Name: "check", Summary: "check that the project in the working directory meets <policy>, a preset's TOML file, and show the problems of the first step that doesn't hold", Run: runCheck},
		{Name: "files", Summary: "print the project's source files, as <policy> describes them, one to a line", Run: runFiles},
	}
}

// runCheck fails with the problems of the first step that doesn't hold.
func runCheck(invocation clikit.Invocation[Dependencies]) error {
	policyFile, dependencies, err := load(invocation)
	if err != nil {
		return err
	}
	problems, err := dependencies.Checker.Check(policyFile)
	if err != nil {
		return err
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "\n"))
	}
	return nil
}

func runFiles(invocation clikit.Invocation[Dependencies]) error {
	policyFile, dependencies, err := load(invocation)
	if err != nil {
		return err
	}
	files, err := dependencies.Lister.List(policyFile)
	if err != nil {
		return err
	}
	var lines strings.Builder
	for _, file := range files {
		lines.WriteString(file + "\n")
	}
	_, err = io.WriteString(invocation.Stdout, lines.String())
	return err
}

// load gives the one argument, the policy's file, and the dependencies.
func load(invocation clikit.Invocation[Dependencies]) (string, Dependencies, error) {
	if err := invocation.FlagSet.Parse(invocation.Arguments); err != nil {
		return "", Dependencies{}, err
	}
	if invocation.FlagSet.NArg() != 1 {
		return "", Dependencies{}, fmt.Errorf("%s: give one file, the preset's policy", invocation.FlagSet.Name())
	}
	dependencies, err := invocation.Load()
	if err != nil {
		return "", Dependencies{}, err
	}
	return invocation.FlagSet.Arg(0), dependencies, nil
}
