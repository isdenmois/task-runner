package runner

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestTaskNotFoundErrorMessage(t *testing.T) {
	tests := []struct {
		name string
		err  TaskNotFoundError
		want string
	}{
		{
			name: "with available tasks",
			err:  TaskNotFoundError{Name: "deploy", Available: []string{"build", "test"}},
			want: `task "deploy" not found; available tasks: build, test`,
		},
		{
			name: "without available tasks",
			err:  TaskNotFoundError{Name: "deploy"},
			want: `task "deploy" not found; no tasks available`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.err.Error(); got != tt.want {
				t.Errorf("Error() = %q, want %q", got, tt.want)
			}
		})
	}
}

func installFakeTaskList(t *testing.T, binDir, output string) {
	t.Helper()
	writeFakeBinary(t, binDir, "task", "printf '%s\\n' '"+output+"'\n")
}

func installFakeJustList(t *testing.T, binDir, output string) {
	t.Helper()
	writeFakeBinary(t, binDir, "just", "printf '%s\\n' '"+output+"'\n")
}

func allSourceFixture(t *testing.T) (RunContext, Manifest) {
	t.Helper()
	binDir := t.TempDir()
	installFakeTaskList(t, binDir, `{"tasks":[{"name":"build","desc":"task build","aliases":[]},{"name":"clean","desc":"task clean","aliases":[]}]}`)
	installFakeJustList(t, binDir, `{"recipes":{"build":{"name":"build","doc":"just build","private":false},"test":{"name":"test","doc":"just test","private":false}},"aliases":{}}`)
	dir := t.TempDir()
	writeManifestFile(t, filepath.Join(dir, "Taskfile.yml"))
	writeManifestFile(t, filepath.Join(dir, "justfile"))
	writePackageJSON(t, dir, `{"scripts":{"build":"pkg build","lint":"pkg lint","test":"pkg test"}}`)
	ctx := RunContext{Dir: t.TempDir(), Env: fakeEnv(binDir)}
	m := Manifest{Dir: dir, HasTaskfile: true, HasJustfile: true, HasPackageJSON: true}
	return ctx, m
}

func TestListWinningTasksDeduplicatesShadowsAndSorts(t *testing.T) {
	ctx, m := allSourceFixture(t)

	tasks, err := ListWinningTasks(ctx, m)
	if err != nil {
		t.Fatalf("ListWinningTasks error: %v", err)
	}
	want := []Task{
		{Name: "build", Description: "task build", Source: SourceTaskfile},
		{Name: "clean", Description: "task clean", Source: SourceTaskfile},
		{Name: "lint", Source: SourcePackageJSON, Preview: "pkg lint"},
		{Name: "test", Description: "just test", Source: SourceJustfile},
	}
	if !reflect.DeepEqual(tasks, want) {
		t.Errorf("tasks = %#v, want %#v", tasks, want)
	}
}

func TestResolveTaskPrioritizesAndFallsBackPerTask(t *testing.T) {
	ctx, m := allSourceFixture(t)

	tests := []struct {
		name string
		want Task
	}{
		{"build", Task{Name: "build", Description: "task build", Source: SourceTaskfile}},
		{"clean", Task{Name: "clean", Description: "task clean", Source: SourceTaskfile}},
		{"test", Task{Name: "test", Description: "just test", Source: SourceJustfile}},
		{"lint", Task{Name: "lint", Source: SourcePackageJSON, Preview: "pkg lint"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveTask(ctx, m, tt.name)
			if err != nil {
				t.Fatalf("ResolveTask(%q) error: %v", tt.name, err)
			}
			if got != tt.want {
				t.Errorf("ResolveTask(%q) = %#v, want %#v", tt.name, got, tt.want)
			}
		})
	}
}

