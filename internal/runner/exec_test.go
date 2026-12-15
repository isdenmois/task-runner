package runner

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func writeFakeBinary(t *testing.T, dir, name, body string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

func fakeEnv(binDir string, extra ...string) []string {
	env := []string{"PATH=" + binDir}
	return append(env, extra...)
}

func TestLookPathEnvFindsExecutableFromEnvPATH(t *testing.T) {
	binDir := t.TempDir()
	want := writeFakeBinary(t, binDir, "fake-tool", "exit 0\n")

	got, err := lookPathEnv("fake-tool", []string{"PATH=" + binDir})
	if err != nil {
		t.Fatalf("lookPathEnv error: %v", err)
	}
	if got != want {
		t.Errorf("lookPathEnv = %q, want %q", got, want)
	}
}

func TestLookPathEnvDoesNotUseProcessPATH(t *testing.T) {
	processBin := t.TempDir()
	writeFakeBinary(t, processBin, "process-only-tool", "exit 0\n")
	t.Setenv("PATH", processBin)
	emptyBin := t.TempDir()

	_, err := lookPathEnv("process-only-tool", []string{"PATH=" + emptyBin})
	if err == nil {
		t.Fatal("lookPathEnv found executable from process PATH; want error")
	}
	var notFound *ExecNotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("error = %T %v, want *ExecNotFoundError", err, err)
	}
	if notFound.Name != "process-only-tool" {
		t.Errorf("Name = %q, want %q", notFound.Name, "process-only-tool")
	}
	wantMsg := `executable "process-only-tool" not found in PATH`
	if err.Error() != wantMsg {
		t.Errorf("error = %q, want %q", err.Error(), wantMsg)
	}
}

func TestLookPathEnvSkipsNonExecutableEntry(t *testing.T) {
	first := t.TempDir()
	if err := os.WriteFile(filepath.Join(first, "tool"), []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatalf("write non-executable tool: %v", err)
	}
	second := t.TempDir()
	want := writeFakeBinary(t, second, "tool", "exit 0\n")

	got, err := lookPathEnv("tool", []string{"PATH=" + first + string(os.PathListSeparator) + second})
	if err != nil {
		t.Fatalf("lookPathEnv error: %v", err)
	}
	if got != want {
		t.Errorf("lookPathEnv = %q, want %q", got, want)
	}
}

func TestLookPathEnvReturnsExplicitPathAsIs(t *testing.T) {
	got, err := lookPathEnv("./bin/tool", nil)
	if err != nil {
		t.Fatalf("lookPathEnv error: %v", err)
	}
	if got != "./bin/tool" {
		t.Errorf("lookPathEnv = %q, want %q", got, "./bin/tool")
	}
	if _, err := lookPathEnv("", nil); err == nil {
		t.Fatal("lookPathEnv(\"\") error = nil, want non-nil")
	}
}

func TestRunCapturedCapturesOutputCwdAndExitCode(t *testing.T) {
	binDir := t.TempDir()
	writeFakeBinary(t, binDir, "fake-cap", `echo out
pwd
echo "args:$*" >&2
exit 3
`)
	dir := t.TempDir()
	ctx := RunContext{Dir: dir, Env: fakeEnv(binDir)}

	stdout, stderr, exitCode, err := runCaptured(ctx, "fake-cap", "one", "two three")
	if err != nil {
		t.Fatalf("runCaptured error: %v", err)
	}
	if exitCode != 3 {
		t.Errorf("exitCode = %d, want 3", exitCode)
	}
	wantStdout := "out\n" + dir + "\n"
	if stdout != wantStdout {
		t.Errorf("stdout = %q, want %q", stdout, wantStdout)
	}
	if stderr != "args:one two three\n" {
		t.Errorf("stderr = %q, want %q", stderr, "args:one two three\n")
	}
}

func TestRunCapturedSuccessExitCodeZero(t *testing.T) {
	binDir := t.TempDir()
	writeFakeBinary(t, binDir, "fake-ok", "echo ok\nexit 0\n")
	ctx := RunContext{Dir: t.TempDir(), Env: fakeEnv(binDir)}

	stdout, stderr, exitCode, err := runCaptured(ctx, "fake-ok")
	if err != nil {
		t.Fatalf("runCaptured error: %v", err)
	}
	if exitCode != 0 {
		t.Errorf("exitCode = %d, want 0", exitCode)
	}
	if stdout != "ok\n" {
		t.Errorf("stdout = %q, want %q", stdout, "ok\n")
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
}

func TestRunCapturedMissingExecutable(t *testing.T) {
	ctx := RunContext{Dir: t.TempDir(), Env: []string{"PATH=" + t.TempDir()}}

	stdout, stderr, _, err := runCaptured(ctx, "definitely-missing-tool")
	if err == nil {
		t.Fatal("runCaptured error = nil, want *ExecNotFoundError")
	}
	var notFound *ExecNotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("error = %T %v, want *ExecNotFoundError", err, err)
	}
	if stdout != "" || stderr != "" {
		t.Errorf("stdout = %q, stderr = %q, want both empty", stdout, stderr)
	}
}

