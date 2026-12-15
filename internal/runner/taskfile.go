package runner

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

type taskfileOutput struct {
	Tasks []taskfileTask `json:"tasks"`
}

type taskfileTask struct {
	Name    string   `json:"name"`
	Desc    string   `json:"desc"`
	Aliases []string `json:"aliases"`
}

func listTaskfileTasks(ctx RunContext, dir string) ([]Task, error) {
	listCtx := ctx
	listCtx.Dir = dir
	stdout, stderr, exitCode, err := runCaptured(listCtx, "task", "--list-all", "--json")
	if err != nil {
		var notFound *ExecNotFoundError
		if errors.As(err, &notFound) {
			return nil, fmt.Errorf("Taskfile found in %s but the \"task\" CLI is not installed: %w", dir, err)
		}
		return nil, err
	}
	if exitCode != 0 {
		return nil, commandFailureError("task --list-all --json", exitCode, stderr)
	}
	var out taskfileOutput
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		return nil, fmt.Errorf("parse task --list-all --json output: %w", err)
	}
	tasks := make([]Task, 0, len(out.Tasks))
	for _, item := range out.Tasks {
		tasks = append(tasks, Task{Name: item.Name, Description: item.Desc, Source: SourceTaskfile})
		for _, alias := range item.Aliases {
			tasks = append(tasks, Task{
				Name:        alias,
				Description: "alias for " + item.Name,
				Source:      SourceTaskfile,
			})
		}
	}
	sort.SliceStable(tasks, func(i, j int) bool {
		return tasks[i].Name < tasks[j].Name
	})
	return tasks, nil
}

func commandFailureError(command string, exitCode int, stderr string) error {
	trimmed := strings.TrimSpace(stderr)
	if trimmed == "" {
		return fmt.Errorf("%s failed (exit %d)", command, exitCode)
	}
	return fmt.Errorf("%s failed (exit %d): %s", command, exitCode, trimmed)
}
