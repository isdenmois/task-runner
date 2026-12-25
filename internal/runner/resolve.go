package runner

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

type Task struct {
	Name        string
	Description string
	Source      SourceKind
	// Preview is the single-line command preview shown in fish
	// completions. Only package.json scripts set it, to the
	// rewritten script body; other sources leave it empty.
	Preview string
}

type TaskNotFoundError struct {
	Name      string
	Available []string
}

func (e *TaskNotFoundError) Error() string {
	if len(e.Available) == 0 {
		return fmt.Sprintf("task %q not found; no tasks available", e.Name)
	}
	return fmt.Sprintf("task %q not found; available tasks: %s", e.Name, strings.Join(e.Available, ", "))
}

type sourceLister struct {
	present bool
	list    func() ([]Task, error)
}

func manifestSourceListers(ctx RunContext, m Manifest) []sourceLister {
	return []sourceLister{
		{m.HasTaskfile, func() ([]Task, error) { return listTaskfileTasks(ctx, m.Dir) }},
		{m.HasJustfile, func() ([]Task, error) { return listJustfileTasks(ctx, m.Dir) }},
		{m.HasPackageJSON, func() ([]Task, error) { return listPackageJSONTasks(m.Dir) }},
	}
}

func ListWinningTasks(ctx RunContext, m Manifest) ([]Task, error) {
	seen := make(map[string]struct{})
	var winning []Task
	for _, source := range manifestSourceListers(ctx, m) {
		if !source.present {
			continue
		}
		tasks, err := source.list()
		if err != nil {
			return nil, err
		}
		for _, task := range tasks {
			if _, ok := seen[task.Name]; ok {
				continue
			}
			seen[task.Name] = struct{}{}
			winning = append(winning, task)
		}
	}
	sort.SliceStable(winning, func(i, j int) bool {
		return winning[i].Name < winning[j].Name
	})
	return winning, nil
}

func ResolveTaskWithoutGradle(ctx RunContext, m Manifest, name string) (Task, error) {
	availableSet := make(map[string]struct{})
	for _, source := range manifestSourceListers(ctx, m) {
		if !source.present {
			continue
		}
		tasks, err := source.list()
		if err != nil {
			return Task{}, err
		}
		for _, task := range tasks {
			if task.Name == name {
				return task, nil
			}
			availableSet[task.Name] = struct{}{}
		}
	}
	available := make([]string, 0, len(availableSet))
	for taskName := range availableSet {
		available = append(available, taskName)
	}
	sort.Strings(available)
	return Task{}, &TaskNotFoundError{Name: name, Available: available}
}

func ResolveTask(ctx RunContext, m Manifest, name string) (Task, error) {
	task, err := ResolveTaskWithoutGradle(ctx, m, name)
	if err != nil {
		var notFound *TaskNotFoundError
		if errors.As(err, &notFound) && m.HasGradle {
			return Task{Name: name, Source: SourceGradle}, nil
		}
		return Task{}, err
	}
	return task, nil
}
