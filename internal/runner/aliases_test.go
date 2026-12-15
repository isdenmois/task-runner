package runner

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func aliasFinishedPattern(invoked, label string) *regexp.Regexp {
	return regexp.MustCompile(`^` + regexp.QuoteMeta(invoked+": "+label) + ` finished in (\d+ms|\d+\.\d{2}s|\d+m \d+\.\ds)\n$`)
}

func aliasFailedPattern(invoked, label string, exit int) *regexp.Regexp {
	return regexp.MustCompile(`^` + regexp.QuoteMeta(fmt.Sprintf("%s: %s failed (exit %d)", invoked, label, exit)) + ` in (\d+ms|\d+\.\d{2}s|\d+m \d+\.\ds)\n$`)
}

func writeFakeGradlew(t *testing.T, dir, logPath string, exit int) {
	t.Helper()
	writeTestFile(t, filepath.Join(dir, "gradlew"), fmt.Sprintf(`#!/bin/sh
printf 'ARGS:%%s\n' "$*" >> "$FAKE_LOG"
printf 'CWD:%%s\n' "$(pwd)" >> "$FAKE_LOG"
printf 'gradle output\n'
exit %d
`, exit), 0o755)
}

func assertNoElapsedLine(t *testing.T, stderr string) {
	t.Helper()
	if strings.Contains(stderr, "finished in") || strings.Contains(stderr, "failed (exit") {
		t.Errorf("stderr = %q, must not contain elapsed line", stderr)
	}
}

func assertScriptEchoThenElapsed(t *testing.T, stderr, echo string, pattern *regexp.Regexp) {
	t.Helper()
	if !strings.HasPrefix(stderr, echo) {
		t.Errorf("stderr = %q, want script echo prefix %q", stderr, echo)
		return
	}
	if rest := strings.TrimPrefix(stderr, echo); !pattern.MatchString(rest) {
		t.Errorf("stderr after echo = %q, want elapsed line", rest)
	}
}

func TestTaskAliasRTAndRBRunResolvedTaskWithArgsAndCwd(t *testing.T) {
	tests := []struct {
		invoked string
		task    string
		args    []string
	}{
		{invoked: "rt", task: "test", args: []string{"arg1", "arg two"}},
		{invoked: "rb", task: "build", args: []string{"--fast"}},
	}
	for _, tt := range tests {
		t.Run(tt.invoked, func(t *testing.T) {
			binDir := t.TempDir()
			logPath := filepath.Join(t.TempDir(), tt.invoked+".log")
			writeFakeTaskForCLI(t, binDir)
			manifestDir := t.TempDir()
			writeTestFile(t, filepath.Join(manifestDir, "Taskfile.yml"), "version: '3'\n", 0o644)
			nested := filepath.Join(manifestDir, "sub", "deep")
			if err := os.MkdirAll(nested, 0o755); err != nil {
				t.Fatalf("mkdir nested: %v", err)
			}
			env := fakeEnv(binDir,
				`TASK_LIST_JSON={"tasks":[{"name":"test","desc":"Run tests","aliases":[]},{"name":"build","desc":"Build","aliases":[]}]}`,
				"FAKE_LOG="+logPath,
				"EXEC_EXIT=0",
			)

			code, stdout, stderr := runInDir(t, tt.invoked, tt.args, nested, env, "")
			if code != 0 {
				t.Errorf("exit code = %d, want 0 (stderr %q)", code, stderr)
			}
			if stdout != "task output\n" {
				t.Errorf("stdout = %q, want %q", stdout, "task output\n")
			}
			if !aliasFinishedPattern(tt.invoked, tt.task).MatchString(stderr) {
				t.Errorf("stderr = %q, want elapsed success line for %s %s", stderr, tt.invoked, tt.task)
			}
			log := readLogLines(t, logPath)
			if len(log) != 2 {
				t.Fatalf("log lines = %#v, want 2 lines", log)
			}
			wantArgs := tt.task + " -- " + strings.Join(tt.args, " ")
			if log[0] != "ARGS:"+wantArgs {
				t.Errorf("logged args = %q, want %q", log[0], "ARGS:"+wantArgs)
			}
			if log[1] != "CWD:"+manifestDir {
				t.Errorf("logged cwd = %q, want %q", log[1], "CWD:"+manifestDir)
			}
		})
	}
}

