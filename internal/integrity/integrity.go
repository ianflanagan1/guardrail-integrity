// Package integrity checks a project against its preset's policy, and lists the
// project's source files.
package integrity

import (
	"fmt"
	"maps"

	"github.com/ianflanagan1/guardrail-integrity/internal/policy"
	"github.com/ianflanagan1/guardrail-integrity/internal/sourcefile"
	"github.com/ianflanagan1/guardrail-integrity/internal/weakness"
)

// Policies reads a preset's policy.
type Policies interface {
	ReadPins(file string) ([]policy.Pin, error)
	// ReadPinned gives the text of the file that pins pin, for the policy in
	// file.
	ReadPinned(file string, pin policy.Pin) (string, error)
	ReadSteps(file string) ([][]policy.Check, error)
	ReadSources(file string) (policy.Sources, error)
}

// Files reads the project's files, by their paths from its directory.
type Files interface {
	// Text gives what a file holds, which is nothing when there is no file.
	Text(path string) (string, error)
	IsFile(path string) bool
	Exists(path string) bool
}

// Commands runs commands in the project's directory.
type Commands interface {
	// Output gives what a shell command prints, whether or not it succeeds.
	Output(command string) (string, error)
}

// Listing lists the project's files.
type Listing interface {
	// Paths gives the files that are tracked, or untracked and not ignored.
	Paths() ([]string, error)
}

// Checker checks a project against a policy.
type Checker struct {
	policies Policies
	files    Files
	commands Commands
	listing  Listing
}

// NewChecker returns a Checker that reads through the ports given.
func NewChecker(policies Policies, files Files, commands Commands, listing Listing) *Checker {
	return &Checker{policies: policies, files: files, commands: commands, listing: listing}
}

// Lister lists a project's source files.
type Lister struct {
	policies Policies
	files    Files
	listing  Listing
}

// NewLister returns a Lister that reads through the ports given.
func NewLister(policies Policies, files Files, listing Listing) *Lister {
	return &Lister{policies: policies, files: files, listing: listing}
}

// List gives the source files of the project, in git's order, as the policy in
// policyFile describes them.
func (l *Lister) List(policyFile string) ([]string, error) {
	sources, err := l.policies.ReadSources(policyFile)
	if err != nil {
		return nil, err
	}
	paths, err := sourcePaths(l.files, l.listing, sources)
	if err != nil {
		return nil, err
	}
	if err := sourcefile.CheckNames(paths); err != nil {
		return nil, err
	}
	return paths, nil
}

// Check runs the steps of the policy in policyFile in order, and gives the lines
// to show for the first that doesn't hold, or none when all do.
func (c *Checker) Check(policyFile string) ([]string, error) {
	steps, err := c.policies.ReadSteps(policyFile)
	if err != nil {
		return nil, err
	}
	pins, err := c.pinValues(policyFile)
	if err != nil {
		return nil, err
	}
	for _, checks := range steps {
		lines, err := c.step(policyFile, checks, pins)
		if err != nil {
			return nil, err
		}
		if len(lines) > 0 {
			return lines, nil
		}
	}
	return []string{}, nil
}

// pinValues gives what fills the placeholders of the policy's pins.
func (c *Checker) pinValues(policyFile string) (map[string]string, error) {
	pins, err := c.policies.ReadPins(policyFile)
	if err != nil {
		return nil, err
	}
	values := map[string]string{}
	for _, pin := range pins {
		text, err := c.policies.ReadPinned(policyFile, pin)
		if err != nil {
			return nil, err
		}
		release, ok := weakness.Release(pin, text)
		if !ok {
			return nil, fmt.Errorf("%s: %s pins no release for %s", policyFile, pin.File, pin.Name)
		}
		maps.Copy(values, weakness.PinValues(pin, release))
	}
	return values, nil
}

func (c *Checker) step(policyFile string, checks []policy.Check, pins map[string]string) ([]string, error) {
	heading := ""
	var problems []string
	for _, check := range checks {
		heading = check.Heading
		found, err := c.finder(policyFile, check.Rule, pins)()
		if err != nil {
			return nil, err
		}
		problems = append(problems, found...)
	}
	return weakness.Report(heading, problems), nil
}

// finder returns the function that reads what the rule is about and gives its
// problems.
func (c *Checker) finder(policyFile string, rule policy.Rule, pins map[string]string) func() ([]string, error) {
	switch rule := rule.(type) {
	case policy.CommandPrints:
		return judge(c.commands.Output, rule.Command, func(text string) []string { return weakness.CommandPrints(rule, pins, text) })
	case policy.FieldEquals:
		return judge(c.files.Text, rule.File, func(text string) []string { return weakness.FieldEquals(rule, pins, text) })
	case policy.FieldEmpty:
		return judge(c.files.Text, rule.File, func(text string) []string { return weakness.FieldEmpty(rule, pins, text) })
	case policy.OnlyKeys:
		return judge(c.files.Text, rule.File, func(text string) []string { return weakness.OnlyKeys(rule, pins, text) })
	case policy.LinePresent:
		return judge(c.files.Text, rule.File, func(text string) []string { return weakness.LinePresent(rule, pins, text) })
	case policy.LineAbsent:
		return judge(c.files.Text, rule.File, func(text string) []string { return weakness.LineAbsent(rule, pins, text) })
	case policy.PathAbsent:
		return func() ([]string, error) {
			if c.files.Exists(rule.Path) {
				return weakness.PathPresent(rule, pins), nil
			}
			return []string{}, nil
		}
	case policy.SourcesLack:
		return func() ([]string, error) {
			problems, err := c.sourceProblems(policyFile, rule)
			if err != nil {
				return nil, err
			}
			return problems, nil
		}
	}
	panic(fmt.Sprintf("unknown Rule %T", rule))
}

// judge returns the function that gives what decide makes of what read gives for
// name: a file's text, or what a command prints.
func judge(read func(name string) (string, error), name string, decide func(text string) []string) func() ([]string, error) {
	return func() ([]string, error) {
		text, err := read(name)
		if err != nil {
			return nil, err
		}
		return decide(text), nil
	}
}

func (c *Checker) sourceProblems(policyFile string, rule policy.SourcesLack) ([]string, error) {
	sources, err := c.policies.ReadSources(policyFile)
	if err != nil {
		return nil, err
	}
	paths, err := sourcePaths(c.files, c.listing, sources)
	if err != nil {
		return nil, err
	}
	var problems []string
	for _, path := range paths {
		text, err := c.files.Text(path)
		if err != nil {
			return nil, err
		}
		problems = append(problems, weakness.SourcesLack(rule, path, text)...)
	}
	return problems, nil
}

func sourcePaths(files Files, listing Listing, sources policy.Sources) ([]string, error) {
	paths, err := listing.Paths()
	if err != nil {
		return nil, err
	}
	found := make([]string, 0, len(paths))
	for _, path := range paths {
		ok, err := isSource(files, path, sources)
		if err != nil {
			return nil, err
		}
		if ok {
			found = append(found, path)
		}
	}
	return found, nil
}

func isSource(files Files, path string, sources policy.Sources) (bool, error) {
	if !files.IsFile(path) {
		return false, nil
	}
	if sourcefile.IsNamedAsSource(path, sources) {
		return true, nil
	}
	if !sourcefile.MayBeScript(path) {
		return false, nil
	}
	text, err := files.Text(path)
	if err != nil {
		return false, err
	}
	return sourcefile.IsScript(text, sources), nil
}
