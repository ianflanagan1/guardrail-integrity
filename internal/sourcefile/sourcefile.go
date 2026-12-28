// Package sourcefile decides which of a project's files are its source files,
// as its preset's policy describes them.
package sourcefile

import (
	"fmt"
	"path"
	"strings"

	"github.com/ianflanagan1/guardrail-integrity/internal/policy"
)

// IsNamedAsSource reports whether the file's path alone makes it a source file.
func IsNamedAsSource(file string, sources policy.Sources) bool {
	return matches(sources.PathPattern, file) && !matches(sources.ExceptPattern, file)
}

// MayBeScript reports whether the file's name has no dot and its path isn't left
// out, so that its first line says whether it is a script.
func MayBeScript(file string, sources policy.Sources) bool {
	return !strings.Contains(path.Base(file), ".") && !matches(sources.ExceptPattern, file)
}

// IsScript reports whether the first line of a file's text makes it a script.
func IsScript(text string, sources policy.Sources) bool {
	firstLine, _, _ := strings.Cut(text, "\n")
	return matches(sources.ScriptPattern, firstLine)
}

// matches reports whether the pattern matches the text; an empty one matches
// nothing.
func matches(pattern policy.Pattern, text string) bool {
	return pattern != "" && pattern.Compile().MatchString(text)
}

// CheckNames fails when a file's name has a line break in it, so that a list of
// the files, one to a line, would name others.
func CheckNames(files []string) error {
	for _, file := range files {
		if strings.Contains(file, "\n") {
			return fmt.Errorf("a file's name has a line break in it, so rename it: %q", file)
		}
	}
	return nil
}
