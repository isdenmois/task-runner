package runner

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func runForTest(t *testing.T, invoked string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	return runInDir(t, invoked, args, t.TempDir(), nil, "")
}

func runInDir(t *testing.T, invoked string, args []string, cwd string, env []string, stdin string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = Run(invoked, args, cwd, env, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

func writeTestFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func writeFakeTaskForCLI(t *testing.T, binDir string) {
	t.Helper()
	writeFakeBinary(t, binDir, "task", `if [ "$1" = "--list-all" ]; then
printf '%s\n' "$TASK_LIST_JSON"
exit 0
fi
printf 'ARGS:%s\n' "$*" >> "$FAKE_LOG"
printf 'CWD:%s\n' "$(pwd)" >> "$FAKE_LOG"
printf 'task output\n'
exit "$EXEC_EXIT"
`)
}

func TestRunVersion(t *testing.T) {
	code, stdout, stderr := runForTest(t, "r", "--version")
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stdout != "r 0.1.0\n" {
		t.Errorf("stdout = %q, want %q", stdout, "r 0.1.0\n")
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
}

func TestRunHelp(t *testing.T) {
	for _, arg := range []string{"--help", "-h"} {
		t.Run(arg, func(t *testing.T) {
			code, stdout, stderr := runForTest(t, "r", arg)
			if code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if stderr != "" {
				t.Errorf("stderr = %q, want empty", stderr)
			}
			for _, want := range []string{
				"r", "rr", "rt", "rb", "ri", "rid", "rit", "ru",
				"resolution directory", "Taskfile", "justfile", "package.json", "Gradle",
				"--list", "--version", "completions fish",
			} {
				if !strings.Contains(stdout, want) {
					t.Errorf("help output missing %q:\n%s", want, stdout)
				}
			}
			for _, hidden := range []string{"--list-tasks", "--list-deps"} {
				if strings.Contains(stdout, hidden) {
					t.Errorf("help output must not list hidden flag %q:\n%s", hidden, stdout)
				}
			}
		})
	}
}

func TestRunUnknownApplet(t *testing.T) {
	code, stdout, stderr := runForTest(t, "bogus", "build")
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if stderr != "unknown command name \"bogus\"\n" {
		t.Errorf("stderr = %q, want %q", stderr, "unknown command name \"bogus\"\n")
	}
}

func TestRunCompletionsFishCombinedScript(t *testing.T) {
	code, stdout, stderr := runForTest(t, "r", "completions", "fish")
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	want, err := FishCompletionScript("")
	if err != nil {
		t.Fatalf("FishCompletionScript(\"\") error: %v", err)
	}
	if stdout != want {
		t.Errorf("stdout differs from generated combined script")
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
	for _, cmd := range []string{"r", "rr", "rt", "rb", "ri", "rid", "rit", "ru"} {
		if !strings.Contains(stdout, "complete -c "+cmd) {
			t.Errorf("combined script missing registrations for %q", cmd)
		}
	}
}

func TestRunCompletionsFishPerCommandScripts(t *testing.T) {
	for _, cmd := range []string{"r", "rr", "rt", "rb", "ri", "rid", "rit", "ru"} {
		t.Run(cmd, func(t *testing.T) {
			code, stdout, stderr := runForTest(t, "r", "completions", "fish", cmd)
			if code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			want, err := FishCompletionScript(cmd)
			if err != nil {
				t.Fatalf("FishCompletionScript(%s) error: %v", cmd, err)
			}
			if stdout != want {
				t.Errorf("stdout differs from generated script for %s", cmd)
			}
			if stderr != "" {
				t.Errorf("stderr = %q, want empty", stderr)
			}
		})
	}
}

func TestRunCompletionsFishBadUsage(t *testing.T) {
	tests := [][]string{
		{"completions"},
		{"completions", "bash"},
		{"completions", "fish", "r", "extra"},
	}
	for _, args := range tests {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			code, stdout, stderr := runForTest(t, "r", args...)
			if code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if stderr != "r: usage: r completions fish [command]\n" {
				t.Errorf("stderr = %q, want usage error", stderr)
			}
		})
	}
}

func TestRunCompletionsFishUnknownCommand(t *testing.T) {
	for _, command := range []string{"bogus", ""} {
		t.Run(command, func(t *testing.T) {
			code, stdout, stderr := runForTest(t, "r", "completions", "fish", command)
			if code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			want := "r: unknown completion command \"" + command + "\"\n"
			if stderr != want {
				t.Errorf("stderr = %q, want %q", stderr, want)
			}
		})
	}
}

func TestRunListShowsWinningTasksSourcesAndDescriptions(t *testing.T) {
	binDir := t.TempDir()
	writeFakeTaskForCLI(t, binDir)
	writeFakeBinary(t, binDir, "just", `printf '%s\n' "$JUST_LIST_JSON"`)
	manifestDir := t.TempDir()
	writeTestFile(t, filepath.Join(manifestDir, "Taskfile.yml"), "version: '3'\n", 0o644)
	writeTestFile(t, filepath.Join(manifestDir, "justfile"), "test:\n\t@true\n", 0o644)
	writeTestFile(t, filepath.Join(manifestDir, "package.json"), `{"scripts":{"format":"fmt","test":"npm test","build":"b"}}`, 0o644)
	writeTestFile(t, filepath.Join(manifestDir, "gradlew"), "#!/bin/sh\n", 0o644)
	nested := filepath.Join(manifestDir, "sub", "deep")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("mkdir nested: %v", err)
	}
	env := fakeEnv(binDir,
		`TASK_LIST_JSON={"tasks":[{"name":"test","desc":"Run tests","aliases":[]},{"name":"build","desc":"Build project","aliases":[]}]}`,
		`JUST_LIST_JSON={"recipes":{"lint":{"name":"lint","doc":"Lint code","private":false},"test":{"name":"test","doc":"Shadowed","private":false}},"aliases":{}}`,
	)
	want := "build\tTaskfile\tBuild project\n" +
		"format\tpackage.json\n" +
		"lint\tjustfile\tLint code\n" +
		"test\tTaskfile\tRun tests\n" +
		"Gradle tasks are not listed; run ./gradlew tasks\n"

	tests := []struct {
		name string
		args []string
	}{
		{name: "bare", args: nil},
		{name: "--list", args: []string{"--list"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := runInDir(t, "r", tt.args, nested, env, "")
			if code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if stdout != want {
				t.Errorf("stdout = %q, want %q", stdout, want)
			}
			if stderr != "" {
				t.Errorf("stderr = %q, want empty", stderr)
			}
		})
	}
}

func TestRunListGradleOnlyPrintsNotListedNote(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "gradlew"), "#!/bin/sh\n", 0o644)

	code, stdout, stderr := runInDir(t, "r", []string{"--list"}, dir, nil, "")
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	want := "Gradle tasks are not listed; run ./gradlew tasks\n"
	if stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
}

