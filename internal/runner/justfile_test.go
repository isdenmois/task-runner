package runner

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestListJustfileTasksIncludesPublicRecipesAndAliases(t *testing.T) {
	binDir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "just.log")
	writeFakeBinary(t, binDir, "just", `printf 'ARGS:%s\n' "$*" > "$FAKE_LOG"
printf 'CWD:%s\n' "$(pwd)" >> "$FAKE_LOG"
printf '%s\n' '{"recipes":{"build":{"name":"build","doc":"Build it","private":false},"test":{"name":"test","doc":null,"private":false},"secret":{"name":"secret","doc":"Hidden","private":true},"empty":{"name":"empty","doc":"","private":false}},"aliases":{"b":{"name":"b","target":"build"},"t":{"name":"t","target":"test"},"s":{"name":"s","target":"secret"},"ghost":{"name":"ghost","target":"missing"}}}'
`)
	ctxDir := t.TempDir()
	manifestDir := t.TempDir()
	ctx := RunContext{Dir: ctxDir, Env: fakeEnv(binDir, "FAKE_LOG="+logPath)}

	tasks, err := listJustfileTasks(ctx, manifestDir)
	if err != nil {
		t.Fatalf("listJustfileTasks error: %v", err)
	}
	want := []Task{
		{Name: "b", Description: "alias for build", Source: SourceJustfile},
		{Name: "build", Description: "Build it", Source: SourceJustfile},
		{Name: "empty", Description: "", Source: SourceJustfile},
		{Name: "t", Description: "alias for test", Source: SourceJustfile},
		{Name: "test", Description: "", Source: SourceJustfile},
	}
	if !reflect.DeepEqual(tasks, want) {
		t.Errorf("tasks = %#v, want %#v", tasks, want)
	}

	log := readLogLines(t, logPath)
	if len(log) != 2 {
		t.Fatalf("log lines = %#v, want 2 lines", log)
	}
	if log[0] != "ARGS:--dump --dump-format json" {
		t.Errorf("logged args = %q, want %q", log[0], "ARGS:--dump --dump-format json")
	}
	if log[1] != "CWD:"+manifestDir {
		t.Errorf("logged cwd = %q, want %q", log[1], "CWD:"+manifestDir)
	}
}

func TestListJustfileTasksNonzeroExitIncludesStderr(t *testing.T) {
	binDir := t.TempDir()
	writeFakeBinary(t, binDir, "just", "printf '%s\\n' '  just: parse error  ' >&2\nexit 1\n")
	dir := t.TempDir()
	ctx := RunContext{Dir: dir, Env: fakeEnv(binDir)}

	tasks, err := listJustfileTasks(ctx, dir)
	if err == nil {
		t.Fatal("listJustfileTasks error = nil, want nonzero exit error")
	}
	if tasks != nil {
		t.Errorf("tasks = %#v, want nil", tasks)
	}
	msg := err.Error()
	if !strings.Contains(msg, "just: parse error") {
		t.Errorf("error = %q, want it to include trimmed stderr", msg)
	}
	if strings.Contains(msg, "  just: parse error  ") {
		t.Errorf("error = %q, want stderr trimmed", msg)
	}
	var notFound *ExecNotFoundError
	if errors.As(err, &notFound) {
		t.Errorf("error = %v, must not be ExecNotFoundError", err)
	}
}

func TestListJustfileTasksMissingCLI(t *testing.T) {
	dir := t.TempDir()
	ctx := RunContext{Dir: dir, Env: fakeEnv(t.TempDir())}

	_, err := listJustfileTasks(ctx, dir)
	if err == nil {
		t.Fatal("listJustfileTasks error = nil, want missing CLI error")
	}
	var notFound *ExecNotFoundError
	if !errors.As(err, &notFound) {
		t.Errorf("error = %T %v, want wrapped *ExecNotFoundError", err, err)
	}
	msg := err.Error()
	for _, want := range []string{"justfile found in", dir, `"just" CLI is not installed`} {
		if !strings.Contains(msg, want) {
			t.Errorf("error = %q, want it to contain %q", msg, want)
		}
	}
}
