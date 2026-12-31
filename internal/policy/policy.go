// Package policy holds a preset's policy: what must hold in a project for the
// preset's guardrails to apply to it, with the functions that parse it from
// TOML. README.md gives the file's format.
package policy

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/ianflanagan1/tomlconfig"
)

// version is the only version of the format this package reads.
const version = 3

var (
	placeholder = regexp.MustCompile(`\{([a-z][a-z0-9.-]*)\}`)
	pinName     = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
)

// Pattern is a regular expression, which is valid.
type Pattern string

// Compile gives the regular expression.
func (p Pattern) Compile() *regexp.Regexp {
	return regexp.MustCompile(string(p))
}

// Template is a text with placeholders, such as {php}, each of which has
// something to fill it.
type Template string

// Fill gives the text with each placeholder replaced by the value under its
// name.
func (t Template) Fill(values map[string]string) string {
	return placeholder.ReplaceAllStringFunc(string(t), func(found string) string {
		return values[strings.Trim(found, "{}")]
	})
}

// Pointer is a JSON Pointer to a member of an object, such as /require/php.
type Pointer string

// Keys gives the keys that lead to the member.
func (p Pointer) Keys() []string {
	keys := strings.Split(string(p), "/")[1:]
	for i, key := range keys {
		keys[i] = strings.ReplaceAll(strings.ReplaceAll(key, "~1", "/"), "~0", "~")
	}
	return keys
}

// Pin is a release the preset pins, read from the file that pins it, so that
// it is written once. File is from the policy's own directory. Pattern has one
// group, the release, and is tried on each line.
type Pin struct {
	Name    string
	File    string
	Pattern Pattern
}

// Sources says which of the files git lists are the project's source files:
// those whose path PathPattern matches, and scripts, the files with no dot in
// their name whose first line ScriptPattern matches, but for any whose path
// ExceptPattern matches. An empty pattern here matches nothing.
type Sources struct {
	PathPattern   Pattern
	ExceptPattern Pattern
	ScriptPattern Pattern
}

// Check is a rule and the heading of the step it is in, which is empty when the
// step's messages stand alone.
type Check struct {
	Heading string
	Rule    Rule
}

// Rule is one thing that must hold in the project.
//
//sumtype:decl
type Rule interface {
	isRule()
}

// CommandPrints is that a shell command prints a value.
type CommandPrints struct {
	Command string
	Value   Template
	Message Template
}

// FieldEquals is that a field of a JSON file has a value.
type FieldEquals struct {
	File    string
	Field   Pointer
	Value   Template
	Message Template
}

// FieldEmpty is that a field of a JSON file is missing, null, false or an empty
// string.
type FieldEmpty struct {
	File    string
	Field   Pointer
	Message Template
}

// OnlyKeys is that each top-level table of a JSON file whose key Tables matches
// holds only keys that Allowed matches.
type OnlyKeys struct {
	File    string
	Tables  Pattern
	Allowed Pattern
	Message Template
}

// KeysAbsent is that a JSON file has no top-level key that Keys matches.
type KeysAbsent struct {
	File    string
	Keys    Pattern
	Message Template
}

// LineEquals is that what the one group of Pattern matches, in the first line
// of a file that Pattern matches, is a value.
type LineEquals struct {
	File    string
	Pattern Pattern
	Value   Template
	Message Template
}

// LinePresent is that a line of a file matches a pattern.
type LinePresent struct {
	File    string
	Pattern Pattern
	Message Template
}

// LineAbsent is that no line of a file matches a pattern, or there is no file.
type LineAbsent struct {
	File    string
	Pattern Pattern
	Message Template
}

// PathAbsent is that nothing is at a path.
type PathAbsent struct {
	Path    string
	Message Template
}

// FileSame is that the file at Path holds what the preset's file Copy does.
// Copy is from the policy's own directory. Missing is the message when nothing
// is at Path.
type FileSame struct {
	Path    string
	Copy    string
	Missing Template
	Message Template
}