func TestRunListNoTasksPrintsNoTasksFound(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "package.json"), "{}\n", 0o644)

	code, stdout, stderr := runInDir(t, "r", []string{"--list"}, dir, nil, "")
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stdout != "No tasks found.\n" {
		t.Errorf("stdout = %q, want %q", stdout, "No tasks found.\n")
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
}

func TestRunListListerError(t *testing.T) {
	binDir := t.TempDir()
	writeFakeBinary(t, binDir, "task", "printf 'bad taskfile\\n' >&2\nexit 2\n")
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "Taskfile.yml"), "version: '3'\n", 0o644)

	code, stdout, stderr := runInDir(t, "r", []string{"--list"}, dir, fakeEnv(binDir), "")
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if stderr != "r: task --list-all --json failed (exit 2): bad taskfile\n" {
		t.Errorf("stderr = %q, want lister error prefixed with r:", stderr)
	}
}

func TestRunUnknownFlag(t *testing.T) {
	code, stdout, stderr := runInDir(t, "r", []string{"--bogus"}, t.TempDir(), nil, "")
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.HasPrefix(stderr, "r: unknown flag \"--bogus\"\n") {
		t.Errorf("stderr = %q, want unknown flag error", stderr)
	}
	if !strings.Contains(strings.ToLower(stderr), "usage") {
		t.Errorf("stderr = %q, want usage hint", stderr)
	}
	if strings.Contains(stderr, "finished in") || strings.Contains(stderr, "failed (exit") {
		t.Errorf("stderr = %q, must not contain elapsed line", stderr)
	}
}

func TestRunTaskExecutesResolvedTaskfileTaskFromNestedDir(t *testing.T) {
	binDir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "task.log")
	writeFakeTaskForCLI(t, binDir)
	manifestDir := t.TempDir()
	writeTestFile(t, filepath.Join(manifestDir, "Taskfile.yml"), "version: '3'\n", 0o644)
	nested := filepath.Join(manifestDir, "sub", "deep")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("mkdir nested: %v", err)
	}
	env := fakeEnv(binDir,
		`TASK_LIST_JSON={"tasks":[{"name":"test","desc":"Run tests","aliases":[]}]}`,
		"FAKE_LOG="+logPath,
		"EXEC_EXIT=0",
	)

	code, stdout, stderr := runInDir(t, "r", []string{"test", "arg1"}, nested, env, "")
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stdout != "task output\n" {
		t.Errorf("stdout = %q, want %q", stdout, "task output\n")
	}
	finished := regexp.MustCompile(`^r: test finished in (\d+ms|\d+\.\d{2}s|\d+m \d+\.\ds)\n$`)
	if !finished.MatchString(stderr) {
		t.Errorf("stderr = %q, want elapsed success line", stderr)
	}
	log := readLogLines(t, logPath)
	if len(log) != 2 {
		t.Fatalf("log lines = %#v, want 2 lines", log)
	}
	if log[0] != "ARGS:test -- arg1" {
		t.Errorf("logged args = %q, want %q", log[0], "ARGS:test -- arg1")
	}
	if log[1] != "CWD:"+manifestDir {
		t.Errorf("logged cwd = %q, want %q", log[1], "CWD:"+manifestDir)
	}
}

