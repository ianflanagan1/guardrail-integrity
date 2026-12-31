# guardrail-integrity

Checks that nothing in a project weakens the guardrails its preset sets up. A preset gives projects their linters, analyzers and settings. This command checks that they can do their job: that the project runs the pinned release of its language, no comment turns a check off, the project has no tool settings of its own, and whatever else the preset's policy asks.

```
$ guardrail-integrity check vendor/ianflanagan1/php-preset-ianf-strict-2/config/guardrail-integrity.toml
guardrail-integrity: These comments or attributes turn a check off: delete each, and fix what the check reports:
src/Orders.php:12:        // @phpstan-ignore-next-line
```

It knows no language and no preset. What to check, and what to say when it fails, is in a **policy**, a TOML file the preset holds and passes to the command, so a project can't loosen it.

It doesn't check that the guardrails run at all: a project can still drop the command from its tasks. Only CI that the project can't change prevents that.

Runs on macOS and Linux.

## Commands

Run each in the project's directory.

| Command | Does |
|---|---|
| `guardrail-integrity check <policy>` | Runs the policy's steps in order, and shows every problem of the first step that doesn't hold, on standard error |
| `guardrail-integrity files <policy>` | Prints the project's source files, one to a line, for a preset's tasks to pass to its tools |

Each exits 0 when all is well, printing nothing more, and 1 when there is a problem or it can't do its work, such as when git fails or the policy is broken.

## The policy

[examples/php-preset-ianf-strict-2.toml](examples/php-preset-ianf-strict-2.toml) is a whole one. Every field is required, and an unknown one is refused.

```toml
version = 3

[[pins]]                       # a release the preset pins, read from the file that pins it
name = "php"
file-from-policy-directory = "../plugin.json"
pattern = 'php@([0-9.]*)"'     # its one group is the release; the first line that matches counts

[sources]                      # the project's source files, of those git tracks or doesn't ignore
path-pattern = '\.php$'
excluded-path-pattern = ''     # but for these, such as '^examples/'
script-first-line-pattern = '^#!.*php'  # and each file with no dot in its name whose first line matches

[[steps]]                      # checks whose problems are shown together
heading = "PHP isn't the release the preset pins:"   # "" when each message says it all

[[steps.checks]]
kind = "command-prints"
command = "php -r 'echo PHP_VERSION;'"
value = "{php}"
message = "php is {actual}, not {php}: run through devbox"
```

In `[sources]`, an empty pattern matches nothing: `script-first-line-pattern = ''` is for a language with no scripts.

| `kind` | Passes when | Fields | Its own placeholders |
|---|---|---|---|
| `command-prints` | The command, run in the project with `sh -c`, prints the value, whatever its exit status. Newlines at the end don't count | `command`, `value`, `message` | `{actual}` |
| `field-equals` | A field of a JSON file has the value | `file`, `field` (a JSON Pointer), `value`, `message` | `{actual}` |
| `field-empty` | A field of a JSON file is missing, `null`, `false` or `""` | `file`, `field`, `message` | `{actual}` |
| `only-keys` | Each top-level table of a JSON file whose key matches `tables` holds only keys that match `allowed` | `file`, `tables`, `allowed`, `message` | `{found}`: the other keys, as `autoload.files, autoload-dev.classmap` |
| `keys-absent` | A JSON file has no top-level key that matches `keys` | `file`, `keys`, `message` | `{found}`: the keys, as `knip, pnpm` |
| `line-equals` | In the first line of the file that matches, what the pattern's one group matches is the value. A file with no such line fails | `file`, `pattern`, `value`, `message` | `{actual}` |
| `line-present` | A line of the file matches | `file`, `pattern`, `message` | |
| `line-absent` | No line of the file matches, or there is no file; each that does gets a message | `file`, `pattern`, `message` | `{line}`: the line, after its number and a colon |
| `paths-absent` | Nothing is at any of the paths; each that is there gets a message | `paths`, `message` | `{path}` |
| `files-same` | Each path is a file that holds, byte for byte, what the preset's file of the same path in `directory-from-policy-directory` does. Each that isn't there gets `message-if-missing`, and each that differs gets `message` | `paths`, `directory-from-policy-directory`, `message-if-missing`, `message` | `{path}` |
| `git-hooks` | git runs the hooks in the directory (the repository may start above the project), or the environment variable `CI` is `true`, since CI commits nothing | `directory-from-repository-root`, `message` | `{actual}`: the directory git runs them from |
| `sources-lack` | No line of a source file matches; each that does is shown as `path:line:text` | `pattern` | |

A `value` and a `message` can also use each pin, as `{php}`, and its release without the last part, as `{php.minor}`. A JSON file that is missing or broken has no fields. Patterns are [Go regular expressions](https://pkg.go.dev/regexp/syntax), tried on each line; start one with `(?i)` to ignore case.

The policy is plain data. A check that needs to understand a language's code, such as whether an import reaches Go's `testdata`, belongs in a tool for that language.

## Installing

The repository is a Nix flake. A preset adds a release to the packages in its `plugin.json`, and so to every project's devbox:

```json
"github:ianflanagan1/guardrail-integrity/v0.4.0#guardrail-integrity"
```

It runs the project's own `git` and `sh`, and the commands a policy names get the project's environment unchanged.

## Development

```sh
ln -s ../shared.go.work go.work   # the workspace with the unpublished analyzers
devbox run -- task setup           # the git hook
```

The tools, tasks and their settings come from [go-preset-ianf-strict-2](https://github.com/ianflanagan1/go-preset-ianf-strict-2), from its clone at `~/projects/go/presets/ianf-strict-2`.

Before each commit the hook runs `task pre-commit`. Stage everything first (`git add -A`): the hook refuses a commit that leaves changes unstaged or files untracked. `devbox run -- task check` is CI's version: it changes nothing, and also runs the integration tests, on the worktree and on the packaged program. `devbox run -- task --list` lists the rest.

To release, raise `version` in `flake.nix`, commit, then tag it `v<version>` and push the tag.
