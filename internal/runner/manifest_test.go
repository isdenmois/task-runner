package runner

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeManifestFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestFindResolutionDirNearestAncestorWins(t *testing.T) {
	root := t.TempDir()
	writeManifestFile(t, filepath.Join(root, "Taskfile.yml"))
	project := filepath.Join(root, "project")
	writeManifestFile(t, filepath.Join(project, "package.json"))
	nested := filepath.Join(project, "a", "b")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("mkdir nested: %v", err)
	}

	m, err := FindResolutionDir(nested)
	if err != nil {
		t.Fatalf("FindResolutionDir(%q) error: %v", nested, err)
	}
	if m.Dir != project {
		t.Errorf("Dir = %q, want %q", m.Dir, project)
	}
	if m.HasTaskfile {
		t.Error("HasTaskfile = true, want false (parent manifest must not be considered)")
	}
	if !m.HasPackageJSON {
		t.Error("HasPackageJSON = false, want true")
	}
	if m.HasJustfile || m.HasGradle {
		t.Errorf("unexpected sources: %+v", m)
	}
}

func TestFindResolutionDirRecognizesTaskfileVariants(t *testing.T) {
	variants := []string{
		"Taskfile.yml",
		"Taskfile.yaml",
		"Taskfile.dist.yml",
		"Taskfile.dist.yaml",
		"taskfile.yml",
		"taskfile.yaml",
		"taskfile.dist.yml",
		"taskfile.dist.yaml",
	}
	for _, name := range variants {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeManifestFile(t, filepath.Join(dir, name))

			m, err := FindResolutionDir(dir)
			if err != nil {
				t.Fatalf("FindResolutionDir: %v", err)
			}
			if m.Dir != dir {
				t.Errorf("Dir = %q, want %q", m.Dir, dir)
			}
			if !m.HasTaskfile {
				t.Error("HasTaskfile = false, want true")
			}
		})
	}
}

func TestFindResolutionDirRecognizesJustfileVariants(t *testing.T) {
	variants := []string{
		"justfile",
		"Justfile",
		".justfile",
		".Justfile",
		"JUSTFILE",
	}
	for _, name := range variants {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeManifestFile(t, filepath.Join(dir, name))

			m, err := FindResolutionDir(dir)
			if err != nil {
				t.Fatalf("FindResolutionDir: %v", err)
			}
			if m.Dir != dir {
				t.Errorf("Dir = %q, want %q", m.Dir, dir)
			}
			if !m.HasJustfile {
				t.Error("HasJustfile = false, want true")
			}
		})
	}
}

func TestFindResolutionDirRecognizesScriptlessPackageJSON(t *testing.T) {
	dir := t.TempDir()
	writeManifestFile(t, filepath.Join(dir, "package.json"))

	m, err := FindResolutionDir(dir)
	if err != nil {
		t.Fatalf("FindResolutionDir: %v", err)
	}
	if !m.HasPackageJSON {
		t.Error("HasPackageJSON = false, want true")
	}
}

func TestFindResolutionDirRecognizesGradlew(t *testing.T) {
	dir := t.TempDir()
	writeManifestFile(t, filepath.Join(dir, "gradlew"))

	m, err := FindResolutionDir(dir)
	if err != nil {
		t.Fatalf("FindResolutionDir: %v", err)
	}
	if !m.HasGradle {
		t.Error("HasGradle = false, want true")
	}
}

func TestFindResolutionDirReportsAllSourcesInDirectory(t *testing.T) {
	dir := t.TempDir()
	writeManifestFile(t, filepath.Join(dir, "Taskfile.yaml"))
	writeManifestFile(t, filepath.Join(dir, "Justfile"))
	writeManifestFile(t, filepath.Join(dir, "package.json"))
	writeManifestFile(t, filepath.Join(dir, "gradlew"))

	m, err := FindResolutionDir(dir)
	if err != nil {
		t.Fatalf("FindResolutionDir: %v", err)
	}
	want := Manifest{Dir: dir, HasTaskfile: true, HasJustfile: true, HasPackageJSON: true, HasGradle: true}
	if m != want {
		t.Errorf("Manifest = %+v, want %+v", m, want)
	}
}

func TestFindResolutionDirNoManifest(t *testing.T) {
	dir := t.TempDir()

	_, err := FindResolutionDir(dir)
	if err == nil {
		t.Fatal("FindResolutionDir: got nil error, want ErrNoManifest")
	}
	if !errors.Is(err, ErrNoManifest) {
		t.Errorf("error = %v, want errors.Is(err, ErrNoManifest)", err)
	}
	if !strings.Contains(err.Error(), dir) || !strings.Contains(err.Error(), "or any parent directory") {
		t.Errorf("error = %q, want it to mention %q and parent directory", err, dir)
	}
}

func TestFindResolutionDirIgnoresDirectoryNamedPackageJSON(t *testing.T) {
	dir := t.TempDir()
	writeManifestFile(t, filepath.Join(dir, "Taskfile.yml"))
	if err := os.Mkdir(filepath.Join(dir, "package.json"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	m, err := FindResolutionDir(dir)
	if err != nil {
		t.Fatalf("FindResolutionDir: %v", err)
	}
	if m.HasPackageJSON {
		t.Error("HasPackageJSON = true, want false (a directory named package.json is not a manifest file)")
	}
	if !m.HasTaskfile {
		t.Error("HasTaskfile = false, want true")
	}
}
