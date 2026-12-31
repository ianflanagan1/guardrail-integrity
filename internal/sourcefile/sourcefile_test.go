package sourcefile_test

import (
	"testing"

	"github.com/ianflanagan1/guardrail-integrity/internal/policy"
	"github.com/ianflanagan1/guardrail-integrity/internal/sourcefile"
	"github.com/ianflanagan1/tomlconfig"
)

func parseSources(t *testing.T) policy.Sources {
	t.Helper()
	return parse(t, `path-pattern = '\.php$'
excluded-path-pattern = '^examples/'
script-first-line-pattern = '^#!.*php'`)
}

func parse(t *testing.T, sourcesTable string) policy.Sources {
	t.Helper()
	data, err := tomlconfig.DataFromTOML("[sources]\n" + sourcesTable)
	if err != nil {
		t.Fatal(err)
	}
	sources, err := policy.ParseSources(data)
	if err != nil {
		t.Fatal(err)
	}
	return sources
}

func TestAPathThatMatchesIsASource(t *testing.T) {
	for file, want := range map[string]bool{"src/a.php": true, "a.php.txt": false, "php": false, "examples/a.php": false, "src/examples/a.php": true} {
		if got := sourcefile.IsNamedAsSource(file, parseSources(t)); got != want {
			t.Errorf("%s: got %t", file, got)
		}
	}
}

func TestOnlyANameWithNoDotMayBeAScript(t *testing.T) {
	for file, want := range map[string]bool{"bin.d/tool": true, "bin/tool.sh": false, ".envrc": false, "examples/tool": false} {
		if got := sourcefile.MayBeScript(file, parseSources(t)); got != want {
			t.Errorf("%s: got %t", file, got)
		}
	}
}

func TestAScriptIsToldByItsFirstLineAlone(t *testing.T) {
	for text, want := range map[string]bool{"#!/usr/bin/env php\n": true, "#!/bin/sh\n#!php": false, "": false} {
		if got := sourcefile.IsScript(text, parseSources(t)); got != want {
			t.Errorf("%q: got %t", text, got)
		}
	}
}

func TestAnEmptyPatternMatchesNothing(t *testing.T) {
	sources := parse(t, "path-pattern = 'a'\nexcluded-path-pattern = ''\nscript-first-line-pattern = ''")
	if !sourcefile.IsNamedAsSource("a", sources) {
		t.Error("an empty excluded-path-pattern left a file out")
	}
	if sourcefile.IsScript("#!/bin/sh", sources) {
		t.Error("an empty script-first-line-pattern made a file a script")
	}
}

func TestANameWithALineBreakIsRefused(t *testing.T) {
	if err := sourcefile.CheckNames([]string{"a.php", "b c.php"}); err != nil {
		t.Error(err)
	}
	if err := sourcefile.CheckNames([]string{"a\nb.php"}); err == nil {
		t.Error("a name with a line break passed")
	}
}