func TestTaskAliasRBGradleFallback(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "gradle.log")
	writeFakeGradlew(t, dir, logPath, 0)
	env := []string{"PATH=/usr/bin:/bin", "FAKE_LOG=" + logPath}

	code, stdout, stderr := runInDir(t, "rb", []string{"arg1"}, dir, env, "")
	if code != 0 {
		t.Errorf("exit code = %d, want 0 (stderr %q)", code, stderr)
	}
	if stdout != "gradle output\n" {
		t.Errorf("stdout = %q, want %q", stdout, "gradle output\n")
	}
	if !aliasFinishedPattern("rb", "build").MatchString(stderr) {
		t.Errorf("stderr = %q, want elapsed success line for rb build", stderr)
	}
	log := readLogLines(t, logPath)
	if len(log) != 2 {
		t.Fatalf("log lines = %#v, want 2 lines", log)
	}
	if log[0] != "ARGS:build arg1" {
		t.Errorf("logged args = %q, want %q", log[0], "ARGS:build arg1")
	}
	if log[1] != "CWD:"+dir {
		t.Errorf("logged cwd = %q, want %q", log[1], "CWD:"+dir)
	}
}

func TestTaskAliasFailuresPropagateExitCodeAndElapsedLine(t *testing.T) {
	t.Run("rt task failure", func(t *testing.T) {
		binDir := t.TempDir()
		logPath := filepath.Join(t.TempDir(), "task.log")
		writeFakeTaskForCLI(t, binDir)
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, "Taskfile.yml"), "version: '3'\n", 0o644)
		env := fakeEnv(binDir,
			`TASK_LIST_JSON={"tasks":[{"name":"test","desc":"Run tests","aliases":[]}]}`,
			"FAKE_LOG="+logPath,
			"EXEC_EXIT=9",
		)

		code, stdout, stderr := runInDir(t, "rt", nil, dir, env, "")
		if code != 9 {
			t.Errorf("exit code = %d, want 9", code)
		}
		if stdout != "task output\n" {
			t.Errorf("stdout = %q, want %q", stdout, "task output\n")
		}
		if !aliasFailedPattern("rt", "test", 9).MatchString(stderr) {
			t.Errorf("stderr = %q, want failed elapsed line for rt test exit 9", stderr)
		}
	})

	t.Run("rb package script failure", func(t *testing.T) {
		dir := t.TempDir()
		writePackageJSON(t, dir, `{"scripts":{"build":"echo b; exit 7"}}`)
		env := []string{"PATH=/usr/bin:/bin"}

		code, stdout, stderr := runInDir(t, "rb", nil, dir, env, "")
		if code != 7 {
			t.Errorf("exit code = %d, want 7", code)
		}
		if stdout != "b\n" {
			t.Errorf("stdout = %q, want %q", stdout, "b\n")
		}
		assertScriptEchoThenElapsed(t, stderr, "rb: build: echo b; exit 7\n", aliasFailedPattern("rb", "build", 7))
	})
}

