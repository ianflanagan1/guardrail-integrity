package policy_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ianflanagan1/guardrail-integrity/internal/policy"
	"github.com/ianflanagan1/tomlconfig"
)

const pins = "[[pins]]\nname = \"php\"\nfile-from-policy-directory = \"plugin.json\"\npattern = 'php@(.*)\"'\n"

func parseSteps(t *testing.T, check string) ([][]policy.Check, error) {
	t.Helper()
	data, err := tomlconfig.DataFromTOML(pins + "[[steps]]\nheading = \"\"\n[[steps.checks]]\n" + check)
	if err != nil {
		t.Fatal(err)
	}
	steps, err := policy.ParseSteps(data)
	if err != nil {
		return nil, err
	}
	return steps, nil
}

func TestACheckMayUseAPinInItsValueAndItsMessage(t *testing.T) {
	steps, err := parseSteps(t, `kind = "command-prints"
command = "php"
value = "{php}"
message = "{actual} is not {php} or {php.minor}"`)
	if err != nil {
		t.Fatal(err)
	}
	rule, ok := steps[0][0].Rule.(policy.CommandPrints)
	if !ok {
		t.Fatalf("got %T", steps[0][0].Rule)
	}
	got := rule.Message.Fill(map[string]string{"actual": "{php}", "php": "8.5.12", "php.minor": "8.5"})
	if want := "{php} is not 8.5.12 or 8.5"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestACheckOfPathsIsARuleForEach(t *testing.T) {
	steps, err := parseSteps(t, "kind = \"paths-absent\"\npaths = [\"a\", \"b\"]\nmessage = \"{path}\"")
	if err != nil {
		t.Fatal(err)
	}
	if got := len(steps[0]); got != 2 {
		t.Errorf("got %d rules, want 2", got)
	}
}

func TestACheckOutOfTheFormatIsRefused(t *testing.T) {
	cases := []struct {
		name  string
		check string
		want  string
	}{
		{"an unknown kind", `kind = "unknown"`, `no kind of check is called "unknown"`},
		{"no kind", `pattern = "a"`, "kind: missing key"},
		{"a missing field", `kind = "sources-lack"`, "pattern: missing key"},
		{"a pattern of sources", "kind = \"sources-lack\"\npattern = \"(\"", "missing closing )"},
		{"a pattern of a line present", "kind = \"line-present\"\nfile = \"a\"\npattern = \"(\"\nmessage = \"\"", "missing closing )"},
		{"a pattern of a line absent", "kind = \"line-absent\"\nfile = \"a\"\npattern = \"(\"\nmessage = \"\"", "missing closing )"},
		{"a pattern of tables", "kind = \"only-keys\"\nfile = \"a\"\ntables = \"(\"\nallowed = \"a\"\nmessage = \"\"", "tables: "},
		{"a pattern of allowed keys", "kind = \"only-keys\"\nfile = \"a\"\ntables = \"a\"\nallowed = \"(\"\nmessage = \"\"", "allowed: "},
		{"a field that is no pointer", "kind = \"field-empty\"\nfile = \"a\"\nfield = \"b\"\nmessage = \"\"", "must be a JSON Pointer"},
		{"an empty path", "kind = \"paths-absent\"\npaths = [\"\"]\nmessage = \"\"", "a path must not be empty"},
		{"a placeholder of an unknown pin", "kind = \"command-prints\"\ncommand = \"a\"\nvalue = \"{node}\"\nmessage = \"\"", "value: nothing fills {node}"},
		{"a command's {found}", "kind = \"command-prints\"\ncommand = \"a\"\nvalue = \"\"\nmessage = \"{found}\"", "message: nothing fills {found}"},
		{"a value's {actual}", "kind = \"field-equals\"\nfile = \"a\"\nfield = \"/b\"\nvalue = \"{actual}\"\nmessage = \"\"", "value: nothing fills {actual}"},
		{"a field's {path}", "kind = \"field-empty\"\nfile = \"a\"\nfield = \"/b\"\nmessage = \"{path}\"", "message: nothing fills {path}"},
		{"keys' {path}", "kind = \"only-keys\"\nfile = \"a\"\ntables = \"a\"\nallowed = \"a\"\nmessage = \"{path}\"", "message: nothing fills {path}"},
		{"a line's {path}", "kind = \"line-present\"\nfile = \"a\"\npattern = \"a\"\nmessage = \"{path}\"", "message: nothing fills {path}"},
		{"an absent line's {path}", "kind = \"line-absent\"\nfile = \"a\"\npattern = \"a\"\nmessage = \"{path}\"", "message: nothing fills {path}"},
		{"a pattern of keys", "kind = \"keys-absent\"\nfile = \"a\"\nkeys = \"(\"\nmessage = \"\"", "keys: "},
		{"a line's pattern with no group", "kind = \"line-equals\"\nfile = \"a\"\npattern = \"a\"\nvalue = \"\"\nmessage = \"\"", "must have one group"},
		{"a line's value's {actual}", "kind = \"line-equals\"\nfile = \"a\"\npattern = \"(a)\"\nvalue = \"{actual}\"\nmessage = \"\"", "value: nothing fills {actual}"},
		{"an empty path of a copy", "kind = \"files-same\"\npaths = [\"\"]\ndirectory-from-policy-directory = \".\"\nmessage-if-missing = \"\"\nmessage = \"\"", "a path must not be empty"},
		{"a copy's {found}", "kind = \"files-same\"\npaths = []\ndirectory-from-policy-directory = \".\"\nmessage-if-missing = \"{found}\"\nmessage = \"\"", "message-if-missing: nothing fills {found}"},
		{"a hook directory's {path}", "kind = \"git-hooks\"\ndirectory-from-repository-root = \"a\"\nmessage = \"{path}\"", "message: nothing fills {path}"},
		{"paths' {found}", "kind = \"paths-absent\"\npaths = []\nmessage = \"{found}\"", "message: nothing fills {found}"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := parseSteps(t, testCase.check)
			if err == nil || !strings.Contains(err.Error(), testCase.want) {
				t.Errorf("got %v, want an error with %q", err, testCase.want)
			}
		})
	}
}