func TestRunTaskFailureReturnsExitCodeAndElapsedLine(t *testing.T) {
	binDir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "task.log")
	writeFakeTaskForCLI(t, binDir)
	manifestDir := t.TempDir()
	writeTestFile(t, filepath.Join(manifestDir, "Taskfile.yml"), "version: '3'\n", 0o644)
	env := fakeEnv(binDir,
		`TASK_LIST_JSON={"tasks":[{"name":"test","desc":"Run tests","aliases":[]}]}`,
		"FAKE_LOG="+logPath,
		"EXEC_EXIT=9",
	)

	code, stdout, stderr := runInDir(t, "r", []string{"test"}, manifestDir, env, "")
	if code != 9 {
		t.Errorf("exit code = %d, want 9", code)
	}
	if stdout != "task output\n" {
		t.Errorf("stdout = %q, want %q", stdout, "task output\n")
	}
	failed := regexp.MustCompile(`^r: test failed \(exit 9\) in (\d+ms|\d+\.\d{2}s|\d+m \d+\.\ds)\n$`)
	if !failed.MatchString(stderr) {
		t.Errorf("stderr = %q, want elapsed failure line", stderr)
	}
}

func TestRunUnknownTaskReportsAvailableAndNoElapsedLine(t *testing.T) {
	binDir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "task.log")
	writeFakeTaskForCLI(t, binDir)
	manifestDir := t.TempDir()
	writeTestFile(t, filepath.Join(manifestDir, "Taskfile.yml"), "version: '3'\n", 0o644)
	env := fakeEnv(binDir,
		`TASK_LIST_JSON={"tasks":[{"name":"test","desc":"Run tests","aliases":[]},{"name":"build","desc":"Build","aliases":[]}]}`,
		"FAKE_LOG="+logPath,
		"EXEC_EXIT=0",
	)

	code, stdout, stderr := runInDir(t, "r", []string{"deploy"}, manifestDir, env, "")
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	want := "r: task \"deploy\" not found; available tasks: build, test\n"
	if stderr != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
	if strings.Contains(stderr, "finished in") || strings.Contains(stderr, "failed (exit") {
		t.Errorf("stderr = %q, must not contain elapsed line", stderr)
	}
	if _, err := os.Stat(logPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("task CLI execution log exists (err=%v), want task not executed", err)
	}
}

func TestRunNoManifestError(t *testing.T) {
	for _, args := range [][]string{{"test"}, {"--list"}} {
		name := strings.Join(args, " ")
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := runInDir(t, "r", args, t.TempDir(), nil, "")
			if code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if !strings.HasPrefix(stderr, "r: ") {
				t.Errorf("stderr = %q, want r: prefix", stderr)
			}
			if !strings.Contains(stderr, "no Taskfile, justfile, package.json, or ./gradlew found") {
				t.Errorf("stderr = %q, want no manifest error", stderr)
			}
			if strings.Contains(stderr, "finished in") || strings.Contains(stderr, "failed (exit") {
				t.Errorf("stderr = %q, must not contain elapsed line", stderr)
			}
		})
	}
}

func TestRunJustfileTaskExecution(t *testing.T) {
	binDir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "just.log")
	writeFakeBinary(t, binDir, "just", `if [ "$1" = "--dump" ]; then
printf '%s\n' "$JUST_LIST_JSON"
exit 0
fi
printf 'ARGS:%s\n' "$*" >> "$FAKE_LOG"
printf 'CWD:%s\n' "$(pwd)" >> "$FAKE_LOG"
printf 'just output\n'
exit 0
`)
	manifestDir := t.TempDir()
	writeTestFile(t, filepath.Join(manifestDir, "justfile"), "deploy:\n\t@true\n", 0o644)
	env := fakeEnv(binDir,
		`JUST_LIST_JSON={"recipes":{"deploy":{"name":"deploy","doc":"Deploy it","private":false}},"aliases":{}}`,
		"FAKE_LOG="+logPath,
	)

	code, stdout, stderr := runInDir(t, "r", []string{"deploy", "arg1"}, manifestDir, env, "")
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stdout != "just output\n" {
		t.Errorf("stdout = %q, want %q", stdout, "just output\n")
	}
	finished := regexp.MustCompile(`^r: deploy finished in (\d+ms|\d+\.\d{2}s|\d+m \d+\.\ds)\n$`)
	if !finished.MatchString(stderr) {
		t.Errorf("stderr = %q, want elapsed success line", stderr)
	}
	log := readLogLines(t, logPath)
	if len(log) != 2 {
		t.Fatalf("log lines = %#v, want 2 lines", log)
	}
	if log[0] != "ARGS:deploy arg1" {
		t.Errorf("logged args = %q, want %q", log[0], "ARGS:deploy arg1")
	}
	if log[1] != "CWD:"+manifestDir {
		t.Errorf("logged cwd = %q, want %q", log[1], "CWD:"+manifestDir)
	}
}