func TestTaskAliasRRSelection(t *testing.T) {
	t.Run("package dev and run picks dev", func(t *testing.T) {
		dir := t.TempDir()
		writePackageJSON(t, dir, `{"scripts":{"dev":"echo dev","run":"echo run"}}`)

		code, stdout, stderr := runInDir(t, "rr", []string{"arg1", "arg two"}, dir, []string{"PATH=/usr/bin:/bin"}, "")
		if code != 0 {
			t.Errorf("exit code = %d, want 0 (stderr %q)", code, stderr)
		}
		if stdout != "dev arg1 arg two\n" {
			t.Errorf("stdout = %q, want dev script output with args", stdout)
		}
		assertScriptEchoThenElapsed(t, stderr, "rr: dev: echo dev 'arg1' 'arg two'\n", aliasFinishedPattern("rr", "dev"))
	})

	t.Run("package start and dev picks start", func(t *testing.T) {
		dir := t.TempDir()
		writePackageJSON(t, dir, `{"scripts":{"start":"echo start","dev":"echo dev"}}`)

		code, stdout, stderr := runInDir(t, "rr", nil, dir, []string{"PATH=/usr/bin:/bin"}, "")
		if code != 0 {
			t.Errorf("exit code = %d, want 0 (stderr %q)", code, stderr)
		}
		if stdout != "start\n" {
			t.Errorf("stdout = %q, want start script output", stdout)
		}
		assertScriptEchoThenElapsed(t, stderr, "rr: start: echo start\n", aliasFinishedPattern("rr", "start"))
	})

	t.Run("taskfile dev vs package start picks start", func(t *testing.T) {
		binDir := t.TempDir()
		logPath := filepath.Join(t.TempDir(), "task.log")
		writeFakeTaskForCLI(t, binDir)
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, "Taskfile.yml"), "version: '3'\n", 0o644)
		writePackageJSON(t, dir, `{"scripts":{"start":"echo package-start"}}`)
		env := fakeEnv(binDir,
			`TASK_LIST_JSON={"tasks":[{"name":"dev","desc":"Dev","aliases":[]}]}`,
			"FAKE_LOG="+logPath,
			"EXEC_EXIT=0",
		)

		code, stdout, stderr := runInDir(t, "rr", nil, dir, env, "")
		if code != 0 {
			t.Errorf("exit code = %d, want 0 (stderr %q)", code, stderr)
		}
		if stdout != "package-start\n" {
			t.Errorf("stdout = %q, want package start script output", stdout)
		}
		assertScriptEchoThenElapsed(t, stderr, "rr: start: echo package-start\n", aliasFinishedPattern("rr", "start"))
		if _, err := os.Stat(logPath); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("task CLI executed (log stat err=%v), want package start chosen", err)
		}
	})

	t.Run("taskfile start vs package start picks taskfile", func(t *testing.T) {
		binDir := t.TempDir()
		logPath := filepath.Join(t.TempDir(), "task.log")
		writeFakeTaskForCLI(t, binDir)
		manifestDir := t.TempDir()
		writeTestFile(t, filepath.Join(manifestDir, "Taskfile.yml"), "version: '3'\n", 0o644)
		writePackageJSON(t, manifestDir, `{"scripts":{"start":"echo package-start"}}`)
		nested := filepath.Join(manifestDir, "sub", "deep")
		if err := os.MkdirAll(nested, 0o755); err != nil {
			t.Fatalf("mkdir nested: %v", err)
		}
		env := fakeEnv(binDir,
			`TASK_LIST_JSON={"tasks":[{"name":"start","desc":"Start","aliases":[]}]}`,
			"FAKE_LOG="+logPath,
			"EXEC_EXIT=0",
		)

		code, stdout, stderr := runInDir(t, "rr", []string{"arg1"}, nested, env, "")
		if code != 0 {
			t.Errorf("exit code = %d, want 0 (stderr %q)", code, stderr)
		}
		if stdout != "task output\n" {
			t.Errorf("stdout = %q, want task output", stdout)
		}
		if !aliasFinishedPattern("rr", "start").MatchString(stderr) {
			t.Errorf("stderr = %q, want elapsed line for rr start", stderr)
		}
		log := readLogLines(t, logPath)
		if len(log) != 2 {
			t.Fatalf("log lines = %#v, want 2 lines", log)
		}
		if log[0] != "ARGS:start -- arg1" {
			t.Errorf("logged args = %q, want %q", log[0], "ARGS:start -- arg1")
		}
		if log[1] != "CWD:"+manifestDir {
			t.Errorf("logged cwd = %q, want %q", log[1], "CWD:"+manifestDir)
		}
	})
}

