package runner

import (
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
)

const Version = "0.1.0"

const usage = `r — universal task runner

Usage:
  r [flags]
  r <task> [args...]
  r --list
  r --help | -h
  r --version
  r completions fish [command]

Task resolution:
  Finds the nearest ancestor directory (the resolution directory) containing a
  manifest: Taskfile (Taskfile.yml, Taskfile.yaml, Taskfile.dist.yml,
  Taskfile.dist.yaml, and lowercase variants), justfile (justfile, Justfile,
  .justfile, .Justfile, JUSTFILE), package.json, or ./gradlew. Sources in that
  directory are considered in priority order: Taskfile, justfile, package.json,
  then Gradle.

Aliases:
  rr [args...]       run the start, dev, or run task
  rt [args...]       run the test task
  rb [args...]       run the build task
  ri [args...]       install dependencies or add packages
  rid [args...]      add dev dependencies
  rit [args...]      add runtime dependencies and their @types packages
  ru [args...]       remove dependencies

Utility flags for r:
  --list             list available tasks with source and description
  --version          print the version
  --help, -h         show this help
  completions fish [command]
                     print fish completions for r and all aliases, or for one
                     command
`

func isKnownApplet(invoked string) bool {
	switch invoked {
	case "r", "rr", "rt", "rb", "ri", "rid", "rit", "ru":
		return true
	}
	return false
}

func Run(invoked string, args []string, cwd string, env []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if !isKnownApplet(invoked) {
		fmt.Fprintf(stderr, "unknown command name %q\n", invoked)
		return 1
	}
	ctx := RunContext{
		Invoked: invoked,
		Dir:     cwd,
		Env:     env,
		Stdin:   stdin,
		Stdout:  stdout,
		Stderr:  stderr,
	}
	if invoked != "r" {
		switch invoked {
		case "ri", "rid", "rit", "ru":
			return runPackageAliasCLI(ctx, invoked, args)
		case "rt":
			return runNamedTask(ctx, "rt", "test", args)
		case "rb":
			return runNamedTask(ctx, "rb", "build", args)
		case "rr":
			return runRunAlias(ctx, args)
		default:
			fmt.Fprintln(stderr, "r: not implemented")
			return 1
		}
	}
	if len(args) == 0 {
		return runList(ctx)
	}
	switch args[0] {
	case "--version":
		fmt.Fprintf(stdout, "r %s\n", Version)
		return 0
	case "--help", "-h":
		fmt.Fprint(stdout, usage)
		return 0
	case "--list":
		return runList(ctx)
	case "--list-tasks":
		return runListTasksHidden(ctx)
	case "--list-deps":
		return runListDepsHidden(ctx)
	case "completions":
		return runCompletions(ctx, args)
	}
	if strings.HasPrefix(args[0], "-") {
		fmt.Fprintf(stderr, "r: unknown flag %q\nRun 'r --help' for usage.\n", args[0])
		return 1
	}
	return runTask(ctx, args[0], args[1:])
}

func runList(ctx RunContext) int {
	m, err := FindResolutionDir(ctx.Dir)
	if err != nil {
		fmt.Fprintf(ctx.Stderr, "r: %v\n", err)
		return 1
	}
	tasks, err := ListWinningTasks(ctx, m)
	if err != nil {
		fmt.Fprintf(ctx.Stderr, "r: %v\n", err)
		return 1
	}
	sort.SliceStable(tasks, func(i, j int) bool {
		return tasks[i].Name < tasks[j].Name
	})
	for _, task := range tasks {
		if task.Description == "" {
			fmt.Fprintf(ctx.Stdout, "%s\t%s\n", task.Name, task.Source)
		} else {
			fmt.Fprintf(ctx.Stdout, "%s\t%s\t%s\n", task.Name, task.Source, task.Description)
		}
	}
	if m.HasGradle {
		fmt.Fprintln(ctx.Stdout, "Gradle tasks are not listed; run ./gradlew tasks")
	}
	if len(tasks) == 0 && !m.HasGradle {
		fmt.Fprintln(ctx.Stdout, "No tasks found.")
	}
	return 0
}