func TestRunGradleBlindFallbackExecution(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "gradle.log")
	writeTestFile(t, filepath.Join(dir, "gradlew"), `#!/bin/sh
printf 'ARGS:%s\n' "$*" >> "$FAKE_LOG"
printf 'CWD:%s\n' "$(pwd)" >> "$FAKE_LOG"
printf 'gradle output\n'
exit 0
`, 0o755)
	env := []string{"PATH=/usr/bin:/bin", "FAKE_LOG=" + logPath}

	code, stdout, stderr := runInDir(t, "r", []string{"clean", "arg1"}, dir, env, "")
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stdout != "gradle output\n" {
		t.Errorf("stdout = %q, want %q", stdout, "gradle output\n")
	}
	finished := regexp.MustCompile(`^r: clean finished in (\d+ms|\d+\.\d{2}s|\d+m \d+\.\ds)\n$`)
	if !finished.MatchString(stderr) {
		t.Errorf("stderr = %q, want elapsed success line", stderr)
	}
	log := readLogLines(t, logPath)
	if len(log) != 2 {
		t.Fatalf("log lines = %#v, want 2 lines", log)
	}
	if log[0] != "ARGS:clean arg1" {
		t.Errorf("logged args = %q, want %q", log[0], "ARGS:clean arg1")
	}
	if log[1] != "CWD:"+dir {
		t.Errorf("logged cwd = %q, want %q", log[1], "CWD:"+dir)
	}
}

func TestRunPackageScriptFromNestedSubdirRunsInManifestDir(t *testing.T) {
	manifestDir := t.TempDir()
	writeTestFile(t, filepath.Join(manifestDir, "package.json"), `{"scripts":{"test":"pwd"}}`, 0o644)
	nested := filepath.Join(manifestDir, "sub", "deep")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("mkdir nested: %v", err)
	}
	env := []string{"PATH=/usr/bin:/bin"}

	code, stdout, stderr := runInDir(t, "r", []string{"test"}, nested, env, "")
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stdout != manifestDir+"\n" {
		t.Errorf("stdout = %q, want %q", stdout, manifestDir+"\n")
	}
	wantEcho := "r: test: pwd\n"
	if !strings.HasPrefix(stderr, wantEcho) {
		t.Errorf("stderr = %q, want script echo prefix %q", stderr, wantEcho)
	}
	finished := regexp.MustCompile(`^r: test finished in (\d+ms|\d+\.\d{2}s|\d+m \d+\.\ds)\n$`)
	if rest := strings.TrimPrefix(stderr, wantEcho); !finished.MatchString(rest) {
		t.Errorf("stderr after echo = %q, want single elapsed success line", rest)
	}
}

func TestRunTaskSelectsTaskfileOverPackageScript(t *testing.T) {
	binDir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "task.log")
	writeFakeTaskForCLI(t, binDir)
	manifestDir := t.TempDir()
	writeTestFile(t, filepath.Join(manifestDir, "Taskfile.yml"), "version: '3'\n", 0o644)
	writeTestFile(t, filepath.Join(manifestDir, "package.json"), `{"scripts":{"test":"echo package script"}}`, 0o644)
	env := fakeEnv(binDir,
		`TASK_LIST_JSON={"tasks":[{"name":"test","desc":"Run tests","aliases":[]}]}`,
		"FAKE_LOG="+logPath,
		"EXEC_EXIT=0",
	)

	code, stdout, stderr := runInDir(t, "r", []string{"test"}, manifestDir, env, "")
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stdout != "task output\n" {
		t.Errorf("stdout = %q, want task output", stdout)
	}
	finished := regexp.MustCompile(`^r: test finished in (\d+ms|\d+\.\d{2}s|\d+m \d+\.\ds)\n$`)
	if !finished.MatchString(stderr) {
		t.Errorf("stderr = %q, want elapsed success line", stderr)
	}
	if log := readLogLines(t, logPath); len(log) != 2 || log[0] != "ARGS:test" {
		t.Errorf("task log = %#v, want Taskfile task invoked", log)
	}
}