func TestResolveTaskNotFoundListsSortedUniqueAvailable(t *testing.T) {
	ctx, m := allSourceFixture(t)

	_, err := ResolveTaskWithoutGradle(ctx, m, "deploy")
	if err == nil {
		t.Fatal("ResolveTaskWithoutGradle error = nil, want TaskNotFoundError")
	}
	var notFound *TaskNotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("error = %T %v, want *TaskNotFoundError", err, err)
	}
	wantErr := `task "deploy" not found; available tasks: build, clean, lint, test`
	if err.Error() != wantErr {
		t.Errorf("error = %q, want %q", err.Error(), wantErr)
	}
	wantAvailable := []string{"build", "clean", "lint", "test"}
	if !reflect.DeepEqual(notFound.Available, wantAvailable) {
		t.Errorf("Available = %#v, want %#v", notFound.Available, wantAvailable)
	}
}

func TestResolveTaskWithoutGradleNoTasksAvailable(t *testing.T) {
	dir := t.TempDir()
	writePackageJSON(t, dir, `{}`)
	ctx := RunContext{Dir: dir, Env: fakeEnv(t.TempDir())}
	m := Manifest{Dir: dir, HasPackageJSON: true}

	_, err := ResolveTaskWithoutGradle(ctx, m, "build")
	if err == nil {
		t.Fatal("ResolveTaskWithoutGradle error = nil, want TaskNotFoundError")
	}
	var notFound *TaskNotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("error = %T %v, want *TaskNotFoundError", err, err)
	}
	if len(notFound.Available) != 0 {
		t.Errorf("Available = %#v, want empty", notFound.Available)
	}
	wantErr := `task "build" not found; no tasks available`
	if err.Error() != wantErr {
		t.Errorf("error = %q, want %q", err.Error(), wantErr)
	}
}

func TestResolveTaskPropagatesTaskfileMissingCLIEvenWithPackageTask(t *testing.T) {
	dir := t.TempDir()
	writeManifestFile(t, filepath.Join(dir, "Taskfile.yml"))
	writePackageJSON(t, dir, `{"scripts":{"build":"echo build"}}`)
	ctx := RunContext{Dir: dir, Env: fakeEnv(t.TempDir())}
	m := Manifest{Dir: dir, HasTaskfile: true, HasPackageJSON: true, HasGradle: true}

	_, err := ResolveTask(ctx, m, "build")
	if err == nil {
		t.Fatal("ResolveTask error = nil, want missing task CLI error")
	}
	var notFound *ExecNotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("error = %T %v, want wrapped *ExecNotFoundError", err, err)
	}
	if !strings.Contains(err.Error(), `"task" CLI is not installed`) {
		t.Errorf("error = %q, want missing task CLI message", err)
	}

	if _, err := ListWinningTasks(ctx, m); err == nil {
		t.Fatal("ListWinningTasks error = nil, want missing task CLI error")
	}
}

func TestListWinningTasksPropagatesJustfileError(t *testing.T) {
	binDir := t.TempDir()
	installFakeTaskList(t, binDir, `{"tasks":[]}`)
	writeFakeBinary(t, binDir, "just", "echo 'just: bad syntax' >&2\nexit 2\n")
	dir := t.TempDir()
	writeManifestFile(t, filepath.Join(dir, "Taskfile.yml"))
	writeManifestFile(t, filepath.Join(dir, "justfile"))
	writePackageJSON(t, dir, `{"scripts":{"build":"echo build"}}`)
	ctx := RunContext{Dir: dir, Env: fakeEnv(binDir)}
	m := Manifest{Dir: dir, HasTaskfile: true, HasJustfile: true, HasPackageJSON: true}

	if _, err := ListWinningTasks(ctx, m); err == nil {
		t.Fatal("ListWinningTasks error = nil, want justfile error")
	} else if !strings.Contains(err.Error(), "just: bad syntax") {
		t.Errorf("error = %q, want justfile stderr", err)
	}
}

