package runner

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type PackageManager string

const (
	PackageManagerBun PackageManager = "bun"
	PackageManagerNPM PackageManager = "npm"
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

func regularFileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func FindNearestPackageJSON(start string) (string, error) {
	abs, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	dir := filepath.Clean(abs)
	for {
		if regularFileExists(filepath.Join(dir, "package.json")) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", fmt.Errorf("no package.json found in %s or any parent directory", start)
}

func ListPackageDeps(start string) ([]string, error) {
	dir, err := FindNearestPackageJSON(start)
	if err != nil {
		return []string{}, nil
	}
	pkg, err := readPackageJSON(filepath.Join(dir, "package.json"))
	if err != nil {
		return nil, err
	}
	sections := []map[string]string{
		pkg.Dependencies,
		pkg.DevDependencies,
		pkg.OptionalDependencies,
		pkg.PeerDependencies,
	}
	seen := make(map[string]struct{})
	deps := make([]string, 0)
	for _, section := range sections {
		for name := range section {
			if _, ok := seen[name]; ok {
				continue
			}
			seen[name] = struct{}{}
			deps = append(deps, name)
		}
	}
	sort.Strings(deps)
	return deps, nil
}

func DetectPackageManager(packageDir string) PackageManager {
	pkg, _ := readPackageJSON(filepath.Join(packageDir, "package.json"))
	return detectPackageManager(packageDir, pkg)
}

func detectPackageManager(packageDir string, pkg packageJSON) PackageManager {
	dir := packageDir
	if abs, err := filepath.Abs(dir); err == nil {
		dir = filepath.Clean(abs)
	}
	for {
		if regularFileExists(filepath.Join(dir, "bun.lock")) || regularFileExists(filepath.Join(dir, "bun.lockb")) {
			return PackageManagerBun
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	if strings.HasPrefix(pkg.PackageManager, "bun") {
		return PackageManagerBun
	}
	return PackageManagerNPM
}

func listPackageJSONTasks(dir string) ([]Task, error) {
	pkg, err := readPackageJSON(filepath.Join(dir, "package.json"))
	if err != nil {
		return nil, err
	}
	tasks := make([]Task, 0, len(pkg.Scripts))
	for name, body := range pkg.Scripts {
		tasks = append(tasks, Task{Name: name, Source: SourcePackageJSON, Preview: commandPreview(body)})
	}
	sort.SliceStable(tasks, func(i, j int) bool {
		return tasks[i].Name < tasks[j].Name
	})
	return tasks, nil
}

// commandPreview renders a script body as a single-line completion
// preview: the same rewrite execution performs, with every run of
// whitespace collapsed so the result fits one name<TAB>description
// line for fish.
func commandPreview(body string) string {
	return strings.Join(strings.Fields(RewriteScriptBody(body)), " ")
}
