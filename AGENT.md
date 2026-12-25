# Agent guidance

This repository implements `r`, a universal task runner written in Go. Read `GLOSSARY.md` for the domain vocabulary; use its terms (`Source`, `Manifest`, `Resolution directory`, `Task`, `Script`, `Alias`, `Elapsed line`) consistently. `README.md` is the user-facing behavior reference.

## Commands

Use the repository `Taskfile.yml`:

```sh
task test
task build
task install
```

- `task test` runs `go test ./...`.
- `task build` writes `bin/r`.
- `task install` installs to `~/.bin` and writes fish completions; do not run it with real user directories during tests. Override `BIN_DIR` and `COMPLETION_DIR` for verification.
- If the mise `task` shim has no global version set, use `mise x task@3.54.0 -- task <name>` or set one with `mise use -g task@3.54.0`.
- Run focused `go test ./internal/runner -run <TestName> -count=1` while iterating, then `go test ./... -count=1` and `go vet ./...` before finishing. Keep `gofmt -l .` empty.

## Code map

- `cmd/r/main.go` — process entrypoint; passes `argv[0]` basename, args, cwd, env, stdio to `runner.Run`.
- `internal/runner/context.go` — `RunContext` (`Invoked`, `Dir`, `Env`, stdio).
- `internal/runner/cli.go` — applet dispatch (`r`, aliases), utility flags, listing, timed execution, `rr`/`rt`/`rb`.
- `internal/runner/manifest.go` — manifest detection and nearest-ancestor `FindResolutionDir`.
- `internal/runner/resolve.go` — source priority, winning-task dedupe, Gradle fallback, `TaskNotFoundError`.
- `internal/runner/taskfile.go`, `justfile.go` — shell out to `task` / `just` for listing and execution.
- `internal/runner/packagejson.go` — `package.json` parsing, script listing, package-manager detection, dependency listing.
- `internal/runner/run.go` — `ExecuteTask` source dispatch.
- `internal/runner/script.go` — direct `/bin/sh -c` execution, pre/post hooks, args, `node_modules/.bin` PATH, script echo lines.
- `internal/runner/rewrite.go` — command-aware in-memory `npm run` / `npm run-script` / `bun run` → `r` rewrite.
- `internal/runner/packageops.go` — `ri`, `rid`, `rit`, `ru`.
- `internal/runner/completions.go` — fish completion script generation.
- `internal/runner/exec.go` — env-PATH executable lookup, captured and streaming child execution, process-group signal forwarding.
- `internal/runner/elapsed.go` — duration formatting and `Elapsed line`.
- `docs/plans/2026-12-15-r-task-runner.md` — historical implementation plan (may mention the old Makefile; `Taskfile.yml` is current).

## Invariants to preserve

- **Resolution**: only the nearest ancestor directory with any manifest is considered. Source order is Taskfile → justfile → package.json → Gradle blind fallback. Never search parent directories for another task source. A script-less `package.json` still counts as a manifest.
- **Missing CLI**: if a Taskfile/justfile manifest exists but its CLI is missing, return a clear error instead of falling back; fish completions skip the failing source.
- **Package scripts**: run with `/bin/sh -c`, never by spawning npm/bun for execution. Run `pre<name>`, `<name>`, `post<name>`; stop on first nonzero exit. Args are shell-quoted and appended only to the main script. Prepend `node_modules/.bin` from the package directory and ancestors to `PATH`. Print `<invoked>: <script-name>: <command>` to stderr before each step.
- **Rewrite**: rewrite `npm run <name>`, `npm run-script <name>`, and `bun run <name>` only at command positions into `r <name>`, stripping a following `--` using the exact whitespace rules in `rewrite.go`; leave quoted text, comments, `npm test`, `npm start`, `npx`, and flag-before-`run` forms alone. Rewrite hook bodies too. Never edit `package.json`.
- **Package aliases**: use the nearest `package.json` directory (ignoring Taskfile/justfile boundaries). Bun when `bun.lock`/`bun.lockb` exists walking up or `packageManager` starts with `bun`; otherwise npm. Forward args/flags verbatim. `rit` does runtime add, then `npm view @types/<pkg> version`, then dev add with the original flags; 404/E404/Not Found skips with a notice, other view errors abort.
- **Task aliases**: `rr` tries `start`, `dev`, `run` (name order outer) through `ResolveTaskWithoutGradle`; non-not-found errors abort; if none exist and `./gradlew` is present, run `./gradlew run`. `rt`/`rb` use normal resolution.
- **Elapsed line**: exactly one stderr line per executed task/package operation (`finished` or `failed (exit N)`), using the invoked alias name. Config/usage/resolution errors print `<invoked>: <error>` and no elapsed line.
- **Completions**: scripts are self-contained per command with unique helper names so the combined script has no collisions. `ri`/`rid`/`rit` disable file completion and offer nothing. Gradle tasks are never listed or completed. Package.json scripts carry a `Preview` (the rewritten script body, whitespace collapsed to one line) shown as the `--list-tasks` description; other sources use `Description`, then the source name. `Preview` must not leak into `r --list`.

## Testing rules

- Standard library only; no third-party Go modules.
- Tests must be hermetic: use `t.TempDir()`, fake executables (`task`, `just`, `bun`, `npm`, `r`, `gradlew`) on `RunContext.Env` PATH, and explicit env slices. Do not depend on the host `task`/`just`/`bun`/`npm` binaries.
- Fish integration tests skip if `fish` is unavailable and must isolate `HOME`, `XDG_CONFIG_HOME`, and `XDG_DATA_HOME` so user fish config or repo manifests cannot leak into completion results.
- Test observable behavior (stdout/stderr/exit codes/logged argv/cwd), not implementation details.
- Note that this repository itself has a `Taskfile.yml`, so running `r` inside the repo resolves `build`, `test`, and `install`; tests that need no project should use temp directories.

## Working style

- Follow the reduced principles (`ub-mode-commit`): **First make it work** (TDD: failing test first, see it fail for the expected reason, smallest fix), **then make it right** (root causes, behavior tests, remove duplication), **follow practice** (small ordered commits whose message says why, what changed, and how it was verified; keep an action log when handing work off).
- Keep the domain model in `GLOSSARY.md` updated when terminology changes.
- Do not mutate `~/.bin`, fish config, or completion directories as part of tests; only install there when explicitly doing an install step.
