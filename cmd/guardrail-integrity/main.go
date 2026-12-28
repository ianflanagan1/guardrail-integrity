// Command guardrail-integrity checks that nothing in a project weakens the
// guardrails its preset sets up, as the preset's policy file describes them.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/ianflanagan1/clikit"
	"github.com/ianflanagan1/guardrail-integrity/internal/cli"
	"github.com/ianflanagan1/guardrail-integrity/internal/commands"
	"github.com/ianflanagan1/guardrail-integrity/internal/environment"
	"github.com/ianflanagan1/guardrail-integrity/internal/gitcli"
	"github.com/ianflanagan1/guardrail-integrity/internal/integrity"
	"github.com/ianflanagan1/guardrail-integrity/internal/policyfile"
	"github.com/ianflanagan1/guardrail-integrity/internal/projectfiles"
)

const programName = "guardrail-integrity"

func main() {
	program := clikit.Program[cli.Dependencies]{
		Name:     programName,
		Commands: cli.NewCommands(),
		Setup:    setup,
	}
	if err := clikit.Run(program, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, programName+":", err)
		os.Exit(1)
	}
}

// setup returns the function that builds the subcommands' dependencies; there
// are no global flags.
func setup(_ *flag.FlagSet) func() (cli.Dependencies, error) {
	return func() (cli.Dependencies, error) {
		policies := policyfile.NewFiles()
		files := projectfiles.NewFiles()
		git := gitcli.NewGit()
		return cli.Dependencies{
			Checker: integrity.NewChecker(policies, files, commands.NewCommands(os.Stderr), git, git, environment.NewVariables()),
			Lister:  integrity.NewLister(policies, files, git),
		}, nil
	}
}
