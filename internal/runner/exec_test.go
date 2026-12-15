package runner

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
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
