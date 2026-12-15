# Universal task runner `r` — implementation plan

## Context

Build `r`, a universal task runner written in Go, with alias commands `rr`, `rt`, `rb`, `ri`, `rid`, `rit`, `ru`, and fish completions. The agreed domain model lives in `GLOSSARY.md`; the agreed behavior is captured below as binding Global Constraints. The repository currently contains only `GLOSSARY.md`.

All code lives in a single Go module (`module r`) under `internal/runner`, with a thin `cmd/r/main.go`. Tests use fake `task`, `just`, `bun`, `npm`, `r`, and `./gradlew` shell scripts and temp directories, so no test depends on globally installed task runners.

## Global Constraints

These decisions are binding for every task. Do not re-litigate them; if a task text conflicts with one of these, report the conflict to the controller.

- **Stack / packaging**: Go, standard library only (no third-party modules). One binary `r`; alias commands are symlinks to it dispatching on `argv[0]`. Go module path `r`. Linux/macOS shell behavior; fish completions target fish 4 (installed here).
- **Manifests**: recognized files are Taskfile variants (`Taskfile.yml`, `Taskfile.yaml`, `Taskfile.dist.yml`, `Taskfile.dist.yaml`, and the corresponding lowercase `taskfile.*` names), justfile variants (`justfile`, `Justfile`, `.justfile`, `.Justfile`, `JUSTFILE`), `package.json`, and `./gradlew`. A script-less `package.json` still counts as a manifest.
- **Resolution directory**: nearest ancestor of cwd containing any manifest. Only sources in that directory are considered, in priority order Taskfile → justfile → package.json → Gradle wrapper. Per task name, the first source that defines the task wins; if no non-Gradle source defines it and `./gradlew` exists, Gradle is the blind fallback (`./gradlew <name>`). Never climb past the resolution directory.
- **Taskfile/justfile**: shell out to the CLIs (`task --list-all --json`, `task <name> [-- <args>...]`; `just --dump --dump-format json`, `just <name> <args>...`). Missing CLI when its manifest exists is a clear error (completions skip that source). Gradle is never probed/listed; it is run directly via `./gradlew`.
- **Working directory**: child tasks/scripts/package operations run with cwd = the manifest directory (for package aliases, the nearest `package.json` directory).
- **Package.json scripts**: all `scripts` keys are tasks. Execute directly through `/bin/sh -c`; never invoke bun/npm to run scripts. `pre<name>` runs before and `post<name>` after; stop on first nonzero exit. Prepend `node_modules/.bin` directories from the package directory and its ancestors to `PATH`. No npm lifecycle env emulation. Extra args are appended (shell-quoted) to the main script body only.
- **Body rewrite**: before execution, command-aware in-memory shell rewrite of `npm run <name>`, `npm run-script <name>`, and `bun run <name>` into `r <name>`; strip a following `--` separator. Leave quoted strings/echo text, `npm test`, `npm start`, `npx`, and package.json itself untouched. Rewrite hook bodies too.
- **Package aliases**: locate nearest `package.json` walking up from cwd (Taskfile/justfile boundaries ignored). Package manager: bun if `bun.lock` or `bun.lockb` exists walking up from the package directory or `packageManager` starts with `bun`; otherwise npm. Missing chosen binary is a clear error. Args are forwarded verbatim after the PM subcommand:
  - `ri` empty or flags-only (all args start with `-`) → `bun install <args>` / `npm install <args>` (label `install`); otherwise `bun add <args>` / `npm install <args>` (label `add`).
  - `rid <args>` → `bun add -d <args>` / `npm install -D <args>` (label `add dev`); empty args is a usage error; flags-only skips the package-required check.
  - `ru <args>` → `bun remove <args>` / `npm uninstall <args>` (label `remove`); empty args is a usage error; flags-only skips the package-required check.
  - `rit <args>`: runtime add with args verbatim (`bun add <args>` / `npm install <args>`), then for each non-flag package token check `npm view @types/<name> version` via `npm view` only (scoped `@scope/pkg` → `@types/scope__pkg`, version suffix stripped, skip names already starting `@types/`). Existing type packages are added with the original flags as dev deps (`bun add -d <flags...> <types...>` / `npm install -D <flags...> <types...>`). Missing types (nonzero containing 404/E404/Not Found case-insensitively) print a notice and are skipped; other `npm view` failures abort; `npm` missing during a needed check is an error. Empty args is a usage error; flags-only runs the runtime add and skips type checks. All flags from the original args are also applied to the types add.