// GitHooks is that git runs the hooks in a directory of the project. It holds
// in CI, which commits nothing.
type GitHooks struct {
	Directory string
	Message   Template
}

// SourcesLack is that no line of a source file matches a pattern.
type SourcesLack struct {
	Pattern Pattern
}

func (CommandPrints) isRule() {}

func (FieldEquals) isRule() {}

func (FieldEmpty) isRule() {}

func (OnlyKeys) isRule() {}

func (KeysAbsent) isRule() {}

func (LineEquals) isRule() {}

func (LinePresent) isRule() {}

func (LineAbsent) isRule() {}

func (PathAbsent) isRule() {}

func (FileSame) isRule() {}

func (GitHooks) isRule() {}

func (SourcesLack) isRule() {}

// CheckVersion fails when the policy isn't in the version of the format this
// package reads.
func CheckVersion(data tomlconfig.Data) error {
	found, err := data.Int("version")
	if err != nil {
		return err
	}
	if found != version {
		return fmt.Errorf("version: must be %d, not %d", version, found)
	}
	return nil
}

// ParsePins reads the policy's pins.
func ParsePins(data tomlconfig.Data) ([]Pin, error) {
	tables, err := data.Tables("pins")
	if err != nil {
		return nil, err
	}
	pins, err := parseEach(tables, parsePin)
	if err != nil {
		return nil, err
	}
	return pins, nil
}

func parsePin(table tomlconfig.Data) (Pin, error) {
	name, nameErr := tomlconfig.ParseKey(table, "name", tomlconfig.Data.String, checkPinName)
	file, fileErr := table.String("file-from-policy-directory")
	pattern, patternErr := tomlconfig.ParseKey(table, "pattern", tomlconfig.Data.String, parseGroupPattern)
	if nameErr != nil || fileErr != nil || patternErr != nil {
		return Pin{}, errors.Join(nameErr, fileErr, patternErr)
	}
	return Pin{Name: name, File: file, Pattern: pattern}, nil
}

func checkPinName(name string) (string, error) {
	if !pinName.MatchString(name) {
		return "", fmt.Errorf("must be lowercase letters, digits and hyphens, not %q", name)
	}
	return name, nil
}

// ParseSources reads which files are the project's source files.
func ParseSources(data tomlconfig.Data) (Sources, error) {
	table, err := data.Table("sources")
	if err != nil {
		return Sources{}, err
	}
	path, pathErr := tomlconfig.ParseKey(table, "path-pattern", tomlconfig.Data.String, parsePattern)
	except, exceptErr := tomlconfig.ParseKey(table, "excluded-path-pattern", tomlconfig.Data.String, parsePattern)
	script, scriptErr := tomlconfig.ParseKey(table, "script-first-line-pattern", tomlconfig.Data.String, parsePattern)
	if pathErr != nil || exceptErr != nil || scriptErr != nil {
		return Sources{}, errors.Join(pathErr, exceptErr, scriptErr)
	}
	return Sources{PathPattern: path, ExceptPattern: except, ScriptPattern: script}, nil
}

// ParseSteps reads the policy's steps, each as its checks.
func ParseSteps(data tomlconfig.Data) ([][]Check, error) {
	pins, err := ParsePins(data)
	if err != nil {
		return nil, err
	}
	known := make([]string, 0, 2*len(pins))
	for _, pin := range pins {
		known = append(known, pin.Name, MinorName(pin.Name))
	}
	tables, err := data.Tables("steps")
	if err != nil {
		return nil, err
	}
	steps, err := parseEach(tables, func(table tomlconfig.Data) ([]Check, error) {
		checks, err := parseStep(table, known)
		if err != nil {
			return nil, err
		}
		return checks, nil
	})
	if err != nil {
		return nil, err
	}
	return steps, nil
}

// MinorName is the placeholder's name for a pin's release without its last
// part.
func MinorName(pin string) string {
	return pin + ".minor"
}