func runListTasksHidden(ctx RunContext) int {
	m, err := FindResolutionDir(ctx.Dir)
	if err != nil {
		if errors.Is(err, ErrNoManifest) {
			return 0
		}
		fmt.Fprintf(ctx.Stderr, "r: %v\n", err)
		return 1
	}
	tasks, err := ListWinningTasks(ctx, m)
	if err != nil {
		fmt.Fprintf(ctx.Stderr, "r: %v\n", err)
		return 1
	}
	sort.SliceStable(tasks, func(i, j int) bool {
		return tasks[i].Name < tasks[j].Name
	})
	for _, task := range tasks {
		display := task.Preview
		if display == "" {
			display = task.Description
		}
		if display == "" {
			display = string(task.Source)
		}
		fmt.Fprintf(ctx.Stdout, "%s\t%s\n", task.Name, display)
	}
	return 0
}

func runCompletions(ctx RunContext, args []string) int {
	if len(args) < 2 || len(args) > 3 || args[0] != "completions" || args[1] != "fish" {
		fmt.Fprintln(ctx.Stderr, "r: usage: r completions fish [command]")
		return 1
	}
	command := ""
	if len(args) == 3 {
		command = args[2]
		if command == "" {
			fmt.Fprintf(ctx.Stderr, "r: unknown completion command %q\n", command)
			return 1
		}
	}
	script, err := FishCompletionScript(command)
	if err != nil {
		fmt.Fprintf(ctx.Stderr, "r: %v\n", err)
		return 1
	}
	fmt.Fprint(ctx.Stdout, script)
	return 0
}

func runListDepsHidden(ctx RunContext) int {
	deps, err := ListPackageDeps(ctx.Dir)
	if err != nil {
		fmt.Fprintf(ctx.Stderr, "r: %v\n", err)
		return 1
	}
	sort.Strings(deps)
	for _, dep := range deps {
		fmt.Fprintln(ctx.Stdout, dep)
	}
	return 0
}

func runPackageAliasCLI(ctx RunContext, invoked string, args []string) int {
	start := time.Now()
	label, exitCode, err := RunPackageAlias(ctx, invoked, args)
	if err != nil {
		fmt.Fprintf(ctx.Stderr, "%s: %v\n", invoked, err)
		return 1
	}
	fmt.Fprintln(ctx.Stderr, FormatElapsedLine(invoked, label, exitCode, time.Since(start)))
	return exitCode
}

func runTask(ctx RunContext, name string, args []string) int {
	return runNamedTask(ctx, "r", name, args)
}

func runNamedTask(ctx RunContext, invoked, name string, args []string) int {
	m, err := FindResolutionDir(ctx.Dir)
	if err != nil {
		fmt.Fprintf(ctx.Stderr, "%s: %v\n", invoked, err)
		return 1
	}
	task, err := ResolveTask(ctx, m, name)
	if err != nil {
		fmt.Fprintf(ctx.Stderr, "%s: %v\n", invoked, err)
		return 1
	}
	return executeTimedTask(ctx, invoked, m.Dir, task, args)
}

func runRunAlias(ctx RunContext, args []string) int {
	m, err := FindResolutionDir(ctx.Dir)
	if err != nil {
		fmt.Fprintf(ctx.Stderr, "rr: %v\n", err)
		return 1
	}
	for _, candidate := range []string{"start", "dev", "run"} {
		task, err := ResolveTaskWithoutGradle(ctx, m, candidate)
		if err == nil {
			return executeTimedTask(ctx, "rr", m.Dir, task, args)
		}
		var notFound *TaskNotFoundError
		if !errors.As(err, &notFound) {
			fmt.Fprintf(ctx.Stderr, "rr: %v\n", err)
			return 1
		}
	}
	if m.HasGradle {
		return executeTimedTask(ctx, "rr", m.Dir, Task{Name: "run", Source: SourceGradle}, args)
	}
	fmt.Fprintf(ctx.Stderr, "rr: no start, dev, or run task found in %s\n", m.Dir)
	return 1
}

func executeTimedTask(ctx RunContext, invoked, dir string, task Task, args []string) int {
	childCtx := RunContext{
		Invoked: invoked,
		Dir:     dir,
		Env:     ctx.Env,
		Stdin:   ctx.Stdin,
		Stdout:  ctx.Stdout,
		Stderr:  ctx.Stderr,
	}
	start := time.Now()
	exitCode, err := ExecuteTask(childCtx, task, args)
	if err != nil {
		fmt.Fprintf(ctx.Stderr, "%s: %v\n", invoked, err)
		return 1
	}
	fmt.Fprintln(ctx.Stderr, FormatElapsedLine(invoked, task.Name, exitCode, time.Since(start)))
	return exitCode
}
