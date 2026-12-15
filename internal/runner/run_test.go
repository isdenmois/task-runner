package runner

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExecuteTaskTaskfileForwardsArgsAndCwd(t *testing.T) {
	tests := []struct {
		name string
		task Task
		args []string
		want string
		exit int
	}{
		{
			name: "with args",
			task: Task{Name: "test", Source: SourceTaskfile},
			args: []string{"a", "b"},
			want: "test -- a b",
			exit: 7,
		},
		{
			name: "without args",
			task: Task{Name: "build", Source: SourceTaskfile},
			want: "build",
			exit: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			binDir := t.TempDir()
			logPath := filepath.Join(t.TempDir(), "task.log")
			writeFakeBinary(t, binDir, "task", `printf 'ARGS:%s\n' "$*" > "$FAKE_LOG"
printf 'CWD:%s\n' "$(pwd)" >> "$FAKE_LOG"
exit "$FAKE_EXIT"
`)
			dir := t.TempDir()
			ctx := RunContext{
				Dir: dir,
				Env: fakeEnv(binDir,
					"FAKE_LOG="+logPath,
					fmt.Sprintf("FAKE_EXIT=%d", tt.exit),
				),
			}

			exitCode, err := ExecuteTask(ctx, tt.task, tt.args)
			if err != nil {
				t.Fatalf("ExecuteTask error: %v", err)
			}
			if exitCode != tt.exit {
				t.Errorf("exitCode = %d, want %d", exitCode, tt.exit)
			}
			log := readLogLines(t, logPath)
			if len(log) != 2 {
				t.Fatalf("log lines = %#v, want 2 lines", log)
			}
			if log[0] != "ARGS:"+tt.want {
				t.Errorf("logged args = %q, want %q", log[0], "ARGS:"+tt.want)
			}
			if log[1] != "CWD:"+dir {
				t.Errorf("logged cwd = %q, want %q", log[1], "CWD:"+dir)
			}
		})
	}
}

func TestExecuteTaskJustfileForwardsArgsAndCwd(t *testing.T) {
	binDir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "just.log")
	writeFakeBinary(t, binDir, "just", `printf 'ARGS:%s\n' "$*" > "$FAKE_LOG"
printf 'CWD:%s\n' "$(pwd)" >> "$FAKE_LOG"
exit 3
`)
	dir := t.TempDir()
	ctx := RunContext{Dir: dir, Env: fakeEnv(binDir, "FAKE_LOG="+logPath)}

	exitCode, err := ExecuteTask(ctx, Task{Name: "test", Source: SourceJustfile}, []string{"a", "b"})
	if err != nil {
		t.Fatalf("ExecuteTask error: %v", err)
	}
	if exitCode != 3 {
		t.Errorf("exitCode = %d, want 3", exitCode)
	}
	log := readLogLines(t, logPath)
	if len(log) != 2 {
		t.Fatalf("log lines = %#v, want 2 lines", log)
	}
	if log[0] != "ARGS:test a b" {
		t.Errorf("logged args = %q, want %q", log[0], "ARGS:test a b")
	}
	if log[1] != "CWD:"+dir {
		t.Errorf("logged cwd = %q, want %q", log[1], "CWD:"+dir)
	}
}

func TestExecuteTaskGradleExecutableForwardsArgsAndCwd(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "gradle.log")
	gradlewPath := filepath.Join(dir, "gradlew")
	body := `#!/bin/sh
printf 'ARGS:%s\n' "$*" > "$FAKE_LOG"
printf 'CWD:%s\n' "$(pwd)" >> "$FAKE_LOG"
exit 5
`
	if err := os.WriteFile(gradlewPath, []byte(body), 0o755); err != nil {
		t.Fatalf("write gradlew: %v", err)
	}
	ctx := RunContext{
		Dir: dir,
		Env: []string{"PATH=/usr/bin:/bin", "FAKE_LOG=" + logPath},
	}

	exitCode, err := ExecuteTask(ctx, Task{Name: "test", Source: SourceGradle}, []string{"a", "b"})
	if err != nil {
		t.Fatalf("ExecuteTask error: %v", err)
	}
	if exitCode != 5 {
		t.Errorf("exitCode = %d, want 5", exitCode)
	}
	log := readLogLines(t, logPath)
	if len(log) != 2 {
		t.Fatalf("log lines = %#v, want 2 lines", log)
	}
	if log[0] != "ARGS:test a b" {
		t.Errorf("logged args = %q, want %q", log[0], "ARGS:test a b")
	}
	if log[1] != "CWD:"+dir {
		t.Errorf("logged cwd = %q, want %q", log[1], "CWD:"+dir)
	}
}

