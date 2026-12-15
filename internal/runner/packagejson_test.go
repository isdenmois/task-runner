package runner

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writePackageJSON(t *testing.T, dir, content string) string {
	t.Helper()
	path := filepath.Join(dir, "package.json")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

func TestListPackageJSONTasksSorted(t *testing.T) {
	dir := t.TempDir()
	writePackageJSON(t, dir, `{
		"scripts": {
			"test": "echo t",
			"build": "echo b",
			"dev": "echo d",
			"prebuild": "echo pre"
		}
	}`)

	tasks, err := listPackageJSONTasks(dir)
	if err != nil {
		t.Fatalf("listPackageJSONTasks error: %v", err)
	}
	want := []Task{
		{Name: "build", Source: SourcePackageJSON},
		{Name: "dev", Source: SourcePackageJSON},
		{Name: "prebuild", Source: SourcePackageJSON},
		{Name: "test", Source: SourcePackageJSON},
	}
	if !reflect.DeepEqual(tasks, want) {
		t.Errorf("tasks = %#v, want %#v", tasks, want)
	}
}

func TestListPackageJSONTasksMissingScripts(t *testing.T) {
	for name, content := range map[string]string{
		"missing": `{"name": "x"}`,
		"empty":   `{"scripts": {}}`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writePackageJSON(t, dir, content)

			tasks, err := listPackageJSONTasks(dir)
			if err != nil {
				t.Fatalf("listPackageJSONTasks error: %v", err)
			}
			if len(tasks) != 0 {
				t.Errorf("tasks = %#v, want empty", tasks)
			}
		})
	}
}

func TestListPackageJSONTasksInvalidJSON(t *testing.T) {
	dir := t.TempDir()
	writePackageJSON(t, dir, `{"scripts":`)

	tasks, err := listPackageJSONTasks(dir)
	if err == nil {
		t.Fatal("listPackageJSONTasks error = nil, want invalid JSON error")
	}
	if !strings.Contains(err.Error(), "package.json") {
		t.Errorf("error = %q, want it to mention package.json", err)
	}
	if len(tasks) != 0 {
		t.Errorf("tasks = %#v, want empty", tasks)
	}
}

func TestReadPackageJSONParsesMetadataAndDependencies(t *testing.T) {
	dir := t.TempDir()
	path := writePackageJSON(t, dir, `{
		"packageManager": "bun@1.1.0",
		"dependencies": {"a": "1.0.0"},
		"devDependencies": {"b": "2.0.0"},
		"optionalDependencies": {"c": "3.0.0"},
		"peerDependencies": {"d": "4.0.0"}
	}`)

	pkg, err := readPackageJSON(path)
	if err != nil {
		t.Fatalf("readPackageJSON error: %v", err)
	}
	if pkg.PackageManager != "bun@1.1.0" {
		t.Errorf("PackageManager = %q, want %q", pkg.PackageManager, "bun@1.1.0")
	}
	checks := []struct {
		name string
		got  map[string]string
		want map[string]string
	}{
		{"Dependencies", pkg.Dependencies, map[string]string{"a": "1.0.0"}},
		{"DevDependencies", pkg.DevDependencies, map[string]string{"b": "2.0.0"}},
		{"OptionalDependencies", pkg.OptionalDependencies, map[string]string{"c": "3.0.0"}},
		{"PeerDependencies", pkg.PeerDependencies, map[string]string{"d": "4.0.0"}},
	}
	for _, check := range checks {
		if !reflect.DeepEqual(check.got, check.want) {
			t.Errorf("%s = %#v, want %#v", check.name, check.got, check.want)
		}
	}
}