func parseStep(table tomlconfig.Data, known []string) ([]Check, error) {
	heading, err := table.String("heading")
	if err != nil {
		return nil, err
	}
	tables, err := table.Tables("checks")
	if err != nil {
		return nil, err
	}
	if len(tables) == 0 {
		return nil, fmt.Errorf("the step %q has no checks", heading)
	}
	ruleLists, err := parseEach(tables, func(table tomlconfig.Data) ([]Rule, error) {
		rules, err := parseRules(table, known)
		if err != nil {
			return nil, err
		}
		return rules, nil
	})
	if err != nil {
		return nil, err
	}
	checks := make([]Check, 0, len(ruleLists))
	for _, rule := range slices.Concat(ruleLists...) {
		check, err := parseCheck(heading, rule)
		if err != nil {
			return nil, err
		}
		checks = append(checks, check)
	}
	return checks, nil
}

func parseCheck(heading string, rule Rule) (Check, error) {
	if strings.Contains(heading, "\n") {
		return Check{}, fmt.Errorf("a heading must be one line, not %q", heading)
	}
	return Check{Heading: heading, Rule: rule}, nil
}

// ruleParser reads the table of one check, whose templates may use the known
// placeholders. It gives a rule for each path when its kind takes several.
type ruleParser func(table tomlconfig.Data, known []string) ([]Rule, error)

func parseRules(table tomlconfig.Data, known []string) ([]Rule, error) {
	kind, err := table.String("kind")
	if err != nil {
		return nil, err
	}
	parse, ok := parserOf(kind)
	if !ok {
		return nil, fmt.Errorf("no kind of check is called %q", kind)
	}
	rules, err := parse(table, known)
	if err != nil {
		return nil, err
	}
	return rules, nil
}

func parserOf(kind string) (ruleParser, bool) {
	switch kind {
	case "command-prints":
		return oneRule(parseCommandPrints), true
	case "field-equals":
		return oneRule(parseFieldEquals), true
	case "field-empty":
		return oneRule(parseFieldEmpty), true
	case "only-keys":
		return oneRule(parseOnlyKeys), true
	case "keys-absent":
		return oneRule(parseKeysAbsent), true
	case "line-equals":
		return oneRule(parseLineEquals), true
	case "line-present":
		return oneRule(parseLinePresent), true
	case "line-absent":
		return oneRule(parseLineAbsent), true
	case "paths-absent":
		return parsePathsAbsent, true
	case "files-same":
		return parseFilesSame, true
	case "git-hooks":
		return oneRule(parseGitHooks), true
	case "sources-lack":
		return oneRule(parseSourcesLack), true
	default:
		return nil, false
	}
}

func oneRule[R Rule](parse func(table tomlconfig.Data, known []string) (R, error)) ruleParser {
	return func(table tomlconfig.Data, known []string) ([]Rule, error) {
		rule, err := parse(table, known)
		if err != nil {
			return nil, err
		}
		return []Rule{rule}, nil
	}
}

func parseCommandPrints(table tomlconfig.Data, known []string) (CommandPrints, error) {
	command, commandErr := table.String("command")
	value, valueErr := templateAt(table, "value", known)
	message, messageErr := templateAt(table, "message", known, "actual")
	if commandErr != nil || valueErr != nil || messageErr != nil {
		return CommandPrints{}, errors.Join(commandErr, valueErr, messageErr)
	}
	return CommandPrints{Command: command, Value: value, Message: message}, nil
}

func parseFieldEquals(table tomlconfig.Data, known []string) (FieldEquals, error) {
	file, fileErr := table.String("file")
	field, fieldErr := tomlconfig.ParseKey(table, "field", tomlconfig.Data.String, parsePointer)
	value, valueErr := templateAt(table, "value", known)
	message, messageErr := templateAt(table, "message", known, "actual")
	if fileErr != nil || fieldErr != nil || valueErr != nil || messageErr != nil {
		return FieldEquals{}, errors.Join(fileErr, fieldErr, valueErr, messageErr)
	}
	return FieldEquals{File: file, Field: field, Value: value, Message: message}, nil
}

