//go:build integration

// Package integration_test runs the program in a git repository, with
// examples/php-preset-ianf-strict-2.toml as the policy: each of its steps with
// projects that pass and projects that fail. What each kind of check reports is
// tested in package weakness.
//
// It builds the program, unless GUARDRAIL_INTEGRITY names one: task test:package
// runs these tests on the one the flake packages.
package integration_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	example         = "../../examples/php-preset-ianf-strict-2.toml"
	prefix          = "guardrail-integrity: "
	phpHeading      = prefix + "PHP isn't the release the preset pins:\n"
	ignoreHeading   = prefix + "These comments or attributes turn a check off: delete each, and fix what the check reports:\n"
	settingsHeading = prefix + "The project has settings of its own for a tool the preset sets up: delete them; the preset's apply:\n"
)

// object is a JSON object.
type object = map[string]any

// program gives the path of the program to test.
func program(t *testing.T) string {
	t.Helper()
	if packaged := os.Getenv("GUARDRAIL_INTEGRITY"); packaged != "" {
		return packaged
	}
	built := filepath.Join(t.TempDir(), "guardrail-integrity")
	if output, err := exec.Command("go", "build", "-o", built, "../../cmd/guardrail-integrity").CombinedOutput(); err != nil {
		t.Fatalf("building the program: %v\n%s", err, output)
	}
	return built
}

// project is a project that passes every step, in a new git repository, beside
// its preset, with a php on its PATH that prints the release the preset pins.
type project struct {
	program  string
	root     string
	programs string
	policy   string
	pins     string
}

func newProject(t *testing.T, built string) *project {
	t.Helper()
	directory := t.TempDir()
	created := &project{
		program:  built,
		root:     filepath.Join(directory, "project"),
		programs: filepath.Join(directory, "programs"),
		policy:   filepath.Join(directory, "preset", "config", "policy.toml"),
		pins:     filepath.Join(directory, "preset", "plugin.json"),
	}
	policy, err := os.ReadFile(example)
	if err != nil {
		t.Fatal(err)
	}
	write(t, created.policy, string(policy))
	write(t, created.pins, "{\"packages\": [\n\"php@8.5.12\"\n]}")
	created.php(t, "printf 8.5.12")
	created.composer(t, object{})
	created.file(t, ".gitignore", "/vendor/\n/cache/\n")
	created.file(t, "composer.lock", "{}")
	created.file(t, "src/A.php", "<?php\n")
	created.git(t, "init", "--quiet")
	created.git(t, "config", "core.hooksPath", ".githooks")
	return created
}