func TestRunPackageScriptForwardsArgsViaCLI(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "package.json"), `{"scripts":{"test":"echo"}}`, 0o644)
	env := []string{"PATH=/usr/bin:/bin"}

	code, stdout, stderr := runInDir(t, "r", []string{"test", "hello world", "--flag", "it's"}, dir, env, "")
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stdout != "hello world --flag it's\n" {
		t.Errorf("stdout = %q, want %q", stdout, "hello world --flag it's\n")
	}
	wantEcho := "r: test: echo 'hello world' '--flag' 'it'\\''s'\n"
	if !strings.HasPrefix(stderr, wantEcho) {
		t.Errorf("stderr = %q, want script echo prefix %q", stderr, wantEcho)
	}
	finished := regexp.MustCompile(`^r: test finished in (\d+ms|\d+\.\d{2}s|\d+m \d+\.\ds)\n$`)
	if rest := strings.TrimPrefix(stderr, wantEcho); !finished.MatchString(rest) {
		t.Errorf("stderr after echo = %q, want elapsed success line", rest)
	}
}

func TestRunPackageScriptHooksShareSingleElapsedLine(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "package.json"), `{"scripts":{"prebuild":"echo pre","build":"echo main","postbuild":"echo post"}}`, 0o644)
	env := []string{"PATH=/usr/bin:/bin"}

	code, stdout, stderr := runInDir(t, "r", []string{"build"}, dir, env, "")
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stdout != "pre\nmain\npost\n" {
		t.Errorf("stdout = %q, want %q", stdout, "pre\nmain\npost\n")
	}
	lines := strings.Split(strings.TrimSuffix(stderr, "\n"), "\n")
	if len(lines) != 4 {
		t.Fatalf("stderr lines = %#v, want 3 script echoes and 1 elapsed line", lines)
	}
	wantEchoes := []string{
		"r: prebuild: echo pre",
		"r: build: echo main",
		"r: postbuild: echo post",
	}
	for i, want := range wantEchoes {
		if lines[i] != want {
			t.Errorf("stderr line %d = %q, want %q", i, lines[i], want)
		}
	}
	finished := regexp.MustCompile(`^r: build finished in (\d+ms|\d+\.\d{2}s|\d+m \d+\.\ds)$`)
	if !finished.MatchString(lines[3]) {
		t.Errorf("last stderr line = %q, want exactly one elapsed line covering hooks", lines[3])
	}
}

func TestRunPackageScriptFailureReturnsExitAndElapsedFailureLine(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "package.json"), `{"scripts":{"prebuild":"echo pre","build":"echo main; exit 7","postbuild":"echo post"}}`, 0o644)
	env := []string{"PATH=/usr/bin:/bin"}

	code, stdout, stderr := runInDir(t, "r", []string{"build"}, dir, env, "")
	if code != 7 {
		t.Errorf("exit code = %d, want 7", code)
	}
	if stdout != "pre\nmain\n" {
		t.Errorf("stdout = %q, want pre and main only (%q)", stdout, "pre\nmain\n")
	}
	wantEcho := "r: prebuild: echo pre\nr: build: echo main; exit 7\n"
	if !strings.HasPrefix(stderr, wantEcho) {
		t.Errorf("stderr = %q, want script echoes for pre and main", stderr)
	}
	failed := regexp.MustCompile(`^r: build failed \(exit 7\) in (\d+ms|\d+\.\d{2}s|\d+m \d+\.\ds)\n$`)
	if rest := strings.TrimPrefix(stderr, wantEcho); !failed.MatchString(rest) {
		t.Errorf("stderr after echo = %q, want single elapsed failure line", rest)
	}
}

func TestRunMalformedPackageJSONErrorsWithoutElapsedLine(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "package.json"), "{broken", 0o644)
	env := []string{"PATH=/usr/bin:/bin"}

	code, stdout, stderr := runInDir(t, "r", []string{"test"}, dir, env, "")
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.HasPrefix(stderr, "r: ") || !strings.Contains(stderr, "parse") || !strings.Contains(stderr, "package.json") {
		t.Errorf("stderr = %q, want clear parse error with r: prefix", stderr)
	}
	if strings.Contains(stderr, "finished in") || strings.Contains(stderr, "failed (exit") {
		t.Errorf("stderr = %q, must not contain elapsed line", stderr)
	}
}

