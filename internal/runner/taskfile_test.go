package runner

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func readLogLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read log %s: %v", path, err)
	}
	return strings.Split(strings.TrimRight(string(data), "\n"), "\n")
}

func TestListTaskfileTasksIncludesAliasesAndDescriptions(t *testing.T) {
	binDir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "task.log")
	writeFakeBinary(t, binDir, "task", `printf 'ARGS:%s\n' "$*" > "$FAKE_LOG"
printf 'CWD:%s\n' "$(pwd)" >> "$FAKE_LOG"
printf '%s\n' '{"tasks":[{"name":"build","desc":"Build project","aliases":["b"]},{"name":"test","desc":"Run tests","aliases":[]},{"name":"lint","desc":"","aliases":["l","check"]}]}'
`)
	ctxDir := t.TempDir()
	manifestDir := t.TempDir()
	ctx := RunContext{Dir: ctxDir, Env: fakeEnv(binDir, "FAKE_LOG="+logPath)}

	tasks, err := listTaskfileTasks(ctx, manifestDir)
	if err != nil {
		t.Fatalf("listTaskfileTasks error: %v", err)
	}
	want := []Task{
		{Name: "b", Description: "alias for build", Source: SourceTaskfile},
		{Name: "build", Description: "Build project", Source: SourceTaskfile},
		{Name: "check", Description: "alias for lint", Source: SourceTaskfile},
		{Name: "l", Description: "alias for lint", Source: SourceTaskfile},
		{Name: "lint", Description: "", Source: SourceTaskfile},
		{Name: "test", Description: "Run tests", Source: SourceTaskfile},
	}
	if !reflect.DeepEqual(tasks, want) {
		t.Errorf("tasks = %#v, want %#v", tasks, want)
	}

	log := readLogLines(t, logPath)
	if len(log) != 2 {
		t.Fatalf("log lines = %#v, want 2 lines", log)
	}
	if log[0] != "ARGS:--list-all --json" {
		t.Errorf("logged args = %q, want %q", log[0], "ARGS:--list-all --json")
	}
	if log[1] != "CWD:"+manifestDir {
		t.Errorf("logged cwd = %q, want %q", log[1], "CWD:"+manifestDir)
	}
}

func TestListTaskfileTasksNonzeroExitIncludesStderr(t *testing.T) {
	binDir := t.TempDir()
	writeFakeBinary(t, binDir, "task", "echo '  task: cannot parse Taskfile  ' >&2\nexit 2\n")
	dir := t.TempDir()
	ctx := RunContext{Dir: dir, Env: fakeEnv(binDir)}

	tasks, err := listTaskfileTasks(ctx, dir)
	if err == nil {
		t.Fatal("listTaskfileTasks error = nil, want nonzero exit error")
	}
	if tasks != nil {
		t.Errorf("tasks = %#v, want nil", tasks)
	}
	msg := err.Error()
	if !strings.Contains(msg, "task: cannot parse Taskfile") {
		t.Errorf("error = %q, want it to include trimmed stderr", msg)
	}
	if strings.Contains(msg, "  task: cannot parse Taskfile  ") {
		t.Errorf("error = %q, want stderr trimmed", msg)
	}
	var notFound *ExecNotFoundError
	if errors.As(err, &notFound) {
		t.Errorf("error = %v, must not be ExecNotFoundError", err)
	}
}

func TestListTaskfileTasksMissingCLI(t *testing.T) {
	dir := t.TempDir()
	ctx := RunContext{Dir: dir, Env: fakeEnv(t.TempDir())}

	_, err := listTaskfileTasks(ctx, dir)
	if err == nil {
		t.Fatal("listTaskfileTasks error = nil, want missing CLI error")
	}
	var notFound *ExecNotFoundError
	if !errors.As(err, &notFound) {
		t.Errorf("error = %T %v, want wrapped *ExecNotFoundError", err, err)
	}
	msg := err.Error()
	for _, want := range []string{"Taskfile found in", dir, `"task" CLI is not installed`} {
		if !strings.Contains(msg, want) {
			t.Errorf("error = %q, want it to contain %q", msg, want)
		}
	}
}