- **Task aliases**: `rt` = `r test <args>`, `rb` = `r build <args>` using the normal resolver. `rr` tries task names `start`, then `dev`, then `run` using only Taskfile/justfile/package.json (Taskfile/justfile CLI errors still abort); if none exists and `./gradlew` is present it runs `./gradlew run <args>`; otherwise it fails with a clear error. Extra args are forwarded.
- **Elapsed line**: every command that executes a task or package operation prints exactly one stderr line when it finishes: `<invoked>: <label> finished in <duration>` on success, `<invoked>: <label> failed (exit <code>) in <duration>` on failure. Invoked name is the applet name (`r`, `rt`, `rr`, `ri`, ...). Duration format: `<1s` → `850ms` (whole ms, `%dms`); `<60s` → `1.23s` (`%.2fs`); `>=60s` → `1m 2.3s` (`%dm %.1fs`). Measure child wall time including hooks/multi-step package ops. Streamed child output stays untouched. System/config errors before execution exit 1 with `r: <error>` on stderr and no elapsed line.
- **CLI surface**: only via `r`: bare `r` or `r --list` lists winning tasks (deduped, sorted by name) with source and description; `--help`/`-h`, `--version`; `completions fish [command]`; hidden `--list-tasks` and `--list-deps` used by fish completions. No source-prefix syntax or raw passthrough. Unknown task → error including available tasks, exit 1. Child exit codes/signals are forwarded. Task aliases/package aliases forward all their args (no r-flag parsing on aliases).
- **Listing format**: winning tasks sorted by name, shadowed tasks hidden. `r --list` lines: `name<TAB>source<TAB>description` (omit the second tab + description when description is empty). If `./gradlew` is present append a line noting Gradle tasks are not listed (must contain `Gradle` and `not listed`). If there are no tasks and no gradle, print `No tasks found.`. Hidden `--list-tasks` prints `name<TAB>display` sorted, where display is description if non-empty else the source name.
- **Fish completions**: completion files for `r`, `rr`, `rt`, `rb`, `ru`, `ri`, `rid`, `rit`. `r`, `rr`, `rt`, `rb` complete winning task names from Taskfile/justfile/package.json in the resolution directory (with descriptions) at the first argument; `r` additionally completes `--help`, `--list`, `--version`, `completions`, and `fish` after `completions`. `ru` completes dependency names from the nearest package.json (dependencies, devDependencies, optionalDependencies, peerDependencies). `ri`/`rid`/`rit` disable file completion and offer nothing. Completion scripts call `r --list-tasks` / `r --list-deps` dynamically. `r completions fish` (no command) emits the combined script for all 8 command names; with a command name emits that self-contained command's file content.
- **Install**: `make install` builds to `bin/r`, installs to `$(BIN_DIR)` default `$(HOME)/.bin`, creates relative symlinks for the 7 aliases, and writes completion files to `$(COMPLETION_DIR)` default `$(or $(XDG_CONFIG_HOME),$(HOME)/.config)/fish/completions`. `BIN_DIR` and `COMPLETION_DIR` must be overridable.
- **TDD and commits**: every implementer must load and follow the `ub-mode-commit` skill (write failing test first, see it fail for the expected reason, then implement, keep an action log, small ordered commits whose messages say why, what, how proven). Use `t.TempDir()`, fake executable shell scripts, and `RunContext.Env`; do not modify user files outside the repo.
- **Do not dispatch subagents**: implementers implement and write reports only; reviewers are read-only. Review is the controller's job.

## Shared Interfaces

Created across tasks in package `runner` (`internal/runner`):

```go
// context.go (Task 1)
type RunContext struct {
    Dir    string
    Env    []string
    Stdin  io.Reader
    Stdout io.Writer
    Stderr io.Writer
}

// cli.go (Task 1, extended later)
const Version = "0.1.0"
func Run(invoked string, args []string, cwd string, env []string, stdin io.Reader, stdout, stderr io.Writer) int

// manifest.go (Task 1)
type SourceKind string
const (
    SourceTaskfile    SourceKind = "Taskfile"
    SourceJustfile    SourceKind = "justfile"
    SourcePackageJSON SourceKind = "package.json"
    SourceGradle      SourceKind = "Gradle"
)
type Manifest struct {
    Dir string
    HasTaskfile, HasJustfile, HasPackageJSON, HasGradle bool
}
var ErrNoManifest = errors.New("no Taskfile, justfile, package.json, or ./gradlew found")
func FindResolutionDir(start string) (Manifest, error)

// elapsed.go (Task 1)
func FormatDuration(d time.Duration) string
func FormatElapsedLine(invoked, label string, exitCode int, d time.Duration) string

// exec.go (Task 2, extended Task 3)
func lookPathEnv(name string, env []string) (string, error)
func runCaptured(ctx RunContext, name string, args ...string) (stdout, stderr string, exitCode int, err error)
func runStreaming(ctx RunContext, name string, args ...string) (exitCode int, err error)

// resolve.go (Task 2)
type Task struct {
    Name        string
    Description string
    Source      SourceKind
}
type TaskNotFoundError struct {
    Name      string
    Available []string
}
func (e *TaskNotFoundError) Error() string
func ListWinningTasks(ctx RunContext, m Manifest) ([]Task, error)
func ResolveTask(ctx RunContext, m Manifest, name string) (Task, error)
func ResolveTaskWithoutGradle(ctx RunContext, m Manifest, name string) (Task, error)

// run.go (Task 3, extended Task 4)
func ExecuteTask(ctx RunContext, task Task, args []string) (int, error)

// packageops.go (Task 5)
func RunPackageAlias(ctx RunContext, alias string, args []string) (label string, exitCode int, err error)

// packagejson.go (Task 5)
func FindNearestPackageJSON(start string) (dir string, err error)
func ListPackageDeps(start string) ([]string, error)
```

`TaskNotFoundError.Error()` should be `task "<name>" not found` plus `; available tasks: <comma-separated>` when available is non-empty (or `; no tasks available` when empty).

## Task 1: Module foundation, manifest discovery, elapsed formatting, CLI shell

### Files
- `go.mod`
- `cmd/r/main.go`
- `internal/runner/context.go`
- `internal/runner/manifest.go`
- `internal/runner/manifest_test.go`
- `internal/runner/elapsed.go`
- `internal/runner/elapsed_test.go`
- `internal/runner/cli.go`
- `internal/runner/cli_test.go`

### Requirements
- `go.mod`: `module r`, `go 1.24`.
- `main.go`: get cwd, call `runner.Run(filepath.Base(os.Args[0]), os.Args[1:], cwd, os.Environ(), os.Stdin, os.Stdout, os.Stderr)`, exit with its return code; if cwd lookup fails print `r: <err>` to stderr and exit 1.
- `FindResolutionDir`: as in Global Constraints. Check regular files only (`os.Stat`; existence and not a directory). Return `Manifest{Dir: dir, ...}` at the nearest ancestor with any manifest, checking all four source flags in that directory. If none found return `fmt.Errorf("%w in %s or any parent directory", ErrNoManifest, start)`. Path handling with `filepath.Abs`/`filepath.Clean`; if `Abs` errors return the error.
- `FormatDuration` / `FormatElapsedLine`: implement exact rules from Global Constraints. Use `time.Duration`; elapsed line strings exactly: `<invoked>: <label> finished in <duration>` and `<invoked>: <label> failed (exit <n>) in <duration>`.
- `Run` (Task 1 scope):
  - Accept `invoked` already as basename. Known applets: `r`, `rr`, `rt`, `rb`, `ri`, `rid`, `rit`, `ru`. Unknown applet: stderr `unknown command name "<invoked>"`, return 1.
  - For `r`: `--version` prints `r <Version>\n` to stdout and returns 0; `--help` / `-h` prints usage documenting all aliases, task resolution, and utility flags (including `--list`, `--version`, `completions fish`) to stdout and returns 0.
  - All other invocations are placeholders for later tasks: print `r: not implemented` to stderr and return 1. Later tasks replace those branches. Do not create unused speculative abstractions.