func TestRunPackageAliasCLIElapsedSuccessLabels(t *testing.T) {
	tests := []struct {
		invoked string
		args    []string
		label   string
	}{
		{invoked: "ri", args: nil, label: "install"},
		{invoked: "ri", args: []string{"react"}, label: "add"},
		{invoked: "rid", args: []string{"typescript"}, label: "add dev"},
		{invoked: "rit", args: []string{"--exact"}, label: "add"},
		{invoked: "ru", args: []string{"--help"}, label: "remove"},
	}
	for _, tt := range tests {
		for _, pm := range []PackageManager{PackageManagerBun, PackageManagerNPM} {
			t.Run(tt.invoked+"/"+string(pm), func(t *testing.T) {
				f := newPackageOpFixture(t, pm)
				code, stdout, stderr := runInDir(t, tt.invoked, tt.args, f.packageDir, f.env, "")
				if code != 0 {
					t.Errorf("exit code = %d, want 0 (stderr %q)", code, stderr)
				}
				if stdout != "" {
					t.Errorf("stdout = %q, want empty", stdout)
				}
				pattern := regexp.MustCompile(`^` + regexp.QuoteMeta(tt.invoked+": "+tt.label) + ` finished in (\d+ms|\d+\.\d{2}s|\d+m \d+\.\ds)\n$`)
				if !pattern.MatchString(stderr) {
					t.Errorf("stderr = %q, want single elapsed success line for %s %s", stderr, tt.invoked, tt.label)
				}
			})
		}
	}
}