func TestAStepHasChecksAndAHeadingOfOneLine(t *testing.T) {
	cases := []struct {
		name string
		step string
		want string
	}{
		{"no checks", "heading = \"a\"\nchecks = []", `the step "a" has no checks`},
		{"two lines", "heading = \"a\\nb\"\n[[steps.checks]]\nkind = \"sources-lack\"\npattern = \"a\"", "a heading must be one line"},
		{"no heading", "checks = []", "heading: missing key"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			data, err := tomlconfig.DataFromTOML(pins + "[[steps]]\n" + testCase.step)
			if err != nil {
				t.Fatal(err)
			}
			_, err = policy.ParseSteps(data)
			if err == nil || !strings.Contains(err.Error(), testCase.want) {
				t.Errorf("got %v, want an error with %q", err, testCase.want)
			}
		})
	}
}

func TestAPinHasANameForAPlaceholderAndAPatternWithOneGroup(t *testing.T) {
	cases := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{"a name with a dot", `"php"`, `"php.minor"`, "must be lowercase letters"},
		{"no group", "php@(.*)", "php", "must have one group, for the text to take from the line, not 0"},
		{"two groups", "php@(.*)", "(p)(h)", "must have one group, for the text to take from the line, not 2"},
		{"no regular expression", "php@(.*)", "(", "missing closing )"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			data, err := tomlconfig.DataFromTOML(strings.Replace(pins, testCase.old, testCase.new, 1))
			if err != nil {
				t.Fatal(err)
			}
			_, err = policy.ParsePins(data)
			if err == nil || !strings.Contains(err.Error(), testCase.want) {
				t.Errorf("got %v, want an error with %q", err, testCase.want)
			}
		})
	}
}

func TestOnlyTheKnownVersionIsRead(t *testing.T) {
	for text, want := range map[string]string{"version = 3": "<nil>", "version = 2": "version: must be 3, not 2", "": "version: missing key"} {
		data, err := tomlconfig.DataFromTOML(text)
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprint(policy.CheckVersion(data)); got != want {
			t.Errorf("%q: got %s, want %s", text, got, want)
		}
	}
}
