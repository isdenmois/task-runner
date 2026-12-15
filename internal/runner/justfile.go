package runner

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

type justOutput struct {
	Recipes map[string]justRecipe `json:"recipes"`
	Aliases map[string]justAlias  `json:"aliases"`
}

type justRecipe struct {
	Name    string  `json:"name"`
	Doc     *string `json:"doc"`
	Private bool    `json:"private"`
}

type justAlias struct {
	Name   string `json:"name"`
	Target string `json:"target"`
}

func listJustfileTasks(ctx RunContext, dir string) ([]Task, error) {
	listCtx := ctx
	listCtx.Dir = dir
	stdout, stderr, exitCode, err := runCaptured(listCtx, "just", "--dump", "--dump-format", "json")
	if err != nil {
		var notFound *ExecNotFoundError
		if errors.As(err, &notFound) {
			return nil, fmt.Errorf("justfile found in %s but the \"just\" CLI is not installed: %w", dir, err)
		}
		return nil, err
	}
	if exitCode != 0 {
		return nil, commandFailureError("just --dump --dump-format json", exitCode, stderr)
	}
	var out justOutput
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		return nil, fmt.Errorf("parse just --dump --dump-format json output: %w", err)
	}
	tasks := make([]Task, 0, len(out.Recipes))
	for key, recipe := range out.Recipes {
		if recipe.Private {
			continue
		}
		name := recipe.Name
		if name == "" {
			name = key
		}
		description := ""
		if recipe.Doc != nil && *recipe.Doc != "" {
			description = *recipe.Doc
		}
		tasks = append(tasks, Task{Name: name, Description: description, Source: SourceJustfile})
	}
	for key, alias := range out.Aliases {
		recipe, ok := out.Recipes[alias.Target]
		if !ok || recipe.Private {
			continue
		}
		name := alias.Name
		if name == "" {
			name = key
		}
		tasks = append(tasks, Task{
			Name:        name,
			Description: "alias for " + alias.Target,
			Source:      SourceJustfile,
		})
	}
	sort.SliceStable(tasks, func(i, j int) bool {
		return tasks[i].Name < tasks[j].Name
	})
	return tasks, nil
}