- `RunContext` struct as specified.

### Tests (TDD required)
- `manifest_test.go`: nearest ancestor wins; every listed Taskfile and justfile filename variant is recognized (table-driven); script-less `package.json` recognized; `gradlew` recognized; no manifest returns error matching `errors.Is(err, ErrNoManifest)`; starting inside nested subdirectories; a directory named `package.json` is not a manifest file.
- `elapsed_test.go`: `FormatDuration` table: `0`, `0.85s` → `850ms`, `999ms` → `999ms`, `1s` → `1.00s`, `1.234s` → `1.23s`, `59.999s` behavior consistent with `%.2fs`, `60s` → `1m 0.0s`, `62.34s` → `1m 2.3s`; `FormatElapsedLine` success and failure exact strings.
- `cli_test.go`: version output/exit; help output contains aliases and `completions fish`; unknown applet returns 1 and error; placeholder path returns 1.

### Acceptance
`go test ./...` passes; `go vet ./...` passes; no third-party deps.

## Task 2: Source task listing and task resolution

### Files
- `internal/runner/exec.go`
- `internal/runner/exec_test.go`
- `internal/runner/packagejson.go`
- `internal/runner/packagejson_test.go`
- `internal/runner/taskfile.go`
- `internal/runner/taskfile_test.go`
- `internal/runner/justfile.go`
- `internal/runner/justfile_test.go`
- `internal/runner/resolve.go`
- `internal/runner/resolve_test.go`

### Requirements
- `exec.go`:
  - `lookPathEnv(name, env)`: if `name` contains a path separator return it as-is (error only if empty); otherwise search `PATH` from `env` using `filepath.SplitList` and `os.Stat`/executable check; Note `os.Getenv` must not be consulted; tests rely on `ctx.Env`. Return a clear error when not found (e.g. `executable "task" not found in PATH`).
  - `runCaptured(ctx, name, args...)`: resolve via `lookPathEnv(name, ctx.Env)`, run `exec.Command` with `Dir: ctx.Dir`, `Env: ctx.Env`; capture stdout/stderr separately; return `(stdout, stderr, exitCode, err)`. `err` is only for start/IO errors; nonzero exit gives its exit code and `err == nil`. Resolve signaled exits to `128+signal` (Linux `syscall.WaitStatus`).
  - Define `type ExecNotFoundError struct{ Name string }` exported with `Error()` returning `executable "<name>" not found in PATH` for reuse in Tasks 3/5; `lookPathEnv` returns this error (`*ExecNotFoundError`) when the executable is missing, and taskfile/justfile wrap it with `%w`.
- `packagejson.go`:
  - `packageJSON` struct with `Scripts map[string]string`, `PackageManager string`, and `Dependencies`, `DevDependencies`, `OptionalDependencies`, `PeerDependencies` maps (json tags exact camelCase).
  - `readPackageJSON(path string) (packageJSON, error)` reads/parses; clear error on invalid JSON.
  - `listPackageJSONTasks(dir string) ([]Task, error)`: all script keys as `Task{Name: key, Source: SourcePackageJSON}`, sorted by name; missing `scripts` yields empty list (no error).
- `taskfile.go`:
  - `listTaskfileTasks(ctx RunContext, dir string) ([]Task, error)`: run `task --list-all --json` with `Dir: dir` using `runCaptured` and a copy of ctx with `Dir: dir`; if executable missing wrap as `Taskfile found in <dir> but the "task" CLI is not installed: %w`; nonzero exit returns error including trimmed stderr; parse JSON `{tasks:[{name,desc,aliases}]}`; each task + each alias becomes a `Task` with `Source: SourceTaskfile`; alias description `alias for <task name>`; task description from `desc`; sort by name (stable).
- `justfile.go`:
  - `listJustfileTasks(ctx RunContext, dir string) ([]Task, error)`: run `just --dump --dump-format json` with `Dir: dir`; missing CLI error wrapping with `justfile found in <dir> but the "just" CLI is not installed: %w`; nonzero exit error with stderr; parse JSON with `recipes` map (`doc` nullable string, `private` bool, `name` string) and `aliases` map (`name`, `target`); include non-private recipes; include aliases whose target recipe is public with desc `alias for <target>`; descriptions from doc if non-nil/non-empty; sort by name.
- `resolve.go`:
  - `TaskNotFoundError` as in Shared Interfaces with `Error()` exact rules.
  - `ListWinningTasks(ctx, m)`: iterate Taskfile, justfile, package.json sources present in `m`; call listers with manifest dir; on lister error return error immediately; keep first occurrence of each task name (shadowing lower-priority duplicates); return slice sorted by `Name`. Do not include Gradle.
  - `ResolveTaskWithoutGradle(ctx, m, name)`: iterate same sources in order; list each present source; first matching task name returns; collect available names across listed sources; if none return `&TaskNotFoundError{Name: name, Available: sortedUnique}`. Propagate lister errors (missing CLI etc.) immediately.
  - `ResolveTask(ctx, m, name)`: call `ResolveTaskWithoutGradle`; if it returns `*TaskNotFoundError` and `m.HasGradle` return `Task{Name: name, Source: SourceGradle}, nil`; otherwise return result.
  - Tasks on the package.json source must come from the manifest directory's `package.json`.