func TestTaskAliasRRGradleFallback(t *testing.T) {
	t.Run("package build only with gradlew runs gradle run", func(t *testing.T) {
		dir := t.TempDir()
		writePackageJSON(t, dir, `{"scripts":{"build":"echo build"}}`)
		logPath := filepath.Join(t.TempDir(), "gradle.log")
		writeFakeGradlew(t, dir, logPath, 0)
		env := []string{"PATH=/usr/bin:/bin", "FAKE_LOG=" + logPath}

		code, stdout, stderr := runInDir(t, "rr", []string{"arg1", "arg2"}, dir, env, "")
		if code != 0 {
			t.Errorf("exit code = %d, want 0 (stderr %q)", code, stderr)
		}
		if stdout != "gradle output\n" {
			t.Errorf("stdout = %q, want gradle output", stdout)
		}
		if !aliasFinishedPattern("rr", "run").MatchString(stderr) {
			t.Errorf("stderr = %q, want elapsed line for rr run", stderr)
		}
		log := readLogLines(t, logPath)
		if len(log) != 2 {
			t.Fatalf("log lines = %#v, want 2 lines", log)
		}
		if log[0] != "ARGS:run arg1 arg2" {
			t.Errorf("logged args = %q, want %q", log[0], "ARGS:run arg1 arg2")
		}
		if log[1] != "CWD:"+dir {
			t.Errorf("logged cwd = %q, want %q", log[1], "CWD:"+dir)
		}
	})

	t.Run("taskfile build only with gradlew runs gradle run", func(t *testing.T) {
		binDir := t.TempDir()
		writeFakeTaskForCLI(t, binDir)
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, "Taskfile.yml"), "version: '3'\n", 0o644)
		gradleLogPath := filepath.Join(t.TempDir(), "gradle.log")
		writeFakeGradlew(t, dir, gradleLogPath, 0)
		env := fakeEnv(binDir,
			`TASK_LIST_JSON={"tasks":[{"name":"build","desc":"Build","aliases":[]}]}`,
			"FAKE_LOG="+gradleLogPath,
			"EXEC_EXIT=0",
		)

		code, stdout, stderr := runInDir(t, "rr", []string{"arg1"}, dir, env, "")
		if code != 0 {
			t.Errorf("exit code = %d, want 0 (stderr %q)", code, stderr)
		}
		if stdout != "gradle output\n" {
			t.Errorf("stdout = %q, want gradle output", stdout)
		}
		if !aliasFinishedPattern("rr", "run").MatchString(stderr) {
			t.Errorf("stderr = %q, want elapsed line for rr run", stderr)
		}
		log := readLogLines(t, gradleLogPath)
		if len(log) != 2 || log[0] != "ARGS:run arg1" {
			t.Errorf("gradle log = %#v, want run arg1 call", log)
		}
	})

	t.Run("gradlew only runs gradle run not start", func(t *testing.T) {
		dir := t.TempDir()
		logPath := filepath.Join(t.TempDir(), "gradle.log")
		writeFakeGradlew(t, dir, logPath, 0)
		env := []string{"PATH=/usr/bin:/bin", "FAKE_LOG=" + logPath}

		code, stdout, stderr := runInDir(t, "rr", nil, dir, env, "")
		if code != 0 {
			t.Errorf("exit code = %d, want 0 (stderr %q)", code, stderr)
		}
		if stdout != "gradle output\n" {
			t.Errorf("stdout = %q, want gradle output", stdout)
		}
		if !aliasFinishedPattern("rr", "run").MatchString(stderr) {
			t.Errorf("stderr = %q, want elapsed line for rr run", stderr)
		}
		log := readLogLines(t, logPath)
		if len(log) != 2 || log[0] != "ARGS:run" {
			t.Errorf("gradle log = %#v, want only run invocation", log)
		}
	})
}

