package runner

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

type packageJSON struct {
	Scripts              map[string]string `json:"scripts"`
	PackageManager       string            `json:"packageManager"`
	Dependencies         map[string]string `json:"dependencies"`
	DevDependencies      map[string]string `json:"devDependencies"`
	OptionalDependencies map[string]string `json:"optionalDependencies"`
	PeerDependencies     map[string]string `json:"peerDependencies"`
}

func readPackageJSON(path string) (packageJSON, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return packageJSON{}, fmt.Errorf("read %s: %w", path, err)
	}
	var pkg packageJSON
	if err := json.Unmarshal(data, &pkg); err != nil {
		return packageJSON{}, fmt.Errorf("parse %s: %w", path, err)
	}
	return pkg, nil
}

func listPackageJSONTasks(dir string) ([]Task, error) {
	pkg, err := readPackageJSON(filepath.Join(dir, "package.json"))
	if err != nil {
		return nil, err
	}
	tasks := make([]Task, 0, len(pkg.Scripts))
	for name := range pkg.Scripts {
		tasks = append(tasks, Task{Name: name, Source: SourcePackageJSON})
	}
	sort.SliceStable(tasks, func(i, j int) bool {
		return tasks[i].Name < tasks[j].Name
	})
	return tasks, nil
}