### Tests (TDD required)
- `exec_test.go`: `lookPathEnv` finds fake script in ctx.Env PATH without process PATH; missing returns `ExecNotFoundError`; `runCaptured` captures stdout/stderr, cwd, exit code, nonzero exit `err == nil`, missing executable error.
- `packagejson_test.go`: scripts sorted; missing scripts empty; invalid JSON error.
- `taskfile_test.go` / `justfile_test.go`: fake `task`/`just` executables in temp PATH (shell scripts printing exact expected JSON and logging args/cwd); assert task list with aliases/descriptions; nonzero exit includes stderr; missing CLI error mentions `Taskfile`/`task` or `justfile`/`just`.
- `resolve_test.go`: per-task fallback Taskfile → justfile → package.json; winning dedupe; shadowed task hidden from `ListWinningTasks`; gradle blind fallback only after non-gradle sources miss; error when Taskfile CLI missing even if package.json has task; found tasks carry correct source/description; `ResolveTaskWithoutGradle` does not fall back to Gradle; available list sorted and included in error.

### Acceptance
`go test ./...`, `go vet ./...` pass.

## Task 3: Task execution, CLI task route, listing, elapsed lines

### Files
- `internal/runner/exec.go` (extend `runStreaming`)
- `internal/runner/exec_test.go` (extend)
- `internal/runner/run.go`
- `internal/runner/run_test.go`
- `internal/runner/cli.go` (wire `r` list and task execution)
- `internal/runner/cli_test.go` (extend)

### Requirements
- `runStreaming(ctx, name, args...)`: resolve executable via `lookPathEnv`; run with `Dir: ctx.Dir`, `Env: ctx.Env`, `Stdin: ctx.Stdin`, `Stdout: ctx.Stdout`, `Stderr: ctx.Stderr`; nonzero exit is not an `err` (returns exit code); start errors return error. Install signal forwarding: put child in its own process group (`SysProcAttr{Setpgid: true}`), catch `os.Interrupt` and `syscall.SIGTERM` while waiting, forward signal to `-pid` process group, and return child exit code (or `128+signal` if signaled). Clean up signal notifications (`signal.Stop`) on every return.
- `run.go`:
  - `ExecuteTask(ctx, task, args)`: dispatch on `task.Source` using ctx with `Dir` = manifest directory (CLI passes ctx.Dir already set to manifest dir; ensure implementation uses ctx.Dir).
    - `SourceTaskfile`: command `task <name>` plus, only when `len(args) > 0`, `--` followed by args. Missing CLI error same manifest message style (`Taskfile found in <dir> ...`).
    - `SourceJustfile`: command `just <name> <args...>`; missing CLI message style.
    - `SourceGradle`: run `./gradlew <name> <args...>` in ctx.Dir. If `<dir>/gradlew` has any execute bit use that path directly; otherwise resolve `sh` via `lookPathEnv` and run `sh ./gradlew ...`. Return exit code. Missing gradlew returns clear error.
    - `SourcePackageJSON`: return an error `package.json script execution not implemented` for now; Task 4 replaces this branch.
  - Exit code propagation for nonzero tasks is via returned `exitCode` with `err == nil`.
- `cli.go` for `r`:
  - utility `--version`/`--help` preserved.
  - `r` with no args or first arg `--list`: find resolution dir (`FindResolutionDir(cwd)`); error → stderr `r: <err>`, exit 1. Call `ListWinningTasks(ctx, m)` where ctx.Dir = cwd; lister functions switch to m.Dir internally. On error print `r: <err>` exit 1. Print winning tasks in exact listing format (sorted by name; lister already sorts, but sort defensively) to stdout. If `m.HasGradle` print one line containing `Gradle` and `not listed` (e.g. `Gradle tasks are not listed; run ./gradlew tasks`). If len(tasks)==0 && !m.HasGradle print `No tasks found.\n`. Return 0.
  - `r` with unknown first arg starting `-` (not `--help/-h/--version/--list`): stderr error `r: unknown flag "<arg>"` and usage hint, exit 1.
  - otherwise first arg is task name, remaining args forwarded: find resolution dir; `ResolveTask(ctx, m, name)`; on `*TaskNotFoundError` stderr `r: <err>`; exit 1; other errors `r: <err>` exit 1. Build child ctx `RunContext{Dir: m.Dir, Env: ctx.Env, Stdin: ctx.Stdin, Stdout: ctx.Stdout, Stderr: ctx.Stderr}`. Time execution: start timer before `ExecuteTask`; if `err != nil` print `r: <err>` exit 1 (no elapsed line); else print `FormatElapsedLine("r", task.Name, exitCode, time.Since(start))` to stderr and return exitCode.
  - Keep aliases placeholder behavior only if not yet implemented; Task 5/6 will add. Do not print `not implemented` for `r` tasks anymore.
- Note for Taskfile/justfile missing CLI during execution: `runStreaming` returns missing executable error; wrap with manifest-specific message in `ExecuteTask` (e.g. `Taskfile found in <dir> but the "task" CLI is not installed: ...`).

