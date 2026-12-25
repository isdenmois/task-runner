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
		{Name: "build", Source: SourcePackageJSON, Preview: "echo b"},
		{Name: "dev", Source: SourcePackageJSON, Preview: "echo d"},
		{Name: "prebuild", Source: SourcePackageJSON, Preview: "echo pre"},
		{Name: "test", Source: SourcePackageJSON, Preview: "echo t"},
	}
	if !reflect.DeepEqual(tasks, want) {
		t.Errorf("tasks = %#v, want %#v", tasks, want)
	}
}

func TestListPackageJSONTasksPreviewIsRewrittenSingleLineCommand(t *testing.T) {
	dir := t.TempDir()
	writePackageJSON(t, dir, `{
		"scripts": {
			"build": "npm run clean -- --verbose &&\n\techo\tbuilt",
			"empty": "",
			"dev": "vite"
		}
	}`)

	tasks, err := listPackageJSONTasks(dir)
	if err != nil {
		t.Fatalf("listPackageJSONTasks error: %v", err)
	}
	want := []Task{
		{Name: "build", Source: SourcePackageJSON, Preview: "r clean --verbose && echo built"},
		{Name: "dev", Source: SourcePackageJSON, Preview: "vite"},
		{Name: "empty", Source: SourcePackageJSON},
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

func TestFindNearestPackageJSONWalksUpAndPrefersNearest(t *testing.T) {
	root := t.TempDir()
	writePackageJSON(t, root, `{}`)
	nested := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("mkdir nested: %v", err)
	}

	got, err := FindNearestPackageJSON(nested)
	if err != nil {
		t.Fatalf("FindNearestPackageJSON error: %v", err)
	}
	if got != root {
		t.Errorf("dir = %q, want %q", got, root)
	}

	writePackageJSON(t, nested, `{}`)
	got, err = FindNearestPackageJSON(nested)
	if err != nil {
		t.Fatalf("FindNearestPackageJSON nearest error: %v", err)
	}
	if got != nested {
		t.Errorf("dir = %q, want nearest %q", got, nested)
	}
}

func TestFindNearestPackageJSONSkipsDirectoryNamedPackageJSON(t *testing.T) {
	root := t.TempDir()
	writePackageJSON(t, root, `{}`)
	child := filepath.Join(root, "child")
	if err := os.MkdirAll(filepath.Join(child, "package.json"), 0o755); err != nil {
		t.Fatalf("mkdir package.json dir: %v", err)
	}

	got, err := FindNearestPackageJSON(child)
	if err != nil {
		t.Fatalf("FindNearestPackageJSON error: %v", err)
	}
	if got != root {
		t.Errorf("dir = %q, want %q", got, root)
	}
}

func TestFindNearestPackageJSONError(t *testing.T) {
	dir := t.TempDir()
	nested := filepath.Join(dir, "a", "b")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("mkdir nested: %v", err)
	}

	got, err := FindNearestPackageJSON(nested)
	if err == nil {
		t.Fatal("FindNearestPackageJSON error = nil, want error")
	}
	if got != "" {
		t.Errorf("dir = %q, want empty", got)
	}
	want := "no package.json found in " + nested + " or any parent directory"
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err.Error(), want)
	}
}

func TestListPackageDepsUnionsSectionsSortedUnique(t *testing.T) {
	root := t.TempDir()
	writePackageJSON(t, root, `{
		"dependencies": {"zod": "1", "react": "18"},
		"devDependencies": {"typescript": "5", "react": "18"},
		"optionalDependencies": {"fsevents": "2"},
		"peerDependencies": {"react": "18", "zod": "1"}
	}`)
	nested := filepath.Join(root, "nested")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("mkdir nested: %v", err)
	}

	deps, err := ListPackageDeps(nested)
	if err != nil {
		t.Fatalf("ListPackageDeps error: %v", err)
	}
	want := []string{"fsevents", "react", "typescript", "zod"}
	if !reflect.DeepEqual(deps, want) {
		t.Errorf("deps = %#v, want %#v", deps, want)
	}
}

func TestListPackageDepsNoPackageJSONReturnsEmpty(t *testing.T) {
	deps, err := ListPackageDeps(t.TempDir())
	if err != nil {
		t.Fatalf("ListPackageDeps error: %v", err)
	}
	if deps == nil {
		t.Error("deps = nil, want empty slice")
	}
	if len(deps) != 0 {
		t.Errorf("deps = %#v, want empty", deps)
	}
}

func TestListPackageDepsInvalidJSONReturnsError(t *testing.T) {
	dir := t.TempDir()
	writePackageJSON(t, dir, `{broken`)

	deps, err := ListPackageDeps(dir)
	if err == nil {
		t.Fatal("ListPackageDeps error = nil, want error")
	}
	if !strings.Contains(err.Error(), "package.json") {
		t.Errorf("error = %q, want it to mention package.json", err)
	}
	if len(deps) != 0 {
		t.Errorf("deps = %#v, want empty", deps)
	}
}

func TestDetectPackageManager(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T) string
		want  PackageManager
	}{
		{
			name: "bun.lock in package dir",
			setup: func(t *testing.T) string {
				dir := t.TempDir()
				writePackageJSON(t, dir, `{}`)
				writeTestFile(t, filepath.Join(dir, "bun.lock"), "", 0o644)
				return dir
			},
			want: PackageManagerBun,
		},
		{
			name: "bun.lockb in package dir",
			setup: func(t *testing.T) string {
				dir := t.TempDir()
				writePackageJSON(t, dir, `{}`)
				writeTestFile(t, filepath.Join(dir, "bun.lockb"), "", 0o644)
				return dir
			},
			want: PackageManagerBun,
		},
		{
			name: "bun lockfile in ancestor",
			setup: func(t *testing.T) string {
				root := t.TempDir()
				writeTestFile(t, filepath.Join(root, "bun.lock"), "", 0o644)
				dir := filepath.Join(root, "packages", "app")
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatalf("mkdir app: %v", err)
				}
				writePackageJSON(t, dir, `{}`)
				return dir
			},
			want: PackageManagerBun,
		},
		{
			name: "packageManager bun",
			setup: func(t *testing.T) string {
				dir := t.TempDir()
				writePackageJSON(t, dir, `{"packageManager":"bun@1.4.5"}`)
				return dir
			},
			want: PackageManagerBun,
		},
		{
			name: "packageManager npm",
			setup: func(t *testing.T) string {
				dir := t.TempDir()
				writePackageJSON(t, dir, `{"packageManager":"npm@10.0.0"}`)
				return dir
			},
			want: PackageManagerNPM,
		},
		{
			name: "no lock or field defaults to npm",
			setup: func(t *testing.T) string {
				dir := t.TempDir()
				writePackageJSON(t, dir, `{}`)
				return dir
			},
			want: PackageManagerNPM,
		},
		{
			name: "bun.lock directory is not a file",
			setup: func(t *testing.T) string {
				dir := t.TempDir()
				writePackageJSON(t, dir, `{}`)
				if err := os.MkdirAll(filepath.Join(dir, "bun.lock"), 0o755); err != nil {
					t.Fatalf("mkdir bun.lock: %v", err)
				}
				return dir
			},
			want: PackageManagerNPM,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := tt.setup(t)
			if got := DetectPackageManager(dir); got != tt.want {
				t.Errorf("DetectPackageManager(%q) = %q, want %q", dir, got, tt.want)
			}
		})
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