func TestRunCapturedSignalExitCode(t *testing.T) {
	ctx := RunContext{Dir: t.TempDir(), Env: []string{"PATH=/usr/bin:/bin"}}

	_, _, exitCode, err := runCaptured(ctx, "/bin/sh", "-c", "kill -TERM $$")
	if err != nil {
		t.Fatalf("runCaptured error: %v", err)
	}
	if exitCode != 128+15 {
		t.Errorf("exitCode = %d, want %d", exitCode, 128+15)
	}
}

func TestRunStreamingStreamsStdioInheritsDirEnvAndExitCode(t *testing.T) {
	binDir := t.TempDir()
	writeFakeBinary(t, binDir, "fake-stream", `read line
printf 'out:%s:%s\n' "$STREAM_VAR" "$line"
pwd
printf 'err:%s\n' "$*" >&2
exit 7
`)
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	ctx := RunContext{
		Dir:    dir,
		Env:    fakeEnv(binDir, "STREAM_VAR=hello"),
		Stdin:  strings.NewReader("from-stdin\n"),
		Stdout: &stdout,
		Stderr: &stderr,
	}

	exitCode, err := runStreaming(ctx, "fake-stream", "one", "two three")
	if err != nil {
		t.Fatalf("runStreaming error: %v", err)
	}
	if exitCode != 7 {
		t.Errorf("exitCode = %d, want 7", exitCode)
	}
	wantStdout := "out:hello:from-stdin\n" + dir + "\n"
	if stdout.String() != wantStdout {
		t.Errorf("stdout = %q, want %q", stdout.String(), wantStdout)
	}
	wantStderr := "err:one two three\n"
	if stderr.String() != wantStderr {
		t.Errorf("stderr = %q, want %q", stderr.String(), wantStderr)
	}
}

func TestRunStreamingMissingExecutable(t *testing.T) {
	ctx := RunContext{
		Dir:    t.TempDir(),
		Env:    fakeEnv(t.TempDir()),
		Stdout: &bytes.Buffer{},
		Stderr: &bytes.Buffer{},
	}

	exitCode, err := runStreaming(ctx, "definitely-missing-tool")
	if err == nil {
		t.Fatal("runStreaming error = nil, want *ExecNotFoundError")
	}
	var notFound *ExecNotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("error = %T %v, want *ExecNotFoundError", err, err)
	}
	if exitCode != 0 {
		t.Errorf("exitCode = %d, want 0", exitCode)
	}
}

func TestRunStreamingSignalExitCode(t *testing.T) {
	ctx := RunContext{
		Dir:    t.TempDir(),
		Env:    []string{"PATH=/usr/bin:/bin"},
		Stdout: &bytes.Buffer{},
		Stderr: &bytes.Buffer{},
	}

	exitCode, err := runStreaming(ctx, "/bin/sh", "-c", "kill -TERM $$")
	if err != nil {
		t.Fatalf("runStreaming error: %v", err)
	}
	if exitCode != 128+15 {
		t.Errorf("exitCode = %d, want %d", exitCode, 128+15)
	}
}

func TestRunStreamingForwardsTERMToProcessGroup(t *testing.T) {
	binDir := t.TempDir()
	pidPath := filepath.Join(t.TempDir(), "child.pid")
	writeFakeBinary(t, binDir, "fake-sleep", `printf '%s\n' "$$" > "$PID_FILE"
sleep 30
`)
	ctx := RunContext{
		Dir:    t.TempDir(),
		Env:    []string{"PATH=" + binDir + ":/usr/bin:/bin", "PID_FILE=" + pidPath},
		Stdout: &bytes.Buffer{},
		Stderr: &bytes.Buffer{},
	}

	type result struct {
		exitCode int
		err      error
	}
	done := make(chan result, 1)
	go func() {
		exitCode, err := runStreaming(ctx, "fake-sleep")
		done <- result{exitCode: exitCode, err: err}
	}()

	var pid int
	deadline := time.Now().Add(3 * time.Second)
	for {
		data, err := os.ReadFile(pidPath)
		if err == nil && strings.TrimSpace(string(data)) != "" {
			pid, err = strconv.Atoi(strings.TrimSpace(string(data)))
			if err != nil {
				t.Fatalf("parse child pid %q: %v", data, err)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for child pid file")
		}
		time.Sleep(10 * time.Millisecond)
	}
	defer func() { _ = syscall.Kill(-pid, syscall.SIGKILL) }()

	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatalf("send SIGTERM to test process: %v", err)
	}

	var got result
	select {
	case got = <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for runStreaming to return after SIGTERM")
	}
	if got.err != nil {
		t.Fatalf("runStreaming error: %v", got.err)
	}
	if got.exitCode != 128+15 {
		t.Errorf("exitCode = %d, want %d", got.exitCode, 128+15)
	}

	deadline = time.Now().Add(time.Second)
	for {
		err := syscall.Kill(pid, 0)
		if errors.Is(err, syscall.ESRCH) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("child pid %d still alive after SIGTERM forwarding (kill 0 err=%v)", pid, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