### Tests (TDD required)
- `exec_test.go`: `runStreaming` streams stdout/stderr, inherits cwd/env, returns exit code 7 with `err == nil`; child killed by signal (`sh -c 'kill -TERM $$'`) returns 143; forwarding test: fake script writes `$$` to a file, sleeps; run `runStreaming` in goroutine, wait for pid file, send `SIGTERM` to current test process (signal.Notify inside catches it), expect return 143 and child no longer alive (`syscall.Kill(pid, 0)` returns ESRCH after brief wait); ensure test is not parallel and restores signals.
- `run_test.go`: fake `task`, `just`, `gradlew` scripts log argv + cwd; assert `ExecuteTask` forwards args (`task test -- a b`, `just test a b`, `./gradlew test a b`), cwd, exit code; non-executable gradlew falls back to `sh ./gradlew`; missing task/just CLI error message.
- `cli_test.go`: tenant with fake task/just/gradle/package.json:
  - `r --list`/bare lists winning tasks sorted, shows source/description, hides shadowed; gradle note contains `Gradle` and `not listed`; gradle-only directory prints note; empty manifest dir prints `No tasks found.`.
  - `r test arg1` executes resolved taskfile task with args and cwd = manifest dir when invoked from a nested subdirectory; elapsed stderr line matches `^r: test finished in (\\d+ms|\\d+\\.\\d{2}s|\\d+m \\d+\\.\\ds)$`.
  - failing task exit 9 returns 9 and stderr contains `r: test failed (exit 9) in `.
  - unknown task prints error with available tasks, exit 1, no elapsed line.
  - no manifest directory error exit 1.
  - `package.json` script selection: before Task 4 don't include execution; list test can include package tasks.

### Acceptance
`go test ./...`, `go vet ./...` pass.

## Task 4: Package.json scripts — rewrite, direct execution, hooks, args, PATH

### Files
- `internal/runner/rewrite.go`
- `internal/runner/rewrite_test.go`
- `internal/runner/script.go`
- `internal/runner/script_test.go`
- `internal/runner/run.go` (wire `SourcePackageJSON`)
- `internal/runner/cli_test.go` (extend for script CLI behavior)

### Requirements
- `RewriteScriptBody(body string) string`:
  - Shell-aware scanner preserving all unchanged characters exactly.
  - Rewrites a simple command whose command word is unquoted `npm` followed by unquoted `run` or `run-script`, or unquoted `bun` followed by unquoted `run`, when a following unquoted script name token is present in the same simple command. Exact rule: replace the span from the start of the command word (`npm`/`bun`) through the whitespace after `run`/`run-script` with `r ` (single space), so `npm run build` → `r build`, `npm   run   build` → `r build`, and `NODE_ENV=prod   npm run build` → `NODE_ENV=prod   r build` (leading env/whitespace preserved). Rest of the command is preserved verbatim.
  - If immediately after the script name there is a standalone `--` token, remove it: when it is followed by whitespace and another token on the same command replace `[ws]--[ws]` with a single space (`npm run build -- --watch` → `r build --watch`); when it is at the end of the command or before a separator remove `[ws]--` (`npm run build --` → `r build`).
  - Command positions: start of body, after unquoted `;`, `&&`, `||`, `|`, `&`, newline, `(`, `)`, or `{`/`}` when standalone separators; skip leading unquoted env assignments (`NAME=value` with valid identifier) before command word; redirections do not make a new command; quote handling: single quotes and double quotes are opaque (no rewriting inside; including `"$(...)"` okay to leave untouched); backslash escapes inside/outside quotes handled so escaped quotes don't break scanning; comments (`#` at command/word start to newline) opaque.
  - Do not rewrite `npm test`, `npm start`, `npm exec`, `npx ...`, `bun test`, `npm run` with no following script token, or commands with flags between `npm` and `run` (`npm --silent run build` left unchanged); leave `npm run --silent build` unchanged too (first token after `run` starts with `-` treated as missing script name / leave whole command unchanged).
  - Multiple commands in one body rewritten independently.
- `script.go`:
  - `executePackageScript(ctx RunContext, packageDir, name string, args []string) (int, error)`: read `package.json` from `packageDir`; get scripts; main script must exist (error if not). Determine hook bodies: `pre`+name and `post`+name; if the key exists run its (possibly empty) body, if missing ignore it.
  - Run steps in order: pre (no args), main (with args), post (no args). If a step exits nonzero, stop and return that exit code (no post on main failure; no main on pre failure). Each step body rewritten with `RewriteScriptBody`. Main command = rewritten main + for each arg `" " + shellQuote(arg)`; hooks command = rewritten hook only. Use `/bin/sh -c <command>`.
  - Use `runStreaming` for each step with child ctx: `Dir: packageDir`; `Env: prependNodeModulesBin(ctx.Env, packageDir)`; same stdin/stdout/stderr.
  - `prependNodeModulesBin(env []string, dir string) []string`: build list of absolute `<ancestor>/node_modules/.bin` starting at `dir` and walking to filesystem root (nearest first), join with `os.PathListSeparator`, prepend to existing `PATH` entry in env (replace existing PATH entry preserving other env vars/order; if no PATH entry add `PATH=<prepended>`). Include existing PATH portion after a separator if non-empty. Handle env entries `PATH=...` (first occurrence).
  - `shellQuote(s string) string`: POSIX single-quote quoting (`'` → `'\''`, wrap in single quotes); empty string → `''`.
  - Hook scripts are also body-rewritten.
- `run.go`: in `ExecuteTask` for `SourcePackageJSON`, call `executePackageScript(ctx, ctx.Dir, task.Name, args)` (ctx.Dir is manifest dir). Ensure script tasks resolved from package.json in resolution directory.
- CLI already generic; verify elapsed line covers pre+main+post as one timed task and uses `r: <name> ...`.

