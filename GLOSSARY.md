# Task Runner

`r` is a universal command-line task runner that resolves and runs named tasks from a project's existing manifests, with shorthand aliases and fish completions.

## Language

**Source**:
One of the task providers a project may have: Taskfile, justfile, package.json, or Gradle wrapper.
_Avoid_: runner, backend, tool

**Manifest**:
A file whose presence marks a directory as a candidate for task resolution: a Taskfile, a justfile, a package.json, or a Gradle wrapper.
_Avoid_: config, project file

**Resolution directory**:
The nearest ancestor directory (including the current directory) that contains at least one **Manifest**. Task lookup and listing consider only **Sources** in the **Resolution directory**.
_Avoid_: project root, workdir

**Task**:
A named action exposed by a **Source** and invoked by name through `r`. For package.json, a task is a **Script**.
_Avoid_: target, command, recipe

**Script**:
A package.json task: a named shell body under `scripts`, optionally surrounded by **Lifecycle hooks**.
_Avoid_: npm script, bun script

**Lifecycle hook**:
A `pre<name>` or `post<name>` script that runs immediately before or after the **Script** named `<name>`.
_Avoid_: pre/post task

**Body rewrite**:
The in-memory replacement of `npm run` and `bun run` commands inside a **Script** body with direct `r` invocations before execution.
_Avoid_: transpile, patch

**Command preview**:
The single-line, rewritten **Script** body shown beside a **Script** name in fish completions, so the command is visible before it runs.
_Avoid_: description

**Package manager**:
The tool selected for a **Package operation**: bun for a bun project, otherwise npm.
_Avoid_: installer, PM

**Package operation**:
An install, dependency addition, dev-dependency addition, or dependency removal performed by the **Package manager** on behalf of `ri`, `rid`, `rit`, or `ru`.
_Avoid_: package command

**Alias**:
A short command name linked to `r` that selects either a **Task** by fixed name or a **Package operation**.
_Avoid_: shortcut, abbr

- **Task alias**: `rr`, `rt`, or `rb`; selects one of a fixed set of task names.
- **Package alias**: `ri`, `rid`, `rit`, or `ru`; performs a package operation.

**Shadowed task**:
A task in a lower-priority **Source** of the **Resolution directory** whose name is already provided by a higher-priority **Source**. It is hidden from listing and completion and cannot be reached through `r <name>`.
_Avoid_: duplicate, override

**Elapsed line**:
The single line written to stderr when a command finishes, reporting the wall time of the executed **Task** or **Package operation** and its outcome.
_Avoid_: timer, timing log
