package main

import (
	"fmt"
	"os"
	"path/filepath"

	"r/internal/runner"
)

func main() {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "r: %v\n", err)
		os.Exit(1)
	}
	os.Exit(runner.Run(filepath.Base(os.Args[0]), os.Args[1:], cwd, os.Environ(), os.Stdin, os.Stdout, os.Stderr))
}