### Tests (TDD required)
- `rewrite_test.go`: table covering simple `npm run build`, `npm run-script lint`, `bun run dev`, chained `npm run a && npm run b; npm run c | cat`, env prefix `NODE_ENV=prod npm run build` → `NODE_ENV=prod r build`, subshell `(npm run build)`, newline-separated commands, `npm run build -- --watch` / trailing `--`, multiple spaces, quoted `echo "npm run build"` and `echo 'npm run build'` unchanged, `sh -c "npm run build"` unchanged, `npm test`, `npm start`, `npx foo`, `bun test`, `npm run` alone, `npm run --silent build`, `npm --silent run build`, escaped quotes, comment text, mixed commands where only command positions rewrite, no-op bodies empty.
- `script_test.go` (use temp dirs, real `/bin/sh`, fake `npm`/`r` in temp PATH):
  - main script runs in packageDir, stdout/stderr stream, exit code propagated; script body `npm run sub` / `bun run sub` executes fake `r sub` (fake `r` logs argv) and fake `npm` script exits 99 if invoked (proving no PM run); fake `npm` would still be needed for `npm view` later not here.
  - hooks: `prebuild`, `build`, `postbuild` append lines to a log file in order; failure in pre stops main/post; failure in main skips post; post failure propagates exit code; hook body rewrite tested with `npm run other` in hook.
  - args forwarding: `r test "hello world" --flag` via `ExecuteTask` or CLI reaches the script as exact shell-quoted arguments: script body `echo` with args `hello world`, `--flag` produces stdout `hello world --flag` (trimmed); test also verifies an arg containing single quotes is preserved.
  - PATH: create `packageDir/node_modules/.bin/mytool` and `parent/node_modules/.bin/parenttool`; script calls both; assert env PATH ordering in output or commands succeed; assert PATH begins nearest node_modules/.bin then parent then original PATH; test env without PATH too.
  - CLI test: `r test` in nested subdir runs package script with cwd=manifest dir; `r test` selects Taskfile over package; script-only project works with elapsed line; failing script returns exit and elapsed failure line; pre/post included in elapsed line timing not separately printed.
  - malformed package.json error clear.

### Acceptance
`go test ./...`, `go vet ./...` pass.

## Task 5: Package aliases `ri`, `rid`, `rit`, `ru`

### Files
- `internal/runner/packageops.go`
- `internal/runner/packageops_test.go`
- `internal/runner/packagejson.go` (add `FindNearestPackageJSON`, `ListPackageDeps`)
- `internal/runner/packagejson_test.go` (extend)
- `internal/runner/cli.go` (route package aliases with timing)
- `internal/runner/cli_test.go` (extend)

### Requirements
- `FindNearestPackageJSON(start string) (dir string, err error)`: walk up from abs start; first dir with regular `package.json` returns dir; error clear (`no package.json found in <start> or any parent directory`).
- `DetectPackageManager(packageDir string) PackageManager` (type `PackageManager string`, constants `PackageManagerBun = "bun"`, `PackageManagerNPM = "npm"`): bun if `bun.lock` or `bun.lockb` regular file exists in packageDir or any ancestor; OR package.json `packageManager` string starts with `bun` (`strings.HasPrefix(field, "bun")`); otherwise npm. The caller reads the package.json with `readPackageJSON`; malformed JSON aborts the command with an error.
- `ListPackageDeps(start string) ([]string, error)`: find nearest package.json; if none return empty slice, nil; parse JSON; union keys of dependencies, devDependencies, optionalDependencies, peerDependencies; return sorted unique; invalid JSON returns error.
- `RunPackageAlias(ctx, alias, args) (label string, exitCode int, err error)`:
  - Only aliases `ri`, `rid`, `rit`, `ru`; invalid alias error.
  - Find nearest package.json from `ctx.Dir`; error → return "", 0, err. Read package.json; detect PM; resolve PM executable via `lookPathEnv(pmName, ctx.Env)`; if missing return error containing chosen manager name and "not found in PATH" (clear). Child ctx for commands uses `Dir: packageDir`; same env/stdio.
  - Build/execute commands exactly per Global Constraints; return label as specified (`install`, `add`, `add dev`, `add`, `remove`). Config/setup errors (no package.json, missing chosen PM binary, invalid args) return `err != nil` and no elapsed line. Once a PM command starts, nonzero exits return `exitCode != 0` and `err == nil` so CLI prints the failed elapsed line.
  - `ri` token classification: all args start with `-` (including empty args) → install; otherwise add. Forward args verbatim in order.
  - `rid`/`ru`: empty args → return error usage message (e.g. `rid requires at least one package or flag`; CLI prints error exit 1 no elapsed line); flags-only does not error.
  - `rit`: empty args → usage error. Split args into `flags` (tokens starting with `-`) and `packages` (all others including tokens after flags; order preserved for runtime command). If zero packages: run runtime add with all original args verbatim and return label "add". If packages: run runtime add with all original args; if nonzero return it; compute type names in package order dedupe:
    - parse base: strip version suffix using the last `@` in the spec when its index > 0 (`@scope/name` has index 0, so unchanged; `@scope/name@1.2` → `@scope/name`; `react@18` → `react`). If base starts with `@types/`, skip type check.
    - map: if base starts `@scope/name` (base[0]=='@'): strip `@`, replace first `/` with `__`, prefix `@types/` → `@types/scope__name`; else `@types/<base>`.
    - For each type name run `npm view <types> version` using `runCaptured` with child ctx (Dir packageDir, env ctx.Env). If `npm` missing via lookPathEnv (ExecNotFoundError) return error clear. If exit 0 → include type. If exit nonzero and combined stdout+stderr (lowercase) contains `404` or `e404` or `not found` → print notice to `ctx.Stderr`: `r: no @types package for <base>; skipped\n` and exclude. Otherwise return error including exit status/output. (Notices go to ctx.Stderr, not captured.)
    - If collected types non-empty: run dev add with flags (original order) followed by types (deduped order): bun `bun add -d <flags...> <types...>`; npm `npm install -D <flags...> <types...>`. If nonzero return exit code. Return label "add".
    - Flags-only `rit --exact` skips type check and runs runtime add with args (`bun add --exact` etc.).
  - Commands executed via `runStreaming` with child ctx; env PATH allows fake scripts. For npm view capture use `runCaptured`.
- `cli.go`:
  - For invoked `ri`/`rid`/`rit`/`ru`: find package.json/run through `RunPackageAlias`, timed: start timer before call; if err != nil print `<invoked>: <err>` to stderr exit 1 (no elapsed line); else print `FormatElapsedLine(invoked, label, exitCode, elapsed)` to stderr and return exitCode. Note RunPackageAlias itself returns config errors before running (e.g. invalid args) → no elapsed line. If first command fails exitCode nonzero + err nil → failed elapsed line.
  - Ensure aliases forward all args (including `-h/--help`, flags) untouched to package op.