func TestResolveTaskGradleFallbackOnlyAfterNonGradleMiss(t *testing.T) {
	dir := t.TempDir()
	writePackageJSON(t, dir, `{"scripts":{"build":"echo build"}}`)
	ctx := RunContext{Dir: dir, Env: fakeEnv(t.TempDir())}
	m := Manifest{Dir: dir, HasPackageJSON: true, HasGradle: true}

	got, err := ResolveTask(ctx, m, "build")
	if err != nil {
		t.Fatalf("ResolveTask(build) error: %v", err)
	}
	wantPackage := Task{Name: "build", Source: SourcePackageJSON, Preview: "echo build"}
	if got != wantPackage {
		t.Errorf("ResolveTask(build) = %#v, want %#v", got, wantPackage)
	}

	got, err = ResolveTask(ctx, m, "run")
	if err != nil {
		t.Fatalf("ResolveTask(run) error: %v", err)
	}
	wantGradle := Task{Name: "run", Source: SourceGradle}
	if got != wantGradle {
		t.Errorf("ResolveTask(run) = %#v, want %#v", got, wantGradle)
	}

	got, err = ResolveTaskWithoutGradle(ctx, m, "build")
	if err != nil {
		t.Fatalf("ResolveTaskWithoutGradle(build) error: %v", err)
	}
	if got != wantPackage {
		t.Errorf("ResolveTaskWithoutGradle(build) = %#v, want %#v", got, wantPackage)
	}

	_, err = ResolveTaskWithoutGradle(ctx, m, "run")
	if err == nil {
		t.Fatal("ResolveTaskWithoutGradle(run) error = nil, want TaskNotFoundError")
	}
	var notFound *TaskNotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("error = %T %v, want *TaskNotFoundError", err, err)
	}
	wantAvailable := []string{"build"}
	if !reflect.DeepEqual(notFound.Available, wantAvailable) {
		t.Errorf("Available = %#v, want %#v", notFound.Available, wantAvailable)
	}
}

func TestResolveTaskGradleOnlyManifest(t *testing.T) {
	dir := t.TempDir()
	ctx := RunContext{Dir: dir, Env: fakeEnv(t.TempDir())}
	m := Manifest{Dir: dir, HasGradle: true}

	got, err := ResolveTask(ctx, m, "anything")
	if err != nil {
		t.Fatalf("ResolveTask error: %v", err)
	}
	want := Task{Name: "anything", Source: SourceGradle}
	if got != want {
		t.Errorf("ResolveTask = %#v, want %#v", got, want)
	}

	_, err = ResolveTaskWithoutGradle(ctx, m, "anything")
	if err == nil {
		t.Fatal("ResolveTaskWithoutGradle error = nil, want TaskNotFoundError")
	}
	var notFound *TaskNotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("error = %T %v, want *TaskNotFoundError", err, err)
	}
	if err.Error() != `task "anything" not found; no tasks available` {
		t.Errorf("error = %q, want no tasks available message", err)
	}
}

func TestResolveTaskUsesManifestDirectoryPackageJSON(t *testing.T) {
	ctxDir := t.TempDir()
	writePackageJSON(t, ctxDir, `{"scripts":{"wrong":"echo wrong"}}`)
	manifestDir := t.TempDir()
	writePackageJSON(t, manifestDir, `{"scripts":{"right":"echo right"}}`)
	ctx := RunContext{Dir: ctxDir, Env: fakeEnv(t.TempDir())}
	m := Manifest{Dir: manifestDir, HasPackageJSON: true}

	tasks, err := ListWinningTasks(ctx, m)
	if err != nil {
		t.Fatalf("ListWinningTasks error: %v", err)
	}
	wantTasks := []Task{{Name: "right", Source: SourcePackageJSON, Preview: "echo right"}}
	if !reflect.DeepEqual(tasks, wantTasks) {
		t.Errorf("tasks = %#v, want %#v", tasks, wantTasks)
	}

	got, err := ResolveTask(ctx, m, "right")
	if err != nil {
		t.Fatalf("ResolveTask(right) error: %v", err)
	}
	if got != wantTasks[0] {
		t.Errorf("ResolveTask(right) = %#v, want %#v", got, wantTasks[0])
	}
	if _, err := ResolveTask(ctx, m, "wrong"); err == nil {
		t.Fatal("ResolveTask(wrong) error = nil, want TaskNotFoundError for ctx.Dir script")
	}
}
