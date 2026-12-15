package runner

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type SourceKind string

const (
	SourceTaskfile    SourceKind = "Taskfile"
	SourceJustfile    SourceKind = "justfile"
	SourcePackageJSON SourceKind = "package.json"
	SourceGradle      SourceKind = "Gradle"
)

type Manifest struct {
	Dir                                                 string
	HasTaskfile, HasJustfile, HasPackageJSON, HasGradle bool
}

var ErrNoManifest = errors.New("no Taskfile, justfile, package.json, or ./gradlew found")

var taskfileNames = []string{
	"Taskfile.yml",
	"Taskfile.yaml",
	"Taskfile.dist.yml",
	"Taskfile.dist.yaml",
	"taskfile.yml",
	"taskfile.yaml",
	"taskfile.dist.yml",
	"taskfile.dist.yaml",
}

var justfileNames = []string{
	"justfile",
	"Justfile",
	".justfile",
	".Justfile",
	"JUSTFILE",
}

func manifestFileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func anyManifestFileExists(dir string, names []string) bool {
	for _, name := range names {
		if manifestFileExists(filepath.Join(dir, name)) {
			return true
		}
	}
	return false
}

func FindResolutionDir(start string) (Manifest, error) {
	abs, err := filepath.Abs(start)
	if err != nil {
		return Manifest{}, err
	}
	dir := filepath.Clean(abs)
	for {
		m := Manifest{
			Dir:            dir,
			HasTaskfile:    anyManifestFileExists(dir, taskfileNames),
			HasJustfile:    anyManifestFileExists(dir, justfileNames),
			HasPackageJSON: manifestFileExists(filepath.Join(dir, "package.json")),
			HasGradle:      manifestFileExists(filepath.Join(dir, "gradlew")),
		}
		if m.HasTaskfile || m.HasJustfile || m.HasPackageJSON || m.HasGradle {
			return m, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return Manifest{}, fmt.Errorf("%w in %s or any parent directory", ErrNoManifest, start)
}