### Tests (TDD required)
- Helpers create fake `bun`/`npm` scripts in temp `runnerbin` dir that append `basename argv...` plus cwd to a log file (path in env e.g. `FAKE_LOG`), handle `npm view <pkg> version` by checking env-controlled responses (e.g. `FAKE_VIEW_EXISTS`, `FAKE_VIEW_MODE=error`), and exit code from env `FAKE_EXIT` or per-command.
- `packagejson_test.go`: nearest package.json walking up, error; deps listing all four sections unique sorted, no package.json returns empty nil.
- `packageops_test.go` table-driven for PM bun vs npm:
  - Detection: bun.lock, bun.lockb, lockfile in ancestor, packageManager "bun@1.4.5", packageManager "npm@10.0.0" → npm, no lock/field → npm.
  - `ri` no args, flags only, flags + packages, multiple packages exact argv order; `rid` package/flags order/empty error/flags-only; `ru` package/flags/empty error/flags-only; labels exact.
  - `rit` jest happy path: runtime add → npm view → dev add order; no types skip notice and exit 0; network error aborts; scoped/version parsing mapping; `@types/foo` skip check; flags applied to runtime and dev adds; flags-only help path; runtime failure stops before view/dev; dev failure exit code; missing npm only when type check needed; missing bun/npm binary error; no package.json error; cwd = package dir (even when ctx.Dir is nested subdir); multiple packages dedupe types.
  - CLI timing: `Run("ri", ...)` prints `ri: add finished in ...` / failed exit line with exit code from fake; errors (e.g. no package.json, usage) exit 1 no elapsed line; `rit` prints one elapsed line only; args like `--help` forwarded to fake PM.
- Ensure fake scripts capture stdout/stderr properly; since commands stream to ctx.Stdout/Stderr, tests can capture via bytes buffers passed to `Run`.

### Acceptance
`go test ./...`, `go vet ./...` pass.

## Task 6: Task aliases `rr`, `rt`, `rb`

### Files
- `internal/runner/cli.go` (alias helpers/routing)
- `internal/runner/aliases_test.go`

### Requirements
- Implement invoked `rt` and `rb`: resolve task name `test` / `build` through normal `r` task execution path (same resolution dir, ResolveTask including Gradle fallback, ExecuteTask, args forwarded). Elapsed line prefix uses invoked name (`rt`/`rb`) and label is resolved task name (`test`/`build`). Errors prefixed `<invoked>: <err>`.
- Implement invoked `rr`:
  - Find resolution dir; error → stderr `rr: <err>` exit 1.
  - For each candidate in `start`, `dev`, `run`: call `ResolveTaskWithoutGradle(ctx, m, candidate)`. If found: execute via ExecuteTask with args, timed with invoked `rr` and label candidate; return exit code. If error is `*TaskNotFoundError` continue to next candidate; any other error (e.g. missing `task` CLI) surface `rr: <err>` exit 1 immediately.
  - If none found: if `m.HasGradle` execute `Task{Name: "run", Source: SourceGradle}` with args, timed invoked `rr` label `run`; else stderr `rr: no start, dev, or run task found in <m.Dir>` exit 1 (no elapsed line).
  - Forward extra args only to chosen task; none consumed as r flags.
- Refactor shared `r` task execution and alias timed execution into helpers to avoid duplication (one decision in one place); keep code clear.

### Tests (TDD required)
`aliases_test.go` using fake task/just/gradle/package.json and `Run`:
- `rt` runs `test` from Taskfile with args forwarded and elapsed `rt: test finished in ...`; `rb` runs `build` and falls back to `./gradlew build` when only gradlew; failures propagate exit code and failed elapsed line with alias prefix.
- `rr` candidate order: package.json has dev+run → picks dev; package.json start+dev → start; Taskfile dev vs package.json start → start wins (name order outer); Taskfile start vs package.json start → Taskfile wins (source order inner); no start/dev/run + gradlew → `./gradlew run args`; Taskfile only build + gradlew → gradle run; no candidates and no gradle → error mentions start/dev/run; Taskfile manifest with missing `task` CLI errors instead of falling back to gradle; args forwarded; cwd manifest dir; elapsed prefix `rr` and selected label.
- `rr` doesn't blindly run `./gradlew start` when gradlew only and start absent: must run `run` (assert fake gradlew logged `run`).

### Acceptance
`go test ./...`, `go vet ./...` pass.

## Task 7: Fish completions and hidden listing helpers

### Files
- `internal/runner/completions.go`
- `internal/runner/completions_test.go`
- `internal/runner/cli.go` (add `--list-tasks`, `--list-deps`, `completions fish [command]`)
- `internal/runner/cli_test.go` (extend)
- `internal/runner/packagejson.go` (already has ListPackageDeps from Task 5; no change)

### Requirements
- CLI for `r`:
  - `--list-tasks`: FindResolutionDir from cwd; if `errors.Is(err, ErrNoManifest)` print nothing and return 0; other error print `r: <err>` exit 1. List winning tasks via `ListWinningTasks`; error print `r: <err>` exit 1. Sort by name defensively; print `name<TAB>display\n` where display = Description if non-empty else source name; no gradle.
  - `--list-deps`: `ListPackageDeps(cwd)`; error print `r: <err>` exit 1; print each dep sorted one per line; no package.json → no output exit 0.
  - `completions`: require `args` = `["completions", "fish"]` or `["completions","fish",command]`; otherwise stderr error `r: usage: r completions fish [command]` exit 1. Command must be one of `r`, `rr`, `rt`, `rb`, `ri`, `rid`, `rit`, `ru` else error exit 1. Print generated script to stdout, exit 0.
