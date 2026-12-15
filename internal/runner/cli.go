package runner

import (
	"fmt"
	"io"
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
	if invoked == "r" && len(args) > 0 {
		switch args[0] {
		case "--version":
			fmt.Fprintf(stdout, "r %s\n", Version)
			return 0
		case "--help", "-h":
			fmt.Fprint(stdout, usage)
			return 0
		}
	}
	fmt.Fprintln(stderr, "r: not implemented")
	return 1
}
