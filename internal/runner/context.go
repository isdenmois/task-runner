package runner

import "io"

// RunContext carries the process environment for a runner invocation.
type RunContext struct {
	Invoked string
	Dir     string
	Env     []string
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
}
