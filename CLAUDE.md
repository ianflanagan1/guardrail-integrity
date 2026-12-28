# guardrail-integrity

See README.md for what it checks and the policy's format.

- It names no preset and no preset's tool: every such name, message and pattern is in a policy, which the preset holds. A check that needs to understand a language's code stays out, however useful, since the policy must stay plain data.
- To add a kind of check: a variant of `Rule` in `internal/policy` with its parse function and a case in `parserOf`, a function in `internal/weakness`, a case in `integrity.Checker`'s `finder`, and a row in README.md.
- `examples/php-preset-ianf-strict-2.toml` is the policy `internal/integration` tests with, a copy of that preset's; the preset's own is the one that counts. The tests run each of its steps with projects that pass and fail.

## Checks

Every linter, analyzer and unit test runs from the git pre-commit hook,
`.githooks/pre-commit`, which `task setup` turns on. It runs `task
pre-commit`, the fast local gate, which adds what the fixers changed to the
commit. That task refuses to run while the working tree has unstaged changes
or untracked files, so commit with `git add -A && git commit -m "…"`, and
stage everything before running it by hand. No Claude
Code hook checks this project.

Run each as `devbox run -- task <name>`:

| Task | Runs |
|---|---|
| `fix` | Every auto-fixer, fixes applied: `golangci-lint fmt`, the custom fixers, `golangci-lint run --fix` and `go mod tidy`. Fails only when a tool errors, never on a finding it can't fix |
| `fix:check` | The same fixers without fixing; fails if any would change a file |
| `lint` | The project's own rules: the pinned toolchain, no import from `testdata/`, and `coupled` |
| `analyze` | `go vet`, golangci-lint (with exhaustruct, which requires every field in every struct literal, and exhaustive, which requires every constant of an enum in each switch on it), the custom analyzers, govulncheck and deadcode |
| `test:unit` | `go test -race ./...` |
| `test:all` (alias `test`) | `go test -race -tags integration ./...`, the integration tests too, then `test:package` |
| `test:package` | Builds the flake and runs the integration tests on the program it packages; not in the commit gate, since the build can take longer than its budget |
| `pre-commit` | Refuses unless everything is staged, then `fix`, `lint`, `analyze`, `test:unit`, in that order, then `git add -A`; the hook and `task agent:land` run it |
| `check` | `fix:check`, `lint`, `analyze`, `test:all`, `test:package`; for CI, and changes nothing |

## Tools and layout

The tools, tasks and linter settings come from go-preset-ianf-strict-2
(`~/projects/go/presets/ianf-strict-2`): `devbox.json` includes its
`plugin.json`, each task in `Taskfile.yml` runs the preset's task of the same
name from its `Taskfile.project.yml`, and golangci-lint reads the preset's
`.config/.golangci.yml`. Change a check, or the Go toolchain pin, there, not here.

It imports github.com/ianflanagan1/clikit and github.com/ianflanagan1/tomlconfig.
Neither has a tag yet, so `go.mod` requires each at a commit on GitHub, which
lets `flake.nix` build the program from this repository alone; it can't import a
module that isn't on GitHub, such as closeresourceafteruse. The custom analyzers
the preset's `analyze` task runs aren't published, so `go.work` (not committed) is a
symlink to `~/projects/go/shared.go.work`, the workspace the Go projects share, which
supplies them, clikit and tomlconfig from their local checkouts. Create it with
`ln -s ../shared.go.work go.work`. In the workspace the preset skips `go mod
tidy`, so after changing what `go.mod` requires run `GOWORK=off go mod tidy`, and set
`vendorHash` in `flake.nix` as its comment says; `test:package` fails until both are right.

`cmd/guardrail-integrity/main.go` is the entrypoint; `internal/cli` holds the
subcommands. `internal/policy` holds the policy's values and parses them,
`internal/weakness` and `internal/sourcefile` decide, `internal/integrity` holds the
orchestrators and their ports, and `internal/policyfile`, `internal/projectfiles`,
`internal/commands`,
`internal/environment` and `internal/gitcli` are the adapters.

Parallel agent sessions each work in a slot of the agent worktree pool
(`task agent:start`; see `~/projects/go/agent-worktrees/README.md`), configured by
`.config/agent-worktrees.toml`. A slot is at `~/agent-worktrees/go/guardrail-integrity/slot-NN`,
so a path to anything outside the repository must not be relative:
`devbox.json` includes the preset through `$HOME`, and each slot gets its own
`go.work`, written from the main checkout's with the slot's path in place of
the main checkout's.

@~/projects/go/agent-worktrees/AGENT.md