func TestTaskAliasRRErrors(t *testing.T) {
	t.Run("no candidates and no gradle", func(t *testing.T) {
		dir := t.TempDir()
		writePackageJSON(t, dir, `{"scripts":{"build":"echo build"}}`)

		code, stdout, stderr := runInDir(t, "rr", nil, dir, []string{"PATH=/usr/bin:/bin"}, "")
		if code != 1 {
			t.Errorf("exit code = %d, want 1", code)
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		want := "rr: no start, dev, or run task found in " + dir + "\n"
		if stderr != want {
			t.Errorf("stderr = %q, want %q", stderr, want)
		}
		assertNoElapsedLine(t, stderr)
	})

	t.Run("no manifest", func(t *testing.T) {
		dir := t.TempDir()
		code, stdout, stderr := runInDir(t, "rr", nil, dir, nil, "")
		if code != 1 {
			t.Errorf("exit code = %d, want 1", code)
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !strings.HasPrefix(stderr, "rr: ") || !strings.Contains(stderr, "no Taskfile, justfile, package.json, or ./gradlew found") {
			t.Errorf("stderr = %q, want rr: no manifest error", stderr)
		}
		assertNoElapsedLine(t, stderr)
	})

	t.Run("missing task CLI aborts instead of gradle fallback", func(t *testing.T) {
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, "Taskfile.yml"), "version: '3'\n", 0o644)
		gradleLogPath := filepath.Join(t.TempDir(), "gradle.log")
		writeFakeGradlew(t, dir, gradleLogPath, 0)
		env := []string{"PATH=" + t.TempDir(), "FAKE_LOG=" + gradleLogPath}

		code, stdout, stderr := runInDir(t, "rr", nil, dir, env, "")
		if code != 1 {
			t.Errorf("exit code = %d, want 1", code)
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !strings.HasPrefix(stderr, "rr: ") || !strings.Contains(stderr, "CLI is not installed") {
			t.Errorf("stderr = %q, want rr: missing task CLI error", stderr)
		}
		assertNoElapsedLine(t, stderr)
		if _, err := os.Stat(gradleLogPath); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("gradlew executed (log stat err=%v), want abort before gradle fallback", err)
		}
	})

	t.Run("malformed package.json aborts instead of gradle fallback", func(t *testing.T) {
		dir := t.TempDir()
		writePackageJSON(t, dir, `{broken`)
		gradleLogPath := filepath.Join(t.TempDir(), "gradle.log")
		writeFakeGradlew(t, dir, gradleLogPath, 0)
		env := []string{"PATH=/usr/bin:/bin", "FAKE_LOG=" + gradleLogPath}

		code, stdout, stderr := runInDir(t, "rr", nil, dir, env, "")
		if code != 1 {
			t.Errorf("exit code = %d, want 1", code)
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !strings.HasPrefix(stderr, "rr: ") || !strings.Contains(stderr, "parse") || !strings.Contains(stderr, "package.json") {
			t.Errorf("stderr = %q, want rr: package.json parse error", stderr)
		}
		assertNoElapsedLine(t, stderr)
		if _, err := os.Stat(gradleLogPath); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("gradlew executed (log stat err=%v), want abort before gradle fallback", err)
		}
	})
}

func TestTaskAliasResolveErrorsHaveInvokedPrefixAndNoElapsedLine(t *testing.T) {
	t.Run("rt no manifest", func(t *testing.T) {
		code, stdout, stderr := runInDir(t, "rt", nil, t.TempDir(), nil, "")
		if code != 1 {
			t.Errorf("exit code = %d, want 1", code)
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !strings.HasPrefix(stderr, "rt: ") || !strings.Contains(stderr, "no Taskfile, justfile, package.json, or ./gradlew found") {
			t.Errorf("stderr = %q, want rt: no manifest error", stderr)
		}
		assertNoElapsedLine(t, stderr)
	})

	t.Run("rb task not found", func(t *testing.T) {
		binDir := t.TempDir()
		writeFakeTaskForCLI(t, binDir)
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, "Taskfile.yml"), "version: '3'\n", 0o644)
		env := fakeEnv(binDir,
			`TASK_LIST_JSON={"tasks":[{"name":"test","desc":"Run tests","aliases":[]}]}`,
		)

		code, stdout, stderr := runInDir(t, "rb", nil, dir, env, "")
		if code != 1 {
			t.Errorf("exit code = %d, want 1", code)
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		want := "rb: task \"build\" not found; available tasks: test\n"
		if stderr != want {
			t.Errorf("stderr = %q, want %q", stderr, want)
		}
		assertNoElapsedLine(t, stderr)
	})
}