func TestRunPackageAliasCLIFailureElapsedLine(t *testing.T) {
	tests := []struct {
		invoked string
		args    []string
		label   string
		exitEnv string
		exit    int
	}{
		{invoked: "ri", args: []string{"react"}, label: "add", exitEnv: "FAKE_EXIT=7", exit: 7},
		{invoked: "rid", args: []string{"typescript"}, label: "add dev", exitEnv: "FAKE_EXIT=3", exit: 3},
		{invoked: "rit", args: []string{"react"}, label: "add", exitEnv: "FAKE_EXIT=4", exit: 4},
		{invoked: "ru", args: []string{"lodash"}, label: "remove", exitEnv: "FAKE_EXIT=5", exit: 5},
	}
	for _, tt := range tests {
		t.Run(tt.invoked, func(t *testing.T) {
			f := newPackageOpFixture(t, PackageManagerNPM)
			env := append([]string{}, f.env...)
			env = append(env, tt.exitEnv)
			code, stdout, stderr := runInDir(t, tt.invoked, tt.args, f.packageDir, env, "")
			if code != tt.exit {
				t.Errorf("exit code = %d, want %d", code, tt.exit)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			pattern := regexp.MustCompile(`^` + regexp.QuoteMeta(tt.invoked+": "+tt.label) + ` failed \(exit ` + regexp.QuoteMeta(strings.TrimSpace(tt.exitEnv[len("FAKE_EXIT="):])) + `\) in (\d+ms|\d+\.\d{2}s|\d+m \d+\.\ds)\n$`)
			if !pattern.MatchString(stderr) {
				t.Errorf("stderr = %q, want single elapsed failure line", stderr)
			}
		})
	}
}

func TestRunPackageAliasCLIErrorsHaveNoElapsedLine(t *testing.T) {
	t.Run("no package.json", func(t *testing.T) {
		f := newPackageOpFixture(t, PackageManagerNPM)
		dir := t.TempDir()
		code, stdout, stderr := runInDir(t, "ri", nil, dir, f.env, "")
		if code != 1 {
			t.Errorf("exit code = %d, want 1", code)
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !strings.HasPrefix(stderr, "ri: ") || !strings.Contains(stderr, "no package.json found") {
			t.Errorf("stderr = %q, want ri: no package.json error", stderr)
		}
		if strings.Contains(stderr, "finished in") || strings.Contains(stderr, "failed (exit") {
			t.Errorf("stderr = %q, must not contain elapsed line", stderr)
		}
	})

	for _, alias := range []string{"rid", "rit", "ru"} {
		t.Run(alias+" usage error", func(t *testing.T) {
			f := newPackageOpFixture(t, PackageManagerNPM)
			code, stdout, stderr := runInDir(t, alias, nil, f.packageDir, f.env, "")
			if code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			want := alias + ": " + alias + " requires at least one package or flag\n"
			if stderr != want {
				t.Errorf("stderr = %q, want %q", stderr, want)
			}
			if strings.Contains(stderr, "finished in") || strings.Contains(stderr, "failed (exit") {
				t.Errorf("stderr = %q, must not contain elapsed line", stderr)
			}
			assertNoFakeCalls(t, f.logPath)
		})
	}

	t.Run("missing chosen package manager", func(t *testing.T) {
		packageDir := t.TempDir()
		writePackageJSON(t, packageDir, `{}`)
		writeTestFile(t, filepath.Join(packageDir, "bun.lock"), "", 0o644)
		binDir := t.TempDir()
		writeFakePackageManager(t, binDir, "npm")
		logPath := filepath.Join(t.TempDir(), "pm.log")
		env := fakeEnv(binDir, "FAKE_LOG="+logPath)

		code, stdout, stderr := runInDir(t, "ri", nil, packageDir, env, "")
		if code != 1 {
			t.Errorf("exit code = %d, want 1", code)
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !strings.HasPrefix(stderr, "ri: ") || !strings.Contains(stderr, "bun") || !strings.Contains(stderr, "not found in PATH") {
			t.Errorf("stderr = %q, want missing bun error", stderr)
		}
		if strings.Contains(stderr, "finished in") || strings.Contains(stderr, "failed (exit") {
			t.Errorf("stderr = %q, must not contain elapsed line", stderr)
		}
		assertNoFakeCalls(t, logPath)
	})

	t.Run("malformed package.json", func(t *testing.T) {
		f := newPackageOpFixture(t, PackageManagerNPM)
		writePackageJSON(t, f.packageDir, `{broken`)
		code, stdout, stderr := runInDir(t, "ri", nil, f.packageDir, f.env, "")
		if code != 1 {
			t.Errorf("exit code = %d, want 1", code)
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !strings.HasPrefix(stderr, "ri: ") || !strings.Contains(stderr, "parse") || !strings.Contains(stderr, "package.json") {
			t.Errorf("stderr = %q, want parse error with ri: prefix", stderr)
		}
		if strings.Contains(stderr, "finished in") || strings.Contains(stderr, "failed (exit") {
			t.Errorf("stderr = %q, must not contain elapsed line", stderr)
		}
		assertNoFakeCalls(t, f.logPath)
	})
}

func TestRunPackageAliasCLIRitPrintsSingleElapsedLine(t *testing.T) {
	t.Run("happy path", func(t *testing.T) {
		f := newPackageOpFixture(t, PackageManagerBun)
		env := append([]string{}, f.env...)
		env = append(env, "FAKE_VIEW_EXISTS=@types/react")
		code, stdout, stderr := runInDir(t, "rit", []string{"react"}, f.packageDir, env, "")
		if code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty (npm view output stays captured)", stdout)
		}
		pattern := regexp.MustCompile(`^rit: add finished in (\d+ms|\d+\.\d{2}s|\d+m \d+\.\ds)\n$`)
		if !pattern.MatchString(stderr) {
			t.Errorf("stderr = %q, want exactly one elapsed line", stderr)
		}
	})

	t.Run("missing types notice plus one elapsed line", func(t *testing.T) {
		f := newPackageOpFixture(t, PackageManagerBun)
		code, stdout, stderr := runInDir(t, "rit", []string{"react"}, f.packageDir, f.env, "")
		if code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		lines := strings.Split(strings.TrimRight(stderr, "\n"), "\n")
		if len(lines) != 2 {
			t.Fatalf("stderr = %q, want notice and one elapsed line", stderr)
		}
		if lines[0] != "r: no @types package for react; skipped" {
			t.Errorf("notice = %q, want exact skipped notice", lines[0])
		}
		pattern := regexp.MustCompile(`^rit: add finished in (\d+ms|\d+\.\d{2}s|\d+m \d+\.\ds)$`)
		if !pattern.MatchString(lines[1]) {
			t.Errorf("elapsed line = %q, want rit add success line", lines[1])
		}
	})
}

func TestRunListTasksHiddenPrintsNameAndDisplaySortedWithoutGradle(t *testing.T) {
	binDir := t.TempDir()
	writeFakeTaskForCLI(t, binDir)
	writeFakeBinary(t, binDir, "just", `printf '%s\n' "$JUST_LIST_JSON"`)
	manifestDir := t.TempDir()
	writeTestFile(t, filepath.Join(manifestDir, "Taskfile.yml"), "version: '3'\n", 0o644)
	writeTestFile(t, filepath.Join(manifestDir, "justfile"), "test:\n\t@true\n", 0o644)
	writeTestFile(t, filepath.Join(manifestDir, "package.json"), `{"scripts":{"format":"fmt","test":"npm test"}}`, 0o644)
	writeTestFile(t, filepath.Join(manifestDir, "gradlew"), "#!/bin/sh\n", 0o644)
	nested := filepath.Join(manifestDir, "sub", "deep")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("mkdir nested: %v", err)
	}
	env := fakeEnv(binDir,
		`TASK_LIST_JSON={"tasks":[{"name":"test","desc":"Run tests","aliases":[]},{"name":"build","desc":"","aliases":[]}]}`,
		`JUST_LIST_JSON={"recipes":{"lint":{"name":"lint","doc":"Lint code","private":false},"test":{"name":"test","doc":"Shadowed","private":false}},"aliases":{}}`,
	)
	want := "build\tTaskfile\n" +
		"format\tfmt\n" +
		"lint\tLint code\n" +
		"test\tRun tests\n"

	code, stdout, stderr := runInDir(t, "r", []string{"--list-tasks"}, nested, env, "")
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
}

func TestRunListTasksHiddenShowsPackageScriptPreview(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "package.json"), `{"scripts":{"build":"npm run clean -- --verbose &&\n echo built","empty":"","dev":"vite"}}`, 0o644)

	code, stdout, stderr := runInDir(t, "r", []string{"--list-tasks"}, dir, nil, "")
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	want := "build\tr clean --verbose && echo built\n" +
		"dev\tvite\n" +
		"empty\tpackage.json\n"
	if stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
}