func TestExecuteTaskGradleNonExecutableFallsBackToSh(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gradlew"), []byte("#!/bin/sh\nexit 0\n"), 0o644); err != nil {
		t.Fatalf("write gradlew: %v", err)
	}
	binDir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "sh.log")
	writeFakeBinary(t, binDir, "sh", `printf 'ARGS:%s\n' "$*" > "$FAKE_LOG"
printf 'CWD:%s\n' "$(pwd)" >> "$FAKE_LOG"
exit 6
`)
	ctx := RunContext{Dir: dir, Env: fakeEnv(binDir, "FAKE_LOG="+logPath)}

	exitCode, err := ExecuteTask(ctx, Task{Name: "test", Source: SourceGradle}, []string{"a", "b"})
	if err != nil {
		t.Fatalf("ExecuteTask error: %v", err)
	}
	if exitCode != 6 {
		t.Errorf("exitCode = %d, want 6", exitCode)
	}
	log := readLogLines(t, logPath)
	if len(log) != 2 {
		t.Fatalf("log lines = %#v, want 2 lines", log)
	}
	if log[0] != "ARGS:./gradlew test a b" {
		t.Errorf("logged args = %q, want %q", log[0], "ARGS:./gradlew test a b")
	}
	if log[1] != "CWD:"+dir {
		t.Errorf("logged cwd = %q, want %q", log[1], "CWD:"+dir)
	}
}

func TestExecuteTaskMissingGradlew(t *testing.T) {
	dir := t.TempDir()
	ctx := RunContext{Dir: dir, Env: fakeEnv(t.TempDir())}

	exitCode, err := ExecuteTask(ctx, Task{Name: "test", Source: SourceGradle}, nil)
	if err == nil {
		t.Fatal("ExecuteTask error = nil, want missing gradlew error")
	}
	if exitCode != 0 {
		t.Errorf("exitCode = %d, want 0", exitCode)
	}
	msg := err.Error()
	for _, want := range []string{"gradlew", dir} {
		if !strings.Contains(msg, want) {
			t.Errorf("error = %q, want it to contain %q", msg, want)
		}
	}
}

func TestExecuteTaskMissingCLIErrors(t *testing.T) {
	tests := []struct {
		name    string
		source  SourceKind
		cli     string
		msgPart string
	}{
		{name: "taskfile", source: SourceTaskfile, cli: "task", msgPart: "Taskfile found in"},
		{name: "justfile", source: SourceJustfile, cli: "just", msgPart: "justfile found in"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			ctx := RunContext{Dir: dir, Env: fakeEnv(t.TempDir())}

			exitCode, err := ExecuteTask(ctx, Task{Name: "test", Source: tt.source}, nil)
			if err == nil {
				t.Fatal("ExecuteTask error = nil, want missing CLI error")
			}
			if exitCode != 0 {
				t.Errorf("exitCode = %d, want 0", exitCode)
			}
			var notFound *ExecNotFoundError
			if !errors.As(err, &notFound) {
				t.Errorf("error = %T %v, want wrapped *ExecNotFoundError", err, err)
			}
			msg := err.Error()
			for _, want := range []string{tt.msgPart, dir, fmt.Sprintf("%q CLI is not installed", tt.cli)} {
				if !strings.Contains(msg, want) {
					t.Errorf("error = %q, want it to contain %q", msg, want)
				}
			}
		})
	}
}

func TestExecuteTaskPackageJSONMissingScript(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"scripts":{"build":"echo hi"}}`), 0o644); err != nil {
		t.Fatalf("write package.json: %v", err)
	}
	ctx := RunContext{Dir: dir, Env: fakeEnv(t.TempDir())}

	exitCode, err := ExecuteTask(ctx, Task{Name: "test", Source: SourcePackageJSON}, nil)
	if err == nil {
		t.Fatal("ExecuteTask error = nil, want missing script error")
	}
	if exitCode != 0 {
		t.Errorf("exitCode = %d, want 0", exitCode)
	}
	msg := err.Error()
	for _, want := range []string{`"test"`, "not found", "package.json"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error = %q, want it to contain %q", msg, want)
		}
	}
}