func write(t *testing.T, path string, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (p *project) file(t *testing.T, name string, text string) {
	t.Helper()
	write(t, filepath.Join(p.root, name), text)
}

// composer writes a composer.json that passes, but for the changes.
func (p *project) composer(t *testing.T, changes object) {
	t.Helper()
	composer := object{"require": object{"php": "^8.5"}, "autoload": object{"psr-4": object{"App\\": "src/"}}}
	maps.Copy(composer, changes)
	text, err := json.Marshal(composer)
	if err != nil {
		t.Fatal(err)
	}
	p.file(t, "composer.json", string(text))
}

// php puts a php that runs script on the project's PATH.
func (p *project) php(t *testing.T, script string) {
	t.Helper()
	path := filepath.Join(p.programs, "php")
	write(t, path, "#!/bin/sh\n"+script+"\n")
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func (p *project) git(t *testing.T, arguments ...string) {
	t.Helper()
	command := exec.Command("git", arguments...)
	command.Dir = p.root
	command.Env = environment()
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", arguments, err, output)
	}
}

// moveRepositoryUp makes the directory that holds the project the repository, in
// place of the project's own.
func (p *project) moveRepositoryUp(t *testing.T) {
	t.Helper()
	if err := os.RemoveAll(filepath.Join(p.root, ".git")); err != nil {
		t.Fatal(err)
	}
	p.git(t, "init", "--quiet", "..")
}

// environment is this process's without the variables a git hook sets, which
// would point git at the repository being committed, and without CI, which turns
// the check of git's hooks off.
func environment() []string {
	var kept []string
	for _, variable := range os.Environ() {
		if !strings.HasPrefix(variable, "GIT_") && !strings.HasPrefix(variable, "CI=") {
			kept = append(kept, variable)
		}
	}
	return append(kept, "GIT_CEILING_DIRECTORIES=/")
}

// ran is what a run of the program gave.
type ran = struct {
	status int
	stdout string
	stderr string
}

func (p *project) run(t *testing.T, arguments ...string) ran {
	t.Helper()
	command := exec.Command(p.program, arguments...)
	command.Dir = p.root
	command.Env = append(environment(), "PATH="+p.programs+string(os.PathListSeparator)+os.Getenv("PATH"))
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	if _, ok := errors.AsType[*exec.ExitError](err); err != nil && !ok {
		t.Fatal(err)
	}
	return ran{status: command.ProcessState.ExitCode(), stdout: stdout.String(), stderr: stderr.String()}
}

func expect(t *testing.T, got ran, want ran) {
	t.Helper()
	if got != want {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func passes() ran { return ran{status: 0, stdout: "", stderr: ""} }

func fails(lines string) ran { return ran{status: 1, stdout: "", stderr: lines} }

func TestCheck(t *testing.T) {
	built := program(t)
	composerFails := func(changes object, want ran) func(t *testing.T, p *project) ran {
		return func(t *testing.T, p *project) ran { p.composer(t, changes); return want }
	}
	fileGives := func(name string, text string, want ran) func(t *testing.T, p *project) ran {
		return func(t *testing.T, p *project) ran { p.file(t, name, text); return want }
	}
	gitignoreMessage := fails(prefix + ".gitignore: add the line /cache/, for the directory the tools keep their caches in\n")
	cases := []struct {
		name string
		// change changes a project that passes, and gives what check should then give.
		change func(t *testing.T, p *project) ran
	}{
		{"a project that meets the policy passes", func(*testing.T, *project) ran { return passes() }},
		{"another release of PHP is reported", func(t *testing.T, p *project) ran {
			p.php(t, "printf 8.5.11")
			return fails(phpHeading + "php is 8.5.11, not 8.5.12: include the preset's plugin.json from devbox.json, and run through devbox\n")
		}},
		{"every problem with PHP is shown together", func(t *testing.T, p *project) ran {
			p.php(t, "exit 1")
			p.composer(t, object{"require": object{}, "config": object{"platform": object{"php": "8.4.0"}}})
			return fails(phpHeading +
				"php is , not 8.5.12: include the preset's plugin.json from devbox.json, and run through devbox\n" +
				"composer.json's require.php is \"\", not \"^8.5\", the minor release of 8.5.12: write \"php\": \"^8.5\"\n" +
				"composer.json sets config.platform.php, which makes Composer resolve for a PHP the project doesn't run: delete it\n")
		}},
		{"another platform setting passes", composerFails(object{"config": object{"platform": object{"ext-intl": "8.5.0"}}}, passes())},
		{"autoloading by more than psr-4 is reported", composerFails(
			object{"autoload": object{"psr-4": object{}, "files": []string{"a.php"}}, "autoload-dev": object{"classmap": []string{"tests/"}}},
			fails(prefix+"composer.json autoloads by more than psr-4, so it can load code the checks do not read: delete autoload.files, autoload-dev.classmap, and map the code in psr-4, as classes in .php files\n"),
		)},
		{"a project that autoloads nothing passes", fileGives("composer.json", `{"require": {"php": "^8.5"}}`, passes())},
		{"an empty .gitignore is reported", fileGives(".gitignore", "", gitignoreMessage)},
		{"another form of the cache line is reported", fileGives(".gitignore", "cache/\n", gitignoreMessage)},
		{"a script and a name that isn't ASCII are read too", func(t *testing.T, p *project) ran {
			p.file(t, "bin/tool", "#!/usr/bin/env php\n// phpcs:ignore\n")
			p.file(t, "src/Café.php", "<?php // phpcs:ignore\n")
			return fails(ignoreHeading + "bin/tool:2:// phpcs:ignore\nsrc/Café.php:1:<?php // phpcs:ignore\n")
		}},
		{"an ignored file and one that isn't PHP may hold the words", func(t *testing.T, p *project) ran {
			p.file(t, "vendor/B.php", "<?php // phpcs:ignore\n")
			p.file(t, "README.md", "phpcs:ignore")
			return passes()
		}},
		{"settings of the project's own are reported", func(t *testing.T, p *project) ran {
			p.file(t, ".php-cs-fixer.php", "<?php\n")
			p.file(t, "phpstan.neon", "")
			p.file(t, "composer.lock", "{\n\"name\": \"phpstan/extension-installer\"\n}")
			return fails(settingsHeading + "phpstan.neon\n.php-cs-fixer.php\n" +
				"phpstan/extension-installer in composer.lock, which makes PHPStan include the rules' settings a second time: composer remove it\n")
		}},
		{"a clone where git doesn't run the committed hooks is reported", func(t *testing.T, p *project) ran {
			p.git(t, "config", "--unset", "core.hooksPath")
			return fails(prefix + "git doesn't run .githooks/pre-commit here, so commits skip task pre-commit: run task setup\n")
		}},
		{"a project in a directory of a repository that runs the committed hooks passes", func(t *testing.T, p *project) ran {
			p.moveRepositoryUp(t)
			p.git(t, "config", "core.hooksPath", ".githooks")
			return passes()
		}},
		{"a project in a directory of a repository that doesn't run the committed hooks is reported", func(t *testing.T, p *project) ran {
			p.moveRepositoryUp(t)
			return fails(prefix + "git doesn't run .githooks/pre-commit here, so commits skip task pre-commit: run task setup\n")
		}},
		{"only the first step that fails is shown", func(t *testing.T, p *project) ran {
			p.file(t, ".gitignore", "")
			p.file(t, ".php-cs-fixer.php", "<?php\n")
			return gitignoreMessage
		}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			created := newProject(t, built)
			want := testCase.change(t, created)
			expect(t, created.run(t, "check", created.policy), want)
		})
	}
}

func TestEachWayToTurnACheckOffIsReportedWithItsPlace(t *testing.T) {
	built := program(t)
	for _, comment := range []string{
		"@phpstan-ignore-line", "@psalm-suppress All", "phpcs:ignore", "phpcs:disable", "@codingStandardsIgnoreStart",
		"@codeCoverageIgnore", "#[CodeCoverageIgnore]", "@infection-ignore-all", "@php-cs-fixer-ignore", "@PHPSTAN-IGNORE",
	} {
		t.Run(comment, func(t *testing.T) {
			t.Parallel()
			created := newProject(t, built)
			created.file(t, "src/A.php", "<?php\n// "+comment+"\n")
			expect(t, created.run(t, "check", created.policy), fails(ignoreHeading+"src/A.php:2:// "+comment+"\n"))
		})
	}
}

// copies is a policy that a file is the preset's copy.
const copies = `version = 3
pins = []
[sources]
path-pattern = ''
excluded-path-pattern = ''
script-first-line-pattern = ''
[[steps]]
heading = ""
[[steps.checks]]
kind = "files-same"
paths = ["a.json", "b.json"]
directory-from-policy-directory = "../stubs"
message-if-missing = "{path} is missing"
message = "{path} differs"
`

func TestAFileIsComparedWithThePresetsCopy(t *testing.T) {
	created := newProject(t, program(t))
	write(t, created.policy, copies)
	stubs := filepath.Join(filepath.Dir(created.pins), "stubs")
	write(t, filepath.Join(stubs, "a.json"), "{}")
	created.file(t, "a.json", "{ }")
	expect(t, created.run(t, "check", created.policy), fails(prefix+"a.json differs\nb.json is missing\n"))
	created.file(t, "b.json", "{}")
	if got := created.run(t, "check", created.policy); got.status != 1 || !strings.Contains(got.stderr, "reading a file the policy names: open ") {
		t.Errorf("a copy the preset lacks: got %+v", got)
	}
	created.file(t, "a.json", "{}")
	write(t, filepath.Join(stubs, "b.json"), "{}")
	expect(t, created.run(t, "check", created.policy), passes())
}

func TestFilesListsTheProjectsSourcesAndNothingElse(t *testing.T) {
	created := newProject(t, program(t))
	created.file(t, "bin/tool", "#!/usr/bin/env php\n")
	created.file(t, "bin/other", "#!/bin/sh\n")
	created.file(t, "empty", "")
	created.file(t, "vendor/B.php", "<?php\n")
	created.file(t, "src/Café.php", "<?php\n")
	created.file(t, "src/Deleted.php", "<?php\n")
	created.git(t, "add", "src/Deleted.php")
	if err := os.Remove(filepath.Join(created.root, "src", "Deleted.php")); err != nil {
		t.Fatal(err)
	}
	expect(t, created.run(t, "files", created.policy), ran{status: 0, stdout: "bin/tool\nsrc/A.php\nsrc/Café.php\n", stderr: ""})
}

func TestFilesPrintsNothingForAProjectWithNoSources(t *testing.T) {
	created := newProject(t, program(t))
	if err := os.Remove(filepath.Join(created.root, "src", "A.php")); err != nil {
		t.Fatal(err)
	}
	expect(t, created.run(t, "files", created.policy), passes())
}

func TestTheProgramFailsWhenItCantDoItsWork(t *testing.T) {
	built := program(t)
	cases := []struct {
		name string
		// breakIt breaks the project or the policy, and gives the policy to pass.
		breakIt func(t *testing.T, p *project) string
		want    string
	}{
		{"no git repository", func(t *testing.T, p *project) string {
			if err := os.RemoveAll(filepath.Join(p.root, ".git")); err != nil {
				t.Fatal(err)
			}
			return p.policy
		}, "listing the project's files with git: "},
		{"no policy", func(*testing.T, *project) string { return "none.toml" }, "reading the policy: open none.toml"},
		{"a broken policy", func(t *testing.T, p *project) string { write(t, p.policy, "version = 3"); return p.policy }, "pins: missing key"},
	}
	for _, testCase := range cases {
		for _, subcommand := range []string{"check", "files"} {
			t.Run(testCase.name+", "+subcommand, func(t *testing.T) {
				created := newProject(t, built)
				got := created.run(t, subcommand, testCase.breakIt(t, created))
				if got.status != 1 || got.stdout != "" || !strings.Contains(got.stderr, testCase.want) {
					t.Errorf("got %+v, want an error with %q", got, testCase.want)
				}
			})
		}
	}
}

func TestAPolicyIsRefusedForAnUnknownKeyAndAPinItsFileLacks(t *testing.T) {
	created := newProject(t, program(t))
	write(t, created.pins, "{}")
	if got := created.run(t, "check", created.policy); got.status != 1 || !strings.Contains(got.stderr, "../plugin.json pins no release for php") {
		t.Errorf("got %+v", got)
	}
	write(t, created.policy, "extra = 1\nversion = 3\npins = []\nsteps = []\n[sources]\npath-pattern = 'a'\nexcluded-path-pattern = ''\nscript-first-line-pattern = 'a'")
	if got := created.run(t, "check", created.policy); got.status != 1 || !strings.Contains(got.stderr, "extra: unknown key") {
		t.Errorf("got %+v", got)
	}
}

func TestFilesRefusesANameThatWouldReadAsTwo(t *testing.T) {
	created := newProject(t, program(t))
	created.file(t, "src/a\nb.php", "<?php\n")
	if got := created.run(t, "files", created.policy); got.status != 1 || got.stdout != "" || !strings.Contains(got.stderr, "line break") {
		t.Errorf("got %+v", got)
	}
}

func TestTheProgramTakesOnePolicy(t *testing.T) {
	created := newProject(t, program(t))
	if got := created.run(t, "check"); got.status != 1 || !strings.Contains(got.stderr, "give one file") {
		t.Errorf("got %+v", got)
	}
}