func TestRunListTasksHiddenNoManifestExitsZeroSilently(t *testing.T) {
	code, stdout, stderr := runInDir(t, "r", []string{"--list-tasks"}, t.TempDir(), nil, "")
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
}

func TestRunListTasksHiddenSkipsGradleOnlyDir(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "gradlew"), "#!/bin/sh\n", 0o644)

	code, stdout, stderr := runInDir(t, "r", []string{"--list-tasks"}, dir, nil, "")
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
}

func TestRunListTasksHiddenListerErrorPrefixesR(t *testing.T) {
	binDir := t.TempDir()
	writeFakeBinary(t, binDir, "task", "printf 'bad taskfile\\n' >&2\nexit 2\n")
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "Taskfile.yml"), "version: '3'\n", 0o644)

	code, stdout, stderr := runInDir(t, "r", []string{"--list-tasks"}, dir, fakeEnv(binDir), "")
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if stderr != "r: task --list-all --json failed (exit 2): bad taskfile\n" {
		t.Errorf("stderr = %q, want lister error prefixed with r:", stderr)
	}
}

func TestRunListDepsHiddenPrintsSortedUniqueDeps(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "package.json"), `{
		"dependencies": {"zod": "1", "react": "1"},
		"devDependencies": {"typescript": "1", "react": "1"},
		"optionalDependencies": {"fsevents": "1"},
		"peerDependencies": {"react-dom": "1"}
	}`, 0o644)

	code, stdout, stderr := runInDir(t, "r", []string{"--list-deps"}, dir, nil, "")
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	want := "fsevents\nreact\nreact-dom\ntypescript\nzod\n"
	if stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
}

func TestRunListDepsHiddenNoPackageJSONExitsZeroSilently(t *testing.T) {
	code, stdout, stderr := runInDir(t, "r", []string{"--list-deps"}, t.TempDir(), nil, "")
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
}

func TestRunListDepsHiddenMalformedPackageJSONErrors(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "package.json"), "{broken", 0o644)

	code, stdout, stderr := runInDir(t, "r", []string{"--list-deps"}, dir, nil, "")
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.HasPrefix(stderr, "r: ") || !strings.Contains(stderr, "parse") || !strings.Contains(stderr, "package.json") {
		t.Errorf("stderr = %q, want parse error with r: prefix", stderr)
	}
}

func TestRunPackageAliasCLIForwardsFlagsLikeHelpUntouched(t *testing.T) {
	tests := []struct {
		invoked string
		args    []string
		label   string
		pmArgs  []string
	}{
		{invoked: "ri", args: []string{"--help"}, label: "install", pmArgs: []string{"install", "--help"}},
		{invoked: "rid", args: []string{"--help"}, label: "add dev", pmArgs: []string{"install", "-D", "--help"}},
		{invoked: "rit", args: []string{"--help"}, label: "add", pmArgs: []string{"install", "--help"}},
		{invoked: "ru", args: []string{"--help"}, label: "remove", pmArgs: []string{"uninstall", "--help"}},
	}
	for _, tt := range tests {
		t.Run(tt.invoked, func(t *testing.T) {
			f := newPackageOpFixture(t, PackageManagerNPM)
			code, stdout, stderr := runInDir(t, tt.invoked, tt.args, f.packageDir, f.env, "")
			if code != 0 {
				t.Errorf("exit code = %d, want 0 (stderr %q)", code, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			pattern := regexp.MustCompile(`^` + regexp.QuoteMeta(tt.invoked+": "+tt.label) + ` finished in (\d+ms|\d+\.\d{2}s|\d+m \d+\.\ds)\n$`)
			if !pattern.MatchString(stderr) {
				t.Errorf("stderr = %q, want elapsed success line", stderr)
			}
			assertFakeCalls(t, f.logPath, f.packageDir, fakePMCall{
				Name: "npm",
				Args: tt.pmArgs,
			})
		})
	}
}