- `completions.go`:
  - `FishCompletionScript(command string) (string, error)`: for command `r` (empty `command` returns the combined script for all 8 commands; unknown command returns an error):
    - define fish helper function invoking `r --list-tasks 2>/dev/null` and complete first argument (`test (count (commandline -opc)) -eq 1`) with tasks plus `--help --list --version completions`; complete `fish` after `completions` (`__fish_seen_subcommand_from completions`); and suppress file completion for first-arg task completion. Must be valid fish syntax and work under `fish -c 'source <(cat script); complete -C"r "'`.
    - Task names with descriptions from `--list-tasks` tab-separated must show descriptions. Note `complete -C` output shows `task<TAB>desc`.
  - for `rr`, `rt`, `rb`: self-contained script defining a uniquely named helper function calling `r --list-tasks 2>/dev/null` and completing first arg with tasks; no utility flags. The file must register completions for its own command name only.
  - for `ru`: helper calling `r --list-deps 2>/dev/null`; complete first arg with deps.
  - for `ri`, `rid`, `rit`: register `complete -c <cmd> -f` (disable file completion, offer nothing).
  - `r completions fish` (no command) = combined script containing the scripts for all 8 command names concatenated with newlines; self-contained function names must not collide (use command-specific helper names). With command = that command's script only. Ensure scripts are syntactically valid fish in both modes.
- No gradle completion anywhere.
- Help text in `cli.go` already mentions `completions fish` from Task 1; hidden flags are not listed in help; keep utility `--list`/`--help`/`--version`/`completions`.

### Tests (TDD required)
- `completions_test.go`:
  - generate scripts for each command and combined; assert each per-command script contains only expected `complete -c <cmd>` registrations (e.g., rr script doesn't register `-c r` utility flags except helper invocation; ri script disables files; ru uses `--list-deps`; r script mentions `--list-tasks`, `--help`, `--list`, `--version`, `completions`, `fish`).
  - Fish integration (skip if `fish` not in PATH): create temp fake `r` executable in PATH handling `--list-tasks` printing `test\tRun tests\nbuild\n` and `--list-deps` printing `react\nzod\n`; run `fish -c 'source <scriptfile>; complete -C"r "'` (and other commands) using scripts written to temp files; assert output contains `test\tRun tests`, `build`, `--help`; for `ru` contains `react` and `zod`; `r completions ` gives `fish`; `r ` and `rr ` both list tasks; `ri ` gives no completions. Pass env PATH to fish; capture stdout/stderr; `complete -C` must exit 0. Verify both combined and per-command scripts load without fish syntax errors.
  - CLI tests through `Run`: `--list-tasks` output exact with fallback source display, sorted; no manifest exits 0 empty; `--list-deps` with deps sorted, no package.json empty; `r completions fish` combined includes all command names; per-command output matches generator; bad usage/unknown command errors exit 1; `--list-tasks` skips gradle and hidden tasks dedupe.
  - update cli_test if `--help` expectations already satisfied.

### Acceptance
`go test ./...`, `go vet ./...` pass including fish integration when fish available.

## Task 8: Makefile, install target, repository ignore

### Files
- `Makefile`
- `.gitignore`

### Requirements
- `.gitignore`: ignore `/bin/` (build output). Do not ignore `.superpowers` (it self-ignores) — no need.
- `Makefile`:
  - Variables: `GO ?= go`, `BIN_DIR ?= $(HOME)/.bin`, `COMPLETION_DIR ?= $(or $(XDG_CONFIG_HOME),$(HOME)/.config)/fish/completions`, `ALIASES := rr rt rb ri rid rit ru`.
  - `.PHONY: build test install`.
  - `build`: `$(GO) build -o bin/r ./cmd/r`.
  - `test`: `$(GO) test ./...`.
  - `install: build`: `mkdir -p "$(BIN_DIR)" "$(COMPLETION_DIR)"`; `install -m 0755 bin/r "$(BIN_DIR)/r"`; for each alias `ln -sf r "$(BIN_DIR)/$$a"` (relative symlink target); for each cmd in r + aliases run `./bin/r completions fish $$c > "$(COMPLETION_DIR)/$$c.fish"`. Use the built binary path, not PATH `r`, to avoid stale installations. Quoting safe with shell vars.
  - No extra targets; keep it minimal (no `clean` target).

### Tests / Verification (TDD not applicable to Makefile; still verify behavior)
- Add no Go tests; verification commands:
  - `tmp=$(mktemp -d); make install BIN_DIR="$tmp/bin" COMPLETION_DIR="$tmp/completions"; ls -l "$tmp/bin"; for a in r rr rt rb ri rid rit ru; do test -x "$tmp/bin/$a"; test -s "$tmp/completions/$a.fish"; done; readlink "$tmp/bin/rr"` must be `r`; `"$tmp/bin/r --version"` outputs `r 0.1.0`.
  - `make test`, `go vet ./...`.
- Report verification output in report file.

### Acceptance
`make test`, temp `make install` verification pass; no user home files touched by the task's verification.

## Final Verification

Controller runs after all tasks complete:
- `go test ./...`
- `go vet ./...`
- `make test`
- `tmp=$(mktemp -d); make install BIN_DIR="$tmp/bin" COMPLETION_DIR="$tmp/completions"; for a in r rr rt rb ri rid rit ru; do test -x "$tmp/bin/$a" || exit 1; test -s "$tmp/completions/$a.fish" || exit 1; done; test "$(readlink "$tmp/bin/rr")" = r; "$tmp/bin/r --version"`
- Fish completion smoke check with the installed binary in a temp project (fake or real manifests).
- Then whole-branch review, fix wave if needed, and final install to the user's `~/.bin` and `~/.config/fish/completions` plus removal of line 46 (`abbr -a r --function projectdo_run`) from `~/.config/fish/conf.d/abbrs.fish` as approved by the user. Do not run the final user-home install until the whole-branch review is clean.
