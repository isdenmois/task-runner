package runner

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func ExecuteTask(ctx RunContext, task Task, args []string) (int, error) {
	switch task.Source {
	case SourceTaskfile:
		return runCLITask(ctx, "task", "Taskfile", task.Name, args, true)
	case SourceJustfile:
		return runCLITask(ctx, "just", "justfile", task.Name, args, false)
	case SourceGradle:
		return runGradleTask(ctx, task.Name, args)
	case SourcePackageJSON:
		return 0, errors.New("package.json script execution not implemented")
	default:
		return 0, fmt.Errorf("unsupported task source %q", task.Source)
	}
}

func runCLITask(ctx RunContext, cli, manifestLabel, name string, args []string, separator bool) (int, error) {
	argv := []string{name}
	if separator && len(args) > 0 {
		argv = append(argv, "--")
	}
	argv = append(argv, args...)
	exitCode, err := runStreaming(ctx, cli, argv...)
	if err != nil {
		var notFound *ExecNotFoundError
		if errors.As(err, &notFound) {
			return 0, fmt.Errorf("%s found in %s but the %q CLI is not installed: %w", manifestLabel, ctx.Dir, cli, err)
		}
		return 0, err
	}
	return exitCode, nil
}

func runGradleTask(ctx RunContext, name string, args []string) (int, error) {
	gradlewPath := filepath.Join(ctx.Dir, "gradlew")
	info, err := os.Stat(gradlewPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, fmt.Errorf("gradlew not found in %s", ctx.Dir)
		}
		return 0, fmt.Errorf("inspect %s: %w", gradlewPath, err)
	}
	if info.IsDir() {
		return 0, fmt.Errorf("gradlew not found in %s", ctx.Dir)
	}
	taskArgs := append([]string{name}, args...)
	if info.Mode()&0o111 != 0 {
		return runStreaming(ctx, gradlewPath, taskArgs...)
	}
	shPath, err := lookPathEnv("sh", ctx.Env)
	if err != nil {
		return 0, err
	}
	return runStreaming(ctx, shPath, append([]string{"./gradlew"}, taskArgs...)...)
}