func parseFieldEmpty(table tomlconfig.Data, known []string) (FieldEmpty, error) {
	file, fileErr := table.String("file")
	field, fieldErr := tomlconfig.ParseKey(table, "field", tomlconfig.Data.String, parsePointer)
	message, messageErr := templateAt(table, "message", known, "actual")
	if fileErr != nil || fieldErr != nil || messageErr != nil {
		return FieldEmpty{}, errors.Join(fileErr, fieldErr, messageErr)
	}
	return FieldEmpty{File: file, Field: field, Message: message}, nil
}

func parseOnlyKeys(table tomlconfig.Data, known []string) (OnlyKeys, error) {
	file, fileErr := table.String("file")
	tables, tablesErr := tomlconfig.ParseKey(table, "tables", tomlconfig.Data.String, parsePattern)
	allowed, allowedErr := tomlconfig.ParseKey(table, "allowed", tomlconfig.Data.String, parsePattern)
	message, messageErr := templateAt(table, "message", known, "found")
	if fileErr != nil || tablesErr != nil || allowedErr != nil || messageErr != nil {
		return OnlyKeys{}, errors.Join(fileErr, tablesErr, allowedErr, messageErr)
	}
	return OnlyKeys{File: file, Tables: tables, Allowed: allowed, Message: message}, nil
}

func parseKeysAbsent(table tomlconfig.Data, known []string) (KeysAbsent, error) {
	file, fileErr := table.String("file")
	keys, keysErr := tomlconfig.ParseKey(table, "keys", tomlconfig.Data.String, parsePattern)
	message, messageErr := templateAt(table, "message", known, "found")
	if fileErr != nil || keysErr != nil || messageErr != nil {
		return KeysAbsent{}, errors.Join(fileErr, keysErr, messageErr)
	}
	return KeysAbsent{File: file, Keys: keys, Message: message}, nil
}

func parseLineEquals(table tomlconfig.Data, known []string) (LineEquals, error) {
	file, fileErr := table.String("file")
	pattern, patternErr := tomlconfig.ParseKey(table, "pattern", tomlconfig.Data.String, parseGroupPattern)
	value, valueErr := templateAt(table, "value", known)
	message, messageErr := templateAt(table, "message", known, "actual")
	if fileErr != nil || patternErr != nil || valueErr != nil || messageErr != nil {
		return LineEquals{}, errors.Join(fileErr, patternErr, valueErr, messageErr)
	}
	return LineEquals{File: file, Pattern: pattern, Value: value, Message: message}, nil
}

func parseLinePresent(table tomlconfig.Data, known []string) (LinePresent, error) {
	file, fileErr := table.String("file")
	pattern, patternErr := tomlconfig.ParseKey(table, "pattern", tomlconfig.Data.String, parsePattern)
	message, messageErr := templateAt(table, "message", known)
	if fileErr != nil || patternErr != nil || messageErr != nil {
		return LinePresent{}, errors.Join(fileErr, patternErr, messageErr)
	}
	return LinePresent{File: file, Pattern: pattern, Message: message}, nil
}

func parseLineAbsent(table tomlconfig.Data, known []string) (LineAbsent, error) {
	file, fileErr := table.String("file")
	pattern, patternErr := tomlconfig.ParseKey(table, "pattern", tomlconfig.Data.String, parsePattern)
	message, messageErr := templateAt(table, "message", known, "line")
	if fileErr != nil || patternErr != nil || messageErr != nil {
		return LineAbsent{}, errors.Join(fileErr, patternErr, messageErr)
	}
	return LineAbsent{File: file, Pattern: pattern, Message: message}, nil
}

func parsePathsAbsent(table tomlconfig.Data, known []string) ([]Rule, error) {
	paths, err := table.Strings("paths")
	if err != nil {
		return nil, err
	}
	message, err := templateAt(table, "message", known, "path")
	if err != nil {
		return nil, err
	}
	rules := make([]Rule, 0, len(paths))
	for _, path := range paths {
		rule, err := parsePathAbsent(path, message)
		if err != nil {
			return nil, err
		}
		rules = append(rules, rule)
	}
	return rules, nil
}

