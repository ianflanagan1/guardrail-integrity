package weakness_test

import (
	"slices"
	"testing"

	"github.com/ianflanagan1/guardrail-integrity/internal/policy"
	"github.com/ianflanagan1/guardrail-integrity/internal/weakness"
	"github.com/ianflanagan1/tomlconfig"
)

const pins = "[[pins]]\nname = \"php\"\nfile-from-policy-directory = \"plugin.json\"\npattern = 'php@([0-9.]*)\"'\n"

func values() map[string]string {
	return map[string]string{"php": "8.5.12", "php.minor": "8.5"}
}

// parseRule gives the rule that the TOML of one check describes.
func parseRule[R policy.Rule](t *testing.T, check string) R {
	t.Helper()
	data, err := tomlconfig.DataFromTOML(pins + "[[steps]]\nheading = \"\"\n[[steps.checks]]\n" + check)
	if err != nil {
		t.Fatal(err)
	}
	steps, err := policy.ParseSteps(data)
	if err != nil {
		t.Fatal(err)
	}
	rule, ok := steps[0][0].Rule.(R)
	if !ok {
		t.Fatalf("got a %T", steps[0][0].Rule)
	}
	return rule
}

func expect(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// outcome is what a text should give: the problems.
type outcome = struct {
	name string
	text string
	want []string
}

func each(t *testing.T, outcomes []outcome, judge func(text string) []string) {
	t.Helper()
	for _, testCase := range outcomes {
		t.Run(testCase.name, func(t *testing.T) { expect(t, judge(testCase.text), testCase.want...) })
	}
}

func TestAReleaseIsReadFromTheFirstLineThatMatches(t *testing.T) {
	data, err := tomlconfig.DataFromTOML(pins)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := policy.ParsePins(data)
	if err != nil {
		t.Fatal(err)
	}
	release, ok := weakness.Release(parsed[0], "{\n\"php@8.5.12\",\n\"php@8.4.1\"\n}")
	if !ok {
		t.Fatal("no line matched")
	}
	if release != "8.5.12" {
		t.Errorf("got %q", release)
	}
	if _, ok := weakness.Release(parsed[0], `{"node@24"}`); ok {
		t.Error("a file with no line that matches pinned a release")
	}
	if got := weakness.PinValues(parsed[0], "8.5.12"); got["php"] != "8.5.12" || got["php.minor"] != "8.5" {
		t.Errorf("got %v", got)
	}
	if got := weakness.PinValues(parsed[0], "24"); got["php.minor"] != "24" {
		t.Errorf("got %v", got)
	}
}

func TestAStepShowsItsHeadingOnlyAboveProblems(t *testing.T) {
	expect(t, weakness.Report("heading", []string{"a", "b"}), "heading", "a", "b")
	expect(t, weakness.Report("", []string{"a"}), "a")
	expect(t, weakness.Report("heading", []string{}))
}

func TestACommandPrintsTheValueWithOrWithoutAFinalNewline(t *testing.T) {
	rule := parseRule[policy.CommandPrints](t, "kind = \"command-prints\"\ncommand = \"php\"\nvalue = \"{php}\"\nmessage = \"{actual}, not {php}\"")
	each(t, []outcome{
		{"the value", "8.5.12", nil},
		{"a final newline", "8.5.12\n", nil},
		{"another value", "8.5.11", []string{"8.5.11, not 8.5.12"}},
		{"nothing", "", []string{", not 8.5.12"}},
	}, func(text string) []string { return weakness.CommandPrints(rule, values(), text) })
}

func TestAFieldHasTheValue(t *testing.T) {
	rule := parseRule[policy.FieldEquals](t, "kind = \"field-equals\"\nfile = \"a\"\nfield = \"/require/php\"\nvalue = \"^{php.minor}\"\nmessage = \"is {actual}\"")
	each(t, []outcome{
		{"the value", `{"a": 1, "require": {"x": [1, {}], "php": "^8.5"}}`, nil},
		{"an escaped value", `{"require": {"php": "\u005e8.5"}}`, nil},
		{"the last of a repeated key", `{"require": {"php": "^8.4", "php": "^8.5"}}`, nil},
		{"another value", `{"require": {"php": "^8.4"}}`, []string{"is ^8.4"}},
		{"a number", `{"require": {"php": 8.5}}`, []string{"is 8.5"}},
		{"no field", `{"require": {}}`, []string{"is "}},
		{"a field of a string", `{"require": "php"}`, []string{"is "}},
		{"an array", `[]`, []string{"is "}},
		{"no JSON", `{`, []string{"is "}},
		{"no file", ``, []string{"is "}},
	}, func(text string) []string { return weakness.FieldEquals(rule, values(), text) })
}

func TestAPointerMayEscapeItsKeys(t *testing.T) {
	rule := parseRule[policy.FieldEmpty](t, "kind = \"field-empty\"\nfile = \"a\"\nfield = \"/a~1b/c~0d\"\nmessage = \"is {actual}\"")
	expect(t, weakness.FieldEmpty(rule, values(), `{"a/b": {"c~d": "x"}}`), "is x")
}

func TestAFieldIsEmpty(t *testing.T) {
	rule := parseRule[policy.FieldEmpty](t, "kind = \"field-empty\"\nfile = \"a\"\nfield = \"/config/php\"\nmessage = \"is {actual}\"")
	each(t, []outcome{
		{"null", `{"config": {"php": null}}`, nil},
		{"false", `{"config": {"php": false}}`, nil},
		{"an empty string", `{"config": {"php": ""}}`, nil},
		{"no field", `{"config": {}}`, nil},
		{"no JSON", `{`, nil},
		{"no file", ``, nil},
		{"a value", `{"config": {"php": "8.4"}}`, []string{"is 8.4"}},
	}, func(text string) []string { return weakness.FieldEmpty(rule, values(), text) })
}

func TestTablesHoldOnlyTheAllowedKeys(t *testing.T) {
	rule := parseRule[policy.OnlyKeys](t, "kind = \"only-keys\"\nfile = \"a\"\ntables = '^autoload(-dev)?$'\nallowed = '^psr-4$'\nmessage = \"delete {found}\"")
	each(t, []outcome{
		{"only the allowed key", `{"autoload": {"psr-4": {}}, "require": {"a": 1}}`, nil},
		{"no table", `{}`, nil},
		{"null", `{"autoload": null}`, nil},
		{"no JSON", `{`, nil},
		{"no file", ``, nil},
		{
			"every other key, in order",
			`{"autoload": {"files": [], "psr-4": {}, "classmap": []}, "autoload-dev": {"psr-0": {}}}`,
			[]string{"delete autoload.files, autoload.classmap, autoload-dev.psr-0"},
		},
		{"an array", `{"autoload": ["src"]}`, []string{"delete autoload.0"}},
	}, func(text string) []string { return weakness.OnlyKeys(rule, values(), text) })
}

func TestAFileHasALine(t *testing.T) {
	rule := parseRule[policy.LinePresent](t, "kind = \"line-present\"\nfile = \"a\"\npattern = '^/cache/ *$'\nmessage = \"add it for {php}\"")
	each(t, []outcome{
		{"the line", "/cache/", nil},
		{"the line among others", "vendor/\n/cache/  \n", nil},
		{"no file", "", []string{"add it for 8.5.12"}},
		{"another line", "cache/\n", []string{"add it for 8.5.12"}},
		{"a carriage return", "/cache/\r\n", []string{"add it for 8.5.12"}},
	}, func(text string) []string { return weakness.LinePresent(rule, values(), text) })
}

func TestAFileLacksALine(t *testing.T) {
	rule := parseRule[policy.LineAbsent](t, "kind = \"line-absent\"\nfile = \"a\"\npattern = 'installer'\nmessage = \"remove it for {php}\"")
	each(t, []outcome{
		{"no file", "", nil},
		{"other lines", "a\nb", nil},
		{"the line", "a\nan installer", []string{"remove it for 8.5.12"}},
		{"the line twice, for a message that doesn't show it", "installer\ninstaller", []string{"remove it for 8.5.12"}},
	}, func(text string) []string { return weakness.LineAbsent(rule, values(), text) })
}

func TestAnAbsentLineThatIsThereMayBeShown(t *testing.T) {
	rule := parseRule[policy.LineAbsent](t, "kind = \"line-absent\"\nfile = \"a\"\npattern = '^\\[tool'\nmessage = \"delete {line}\"")
	expect(t, weakness.LineAbsent(rule, values(), "[tool.a]\nb\n[tool.c]"), "delete 1:[tool.a]", "delete 3:[tool.c]")
}

func TestPartOfALineHasTheValue(t *testing.T) {
	rule := parseRule[policy.LineEquals](t, "kind = \"line-equals\"\nfile = \"a\"\npattern = '^go (.*)$'\nvalue = \"{php.minor}\"\nmessage = \"is {actual}\"")
	each(t, []outcome{
		{"the value", "module a\n\ngo 8.5\n", nil},
		{"the value in the first line that matches", "go 8.5\ngo 8.4", nil},
		{"another value", "go 8.4\ngo 8.5", []string{"is 8.4"}},
		{"no line", "module a", []string{"is "}},
		{"no file", "", []string{"is "}},
	}, func(text string) []string { return weakness.LineEquals(rule, values(), text) })
}

func TestAFileLacksTopLevelKeys(t *testing.T) {
	rule := parseRule[policy.KeysAbsent](t, "kind = \"keys-absent\"\nfile = \"a\"\nkeys = '^(knip|pnpm)$'\nmessage = \"delete {found}\"")
	each(t, []outcome{
		{"other keys", `{"name": "knip", "scripts": {"knip": "a"}}`, nil},
		{"no JSON", `{`, nil},
		{"no file", ``, nil},
		{"each key, whatever it holds", `{"pnpm": null, "a": 1, "knip": {}}`, []string{"delete pnpm, knip"}},
	}, func(text string) []string { return weakness.KeysAbsent(rule, values(), text) })
}

func TestAFileIsThePresetsCopy(t *testing.T) {
	rule := parseRule[policy.FileSame](t, "kind = \"files-same\"\npaths = [\"a.json\"]\ndirectory-from-policy-directory = \"../stubs\"\nmessage-if-missing = \"no {path}\"\nmessage = \"{path} differs\"")
	if rule.Copy != "../stubs/a.json" {
		t.Errorf("got the copy %s", rule.Copy)
	}
	expect(t, weakness.FileMissing(rule, values()), "no a.json")
	expect(t, weakness.FileSame(rule, values(), "{}\n", "{}\n"))
	expect(t, weakness.FileSame(rule, values(), "{}", "{}\n"), "a.json differs")
}

func TestGitRunsTheProjectsHooksOutsideCI(t *testing.T) {
	rule := parseRule[policy.GitHooks](t, "kind = \"git-hooks\"\ndirectory-from-repository-root = \".githooks\"\nmessage = \"runs {actual}\"")
	expect(t, weakness.GitHooks(rule, values(), "", ".githooks"))
	expect(t, weakness.GitHooks(rule, values(), "", ".git/hooks"), "runs .git/hooks")
	expect(t, weakness.GitHooks(rule, values(), "false", ".git/hooks"), "runs .git/hooks")
	expect(t, weakness.GitHooks(rule, values(), "true", ".git/hooks"))
}

func TestAPathThatIsThereIsNamed(t *testing.T) {
	rule := parseRule[policy.PathAbsent](t, "kind = \"paths-absent\"\npaths = [\"rector.php\"]\nmessage = \"delete {path}\"")
	expect(t, weakness.PathPresent(rule, values()), "delete rector.php")
}

func TestEachLineOfASourceThatMatchesIsShownWithItsPlace(t *testing.T) {
	rule := parseRule[policy.SourcesLack](t, "kind = \"sources-lack\"\npattern = '(?i)@ignore'")
	got := weakness.SourcesLack(rule, "a.php", "// @ignore\nfine\r\n\f// @IGNORE me")
	expect(t, got, "a.php:1:// @ignore", "a.php:3:\f// @IGNORE me")
}
