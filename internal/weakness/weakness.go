// Package weakness decides what each rule of a policy finds wrong, from what was
// read for it. Each function gives the lines to show, none when the rule holds.
package weakness

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ianflanagan1/guardrail-integrity/internal/policy"
)

// Release gives the release that the text of the pin's file pins, and false
// when no line of it matches.
func Release(pin policy.Pin, text string) (string, bool) {
	for _, release := range captured(pin.Pattern, text) {
		return release, true
	}
	return "", false
}

// PinValues gives what fills a pin's placeholders: its release, and its release
// without the last part.
func PinValues(pin policy.Pin, release string) map[string]string {
	minor := release
	if before, _, ok := strings.CutLast(release, "."); ok {
		minor = before
	}
	return map[string]string{pin.Name: release, policy.MinorName(pin.Name): minor}
}

// Report gives the lines to show for a step: its heading, when it has one, then
// its problems, and nothing when there are none.
func Report(heading string, problems []string) []string {
	if len(problems) == 0 || heading == "" {
		return problems
	}
	return slices.Concat([]string{heading}, problems)
}

// CommandPrints judges what the command printed, but for newlines at its end.
func CommandPrints(rule policy.CommandPrints, pins map[string]string, printed string) []string {
	return unequal(rule.Value, rule.Message, pins, strings.TrimRight(printed, "\n"))
}

// FieldEquals judges the text of the rule's file.
func FieldEquals(rule policy.FieldEquals, pins map[string]string, text string) []string {
	return unequal(rule.Value, rule.Message, pins, shown(field(text, rule.Field)))
}

// FieldEmpty judges the text of the rule's file.
func FieldEmpty(rule policy.FieldEmpty, pins map[string]string, text string) []string {
	actual := shown(field(text, rule.Field))
	if actual == "" {
		return []string{}
	}
	return []string{rule.Message.Fill(with(pins, "actual", actual))}
}

// OnlyKeys judges the text of the rule's file.
func OnlyKeys(rule policy.OnlyKeys, pins map[string]string, text string) []string {
	tables, allowed := rule.Tables.Compile(), rule.Allowed.Compile()
	var found []string
	for _, table := range members(text) {
		if !tables.MatchString(table.key) {
			continue
		}
		for _, entry := range entries(table.value) {
			if !allowed.MatchString(entry) {
				found = append(found, table.key+"."+entry)
			}
		}
	}
	if len(found) == 0 {
		return []string{}
	}
	return []string{rule.Message.Fill(with(pins, "found", strings.Join(found, ", ")))}
}

// KeysAbsent judges the text of the rule's file.
func KeysAbsent(rule policy.KeysAbsent, pins map[string]string, text string) []string {
	keys := rule.Keys.Compile()
	var found []string
	for _, entry := range members(text) {
		if keys.MatchString(entry.key) {
			found = append(found, entry.key)
		}
	}
	if len(found) == 0 {
		return []string{}
	}
	return []string{rule.Message.Fill(with(pins, "found", strings.Join(found, ", ")))}
}

// LineEquals judges the text of the rule's file. The message shows nothing for a
// file with no line that matches, which never holds.
func LineEquals(rule policy.LineEquals, pins map[string]string, text string) []string {
	for _, actual := range captured(rule.Pattern, text) {
		return unequal(rule.Value, rule.Message, pins, actual)
	}
	return []string{rule.Message.Fill(with(pins, "actual", ""))}
}

// LinePresent judges the text of the rule's file.
func LinePresent(rule policy.LinePresent, pins map[string]string, text string) []string {
	if len(matchingLines(rule.Pattern, text)) > 0 {
		return []string{}
	}
	return []string{rule.Message.Fill(pins)}
}

// LineAbsent judges the text of the rule's file, and gives a problem for each
// line that matches, but for one the same as that before it.
func LineAbsent(rule policy.LineAbsent, pins map[string]string, text string) []string {
	problems := matchingLines(rule.Pattern, text)
	for i, line := range problems {
		problems[i] = rule.Message.Fill(with(pins, "line", line))
	}
	return slices.Compact(problems)
}

// PathPresent gives the problem of something being at the rule's path.
func PathPresent(rule policy.PathAbsent, pins map[string]string) []string {
	return []string{rule.Message.Fill(with(pins, "path", rule.Path))}
}

// FileMissing gives the problem of nothing being at the rule's path.
func FileMissing(rule policy.FileSame, pins map[string]string) []string {
	return []string{rule.Missing.Fill(with(pins, "path", rule.Path))}
}

// FileSame judges the text of the file at the rule's path against that of the
// preset's.
func FileSame(rule policy.FileSame, pins map[string]string, text string, preset string) []string {
	if text == preset {
		return []string{}
	}
	return []string{rule.Message.Fill(with(pins, "path", rule.Path))}
}

// GitHooks judges the directory git runs hooks from, given the environment
// variable CI, which is true in CI.
func GitHooks(rule policy.GitHooks, pins map[string]string, ci string, directory string) []string {
	if ci == "true" || directory == rule.Directory {
		return []string{}
	}
	return []string{rule.Message.Fill(with(pins, "actual", directory))}
}

// SourcesLack judges the text of the source file at path, and shows each line
// that matches after its path and number.
func SourcesLack(rule policy.SourcesLack, path string, text string) []string {
	matching := matchingLines(rule.Pattern, text)
	for i, line := range matching {
		matching[i] = path + ":" + line
	}
	return matching
}

func unequal(value policy.Template, message policy.Template, pins map[string]string, actual string) []string {
	if actual == value.Fill(pins) {
		return []string{}
	}
	return []string{message.Fill(with(pins, "actual", actual))}
}

// captured gives what the pattern's one group matches in each line of text that
// the pattern matches.
func captured(pattern policy.Pattern, text string) []string {
	compiled := pattern.Compile()
	var found []string
	for line := range lines(text) {
		if groups := compiled.FindStringSubmatch(line); groups != nil {
			found = append(found, groups[1])
		}
	}
	return found
}

// matchingLines gives each line of text that matches, after its number and a
// colon.
func matchingLines(pattern policy.Pattern, text string) []string {
	compiled := pattern.Compile()
	matching := []string{}
	number := 0
	for line := range lines(text) {
		number++
		if compiled.MatchString(line) {
			matching = append(matching, fmt.Sprintf("%d:%s", number, line))
		}
	}
	return matching
}
