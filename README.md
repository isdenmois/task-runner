# r — universal task runner

`r` runs tasks from the project files you already have: Taskfile, justfile, `package.json`, and the Gradle wrapper. It also provides short aliases for common tasks and package operations, plus fish completions.

## Installation

Build and install `r`, its aliases (`rr`, `rt`, `rb`, `ri`, `rid`, `rit`, `ru`), and fish completions:

```fish
task install
```

This installs the binary to `~/.bin/r`, creates alias symlinks beside it, and writes completion files to `~/.config/fish/completions/`.

Install locations can be overridden with Taskfile variables or environment variables:

```fish
task install BIN_DIR=/usr/local/bin COMPLETION_DIR=~/.config/fish/completions
```

Other tasks:

```fish
task build   # build bin/r
task test    # run Go tests
```

If `task` is installed through mise without a global version, use `mise x task@3.54.0 -- task test` or set a version with `mise use -g task@3.54.0`.

## Usage

```text
r                      # list available tasks
r <task> [args...]     # run a task, forwarding arguments
r --list               # list available tasks
r --version
r --help
r completions fish [command]
```

### Which task runs?

`r` finds the nearest ancestor directory containing any manifest (the **resolution directory**):

- Taskfile: `Taskfile.yml`, `Taskfile.yaml`, `Taskfile.dist.yml`, `Taskfile.dist.yaml`, and lowercase variants
- justfile: `justfile`, `Justfile`, `.justfile`, `.Justfile`, `JUSTFILE`
- `package.json`
- `./gradlew`

Only sources in that directory are considered, in priority order:

1. Taskfile
2. justfile
3. `package.json`
4. Gradle wrapper (blind fallback: `./gradlew <task>`)

Task names are looked up in that order. A lower-priority source is used only when higher-priority sources in the same directory do not define the requested task. `r` never climbs past the resolution directory.

Taskfile and justfile discovery/execution shell out to `task` and `just`. `package.json` is read directly, and `./gradlew` is invoked directly.

### Elapsed time

Every executed task or package operation prints one line to stderr when it finishes:

```text
r: test finished in 1.23s
r: build failed (exit 2) in 850ms
```

Durations are shown as `ms` under one second, seconds with two decimals under a minute, and minutes/seconds above that.

## Aliases

| Command | Behavior |
| --- | --- |
| `rr [args...]` | Run the first existing task among `start`, `dev`, `run` (non-Gradle sources). If none exists and `./gradlew` is present, run `./gradlew run`. |
| `rt [args...]` | Run the `test` task. |
| `rb [args...]` | Run the `build` task. |
| `ri [args...]` | Install dependencies, or add packages. |
| `rid [args...]` | Add dev dependencies. |
| `rit [args...]` | Add runtime dependencies and their matching `@types/*` dev dependencies. |
| `ru [args...]` | Remove dependencies. |

Extra arguments are forwarded to the selected task. All aliases work by dispatching on `argv[0]`.

### Package aliases

`ri`, `rid`, `rit`, and `ru` operate in the nearest `package.json` directory walking up from the current directory.

They pick bun when `bun.lock` or `bun.lockb` exists (including in an ancestor) or `packageManager` starts with `bun`; otherwise npm.

```fish
ri                      # bun install / npm install
ri react zod            # bun add react zod / npm install react zod
rid vite                # bun add -d vite / npm install -D vite
rit jest                # add jest, then add @types/jest as a dev dependency
ru svelte               # bun remove svelte / npm uninstall svelte
```

Flags are forwarded verbatim to the package manager:

```fish
ri --frozen-lockfile    # bun install --frozen-lockfile / npm install --frozen-lockfile
rid --exact vite        # bun add -d --exact vite / npm install -D --exact vite
```

For `rit`, `r` adds the runtime packages first, then checks `npm view @types/<pkg> version` for each package. Missing type packages are skipped with a notice; scoped packages map `@scope/pkg` to `@types/scope__pkg`.

## `package.json` scripts

Package scripts run directly with `/bin/sh -c`, without loading bun/npm:

- `pre<name>` runs before `<name>`, and `post<name>` runs after it if the main script succeeds.
- The package directory's and its ancestors' `node_modules/.bin` directories are prepended to `PATH`.
- Extra arguments are shell-quoted and appended to the main script only.
- Before each step, stderr shows the exact script body being executed:

```text
r: prebuild: echo pre
r: build: r clean && tsc
r: postbuild: echo post
```

- In-memory rewriting replaces command-position `npm run <name>`, `npm run-script <name>`, and `bun run <name>` with `r <name>`. A following `--` separator is stripped. Quoted strings, `npm test`, `npm start`, and `npx` are left alone; `package.json` itself is never edited.

## Fish completions

Completion files are installed for `r` and all aliases.

- `r`, `rr`, `rt`, and `rb` complete task names from Taskfile, justfile, and `package.json` in the resolution directory. For `package.json` scripts, the completion shows the script's command as a preview — the rewritten body that `r` would execute, collapsed to a single line.
- `ru` completes dependency names from the nearest `package.json`.
- `r` also completes `--help`, `--list`, and `--version`.

Completions are generated dynamically via hidden `r --list-tasks` and `r --list-deps` helpers. To print them without installing:

```fish
r completions fish            # all command completion scripts
r completions fish r          # script for one command
```

## Development

See [AGENT.md](AGENT.md) for repository guidance and [GLOSSARY.md](GLOSSARY.md) for the domain vocabulary.