func parsePathAbsent(path string, message Template) (PathAbsent, error) {
	if path == "" {
		return PathAbsent{}, errors.New("a path must not be empty")
	}
	return PathAbsent{Path: path, Message: message}, nil
}

func parseFilesSame(table tomlconfig.Data, known []string) ([]Rule, error) {
	paths, pathsErr := table.Strings("paths")
	directory, directoryErr := table.String("directory-from-policy-directory")
	missing, missingErr := templateAt(table, "message-if-missing", known, "path")
	message, messageErr := templateAt(table, "message", known, "path")
	if pathsErr != nil || directoryErr != nil || missingErr != nil || messageErr != nil {
		return nil, errors.Join(pathsErr, directoryErr, missingErr, messageErr)
	}
	rules := make([]Rule, 0, len(paths))
	for _, path := range paths {
		rule, err := parseFileSame(path, directory, missing, message)
		if err != nil {
			return nil, err
		}
		rules = append(rules, rule)
	}
	return rules, nil
}

func parseFileSame(path string, directory string, missing Template, message Template) (FileSame, error) {
	if path == "" {
		return FileSame{}, errors.New("a path must not be empty")
	}
	return FileSame{Path: path, Copy: directory + "/" + path, Missing: missing, Message: message}, nil
}

func parseGitHooks(table tomlconfig.Data, known []string) (GitHooks, error) {
	directory, directoryErr := table.String("directory-from-repository-root")
	message, messageErr := templateAt(table, "message", known, "actual")
	if directoryErr != nil || messageErr != nil {
		return GitHooks{}, errors.Join(directoryErr, messageErr)
	}
	return GitHooks{Directory: directory, Message: message}, nil
}

func parseSourcesLack(table tomlconfig.Data, _ []string) (SourcesLack, error) {
	pattern, err := tomlconfig.ParseKey(table, "pattern", tomlconfig.Data.String, parsePattern)
	if err != nil {
		return SourcesLack{}, err
	}
	return SourcesLack{Pattern: pattern}, nil
}

func parsePattern(text string) (Pattern, error) {
	if _, err := regexp.Compile(text); err != nil {
		return "", err
	}
	return Pattern(text), nil
}

// parseGroupPattern reads a pattern with one group, for the text to take from a
// line.
func parseGroupPattern(text string) (Pattern, error) {
	pattern, err := parsePattern(text)
	if err != nil {
		return "", err
	}
	if groups := pattern.Compile().NumSubexp(); groups != 1 {
		return "", fmt.Errorf("must have one group, for the text to take from the line, not %d", groups)
	}
	return pattern, nil
}

func parsePointer(text string) (Pointer, error) {
	if !strings.HasPrefix(text, "/") {
		return "", fmt.Errorf("must be a JSON Pointer, such as /require/php, not %q", text)
	}
	return Pointer(text), nil
}

// templateAt reads the template at key, whose placeholders are known ones or
// the check's own.
func templateAt(table tomlconfig.Data, key string, known []string, own ...string) (Template, error) {
	placeholders := slices.Concat(known, own)
	template, err := tomlconfig.ParseKey(table, key, tomlconfig.Data.String, func(text string) (Template, error) {
		parsed, err := parseTemplate(text, placeholders)
		if err != nil {
			return "", err
		}
		return parsed, nil
	})
	if err != nil {
		return "", err
	}
	return template, nil
}

func parseTemplate(text string, known []string) (Template, error) {
	for _, found := range placeholder.FindAllString(text, -1) {
		if !slices.Contains(known, strings.Trim(found, "{}")) {
			return "", fmt.Errorf("nothing fills %s", found)
		}
	}
	return Template(text), nil
}

// parseEach gives what parse makes of each table, or every error it gives.
func parseEach[T any](tables []tomlconfig.Data, parse func(tomlconfig.Data) (T, error)) ([]T, error) {
	values := make([]T, 0, len(tables))
	var errs []error
	for _, table := range tables {
		value, err := parse(table)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		values = append(values, value)
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return values, nil
}
