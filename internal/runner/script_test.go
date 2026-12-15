package runner

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writePackageJSONScripts(t *testing.T, dir string, scripts map[string]string) {
	t.Helper()
	data, err := json.Marshal(map[string]any{"scripts": scripts})
	if err != nil {
		t.Fatalf("marshal package.json: %v", err)
	}
	writeTestFile(t, filepath.Join(dir, "package.json"), string(data), 0o644)
}

func TestExecutePackageScriptRunsMainInPackageDirStreamsAndPropagatesExit(t *testing.T) {
	packageDir := t.TempDir()
	otherDir := t.TempDir()
	writePackageJSONScripts(t, packageDir, map[string]string{
		"build": "pwd\nprintf 'out line\\n'\nprintf 'err line\\n' >&2\nexit 7",
	})
	var stdout, stderr bytes.Buffer
	ctx := RunContext{
		Dir:    otherDir,
		Env:    []string{"PATH=/usr/bin:/bin"},
		Stdout: &stdout,
		Stderr: &stderr,
	}

	exitCode, err := executePackageScript(ctx, packageDir, "build", nil)
	if err != nil {
		t.Fatalf("executePackageScript error: %v", err)
	}
	if exitCode != 7 {
		t.Errorf("exitCode = %d, want 7", exitCode)
	}
	if want := packageDir + "\nout line\n"; stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
	wantStderr := "r: build: pwd\nprintf 'out line\\n'\nprintf 'err line\\n' >&2\nexit 7\nerr line\n"
	if stderr.String() != wantStderr {
		t.Errorf("stderr = %q, want %q", stderr.String(), wantStderr)
	}
}

func TestExecutePackageScriptPrintsEachScriptBeforeRunning(t *testing.T) {
	packageDir := t.TempDir()
	writePackageJSONScripts(t, packageDir, map[string]string{
		"prebuild":  "echo pre",
		"build":     "echo main",
		"postbuild": "echo post",
	})
	var stdout, stderr bytes.Buffer
	ctx := RunContext{
		Dir:    packageDir,
		Env:    []string{"PATH=/usr/bin:/bin"},
		Stdout: &stdout,
		Stderr: &stderr,
	}

	exitCode, err := executePackageScript(ctx, packageDir, "build", []string{"hello world"})
	if err != nil {
		t.Fatalf("executePackageScript error: %v", err)
	}
	if exitCode != 0 {
		t.Errorf("exitCode = %d, want 0", exitCode)
	}
	if want := "pre\nmain hello world\npost\n"; stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
	wantStderr := "r: prebuild: echo pre\nr: build: echo main 'hello world'\nr: postbuild: echo post\n"
	if stderr.String() != wantStderr {
		t.Errorf("stderr = %q, want %q", stderr.String(), wantStderr)
	}
}

func TestExecuteTaskPackageJSONRunsScriptInCtxDir(t *testing.T) {
	packageDir := t.TempDir()
	writePackageJSONScripts(t, packageDir, map[string]string{"build": "printf 'ok\\n'"})
	var stdout, stderr bytes.Buffer
	ctx := RunContext{
		Dir:    packageDir,
		Env:    []string{"PATH=/usr/bin:/bin"},
		Stdout: &stdout,
		Stderr: &stderr,
	}

	exitCode, err := ExecuteTask(ctx, Task{Name: "build", Source: SourcePackageJSON}, nil)
	if err != nil {
		t.Fatalf("ExecuteTask error: %v", err)
	}
	if exitCode != 0 {
		t.Errorf("exitCode = %d, want 0", exitCode)
	}
	if stdout.String() != "ok\n" {
		t.Errorf("stdout = %q, want %q", stdout.String(), "ok\n")
	}
}

func TestExecutePackageScriptRewritesNestedRunsWithoutPackageManager(t *testing.T) {
	tests := []struct {
		name   string
		script string
	}{
		{name: "npm run", script: "npm run sub"},
		{name: "npm run-script", script: "npm run-script sub"},
		{name: "bun run", script: "bun run sub"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			binDir := t.TempDir()
			rLog := filepath.Join(t.TempDir(), "r.log")
			pmLog := filepath.Join(t.TempDir(), "pm.log")
			writeFakeBinary(t, binDir, "r", `printf 'ARGS:%s\n' "$*" >> "$R_LOG"
exit 0
`)
			pmBody := `printf 'PM:%s %s\n' "${0##*/}" "$*" >> "$PM_LOG"
exit 99
`
			writeFakeBinary(t, binDir, "npm", pmBody)
			writeFakeBinary(t, binDir, "bun", pmBody)
			packageDir := t.TempDir()
			writePackageJSONScripts(t, packageDir, map[string]string{
				"build": tt.script,
				"sub":   "echo sub",
			})
			env := fakeEnv(binDir, "R_LOG="+rLog, "PM_LOG="+pmLog)
			var stdout, stderr bytes.Buffer
			ctx := RunContext{Dir: packageDir, Env: env, Stdout: &stdout, Stderr: &stderr}

			exitCode, err := executePackageScript(ctx, packageDir, "build", nil)
			if err != nil {
				t.Fatalf("executePackageScript error: %v", err)
			}
			if exitCode != 0 {
				t.Fatalf("exitCode = %d, want 0; stderr=%q", exitCode, stderr.String())
			}
			log := readLogLines(t, rLog)
			if !reflect.DeepEqual(log, []string{"ARGS:sub"}) {
				t.Errorf("r log = %#v, want [%q]", log, "ARGS:sub")
			}
			if _, err := os.Stat(pmLog); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("package manager executed (log err=%v), want no npm/bun invocation", err)
			}
		})
	}
}

func TestExecutePackageScriptRunsHooksInOrderAndStopsOnFailure(t *testing.T) {
	tests := []struct {
		name     string
		scripts  map[string]string
		wantExit int
		wantLog  []string
	}{
		{
			name: "success runs pre main post",
			scripts: map[string]string{
				"prebuild":  `printf 'pre\n' >> "$HOOK_LOG"`,
				"build":     `printf 'main\n' >> "$HOOK_LOG"`,
				"postbuild": `printf 'post\n' >> "$HOOK_LOG"`,
			},
			wantExit: 0,
			wantLog:  []string{"pre", "main", "post"},
		},
		{
			name: "empty pre hook still counts as existing",
			scripts: map[string]string{
				"prebuild": "",
				"build":    `printf 'main\n' >> "$HOOK_LOG"`,
			},
			wantExit: 0,
			wantLog:  []string{"main"},
		},
		{
			name: "pre failure stops main and post",
			scripts: map[string]string{
				"prebuild":  `printf 'pre\n' >> "$HOOK_LOG"; exit 4`,
				"build":     `printf 'main\n' >> "$HOOK_LOG"`,
				"postbuild": `printf 'post\n' >> "$HOOK_LOG"`,
			},
			wantExit: 4,
			wantLog:  []string{"pre"},
		},
		{
			name: "main failure skips post",
			scripts: map[string]string{
				"prebuild":  `printf 'pre\n' >> "$HOOK_LOG"`,
				"build":     `printf 'main\n' >> "$HOOK_LOG"; exit 5`,
				"postbuild": `printf 'post\n' >> "$HOOK_LOG"`,
			},
			wantExit: 5,
			wantLog:  []string{"pre", "main"},
		},
		{
			name: "post failure propagates exit code",
			scripts: map[string]string{
				"prebuild":  `printf 'pre\n' >> "$HOOK_LOG"`,
				"build":     `printf 'main\n' >> "$HOOK_LOG"`,
				"postbuild": `printf 'post\n' >> "$HOOK_LOG"; exit 6`,
			},
			wantExit: 6,
			wantLog:  []string{"pre", "main", "post"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			packageDir := t.TempDir()
			logPath := filepath.Join(t.TempDir(), "hook.log")
			writePackageJSONScripts(t, packageDir, tt.scripts)
			var stdout, stderr bytes.Buffer
			ctx := RunContext{
				Dir:    packageDir,
				Env:    []string{"PATH=/usr/bin:/bin", "HOOK_LOG=" + logPath},
				Stdout: &stdout,
				Stderr: &stderr,
			}

			exitCode, err := executePackageScript(ctx, packageDir, "build", nil)
			if err != nil {
				t.Fatalf("executePackageScript error: %v", err)
			}
			if exitCode != tt.wantExit {
				t.Errorf("exitCode = %d, want %d", exitCode, tt.wantExit)
			}
			gotLog := readLogLines(t, logPath)
			if !reflect.DeepEqual(gotLog, tt.wantLog) {
				t.Errorf("hook log = %#v, want %#v", gotLog, tt.wantLog)
			}
		})
	}
}

func TestExecutePackageScriptRewritesHookBodies(t *testing.T) {
	binDir := t.TempDir()
	rLog := filepath.Join(t.TempDir(), "r.log")
	pmLog := filepath.Join(t.TempDir(), "pm.log")
	writeFakeBinary(t, binDir, "r", `printf 'ARGS:%s\n' "$*" >> "$R_LOG"
exit 0
`)
	// Exit 99 and log if a package manager were invoked from a hook body.
	writeFakeBinary(t, binDir, "npm", `printf 'PM:npm %s\n' "$*" >> "$PM_LOG"
exit 99
`)
	writeFakeBinary(t, binDir, "bun", `printf 'PM:bun %s\n' "$*" >> "$PM_LOG"
exit 99
`)
	packageDir := t.TempDir()
	writePackageJSONScripts(t, packageDir, map[string]string{
		"prebuild":  "npm run other",
		"build":     "printf 'main\\n'",
		"postbuild": "bun run other",
		"other":     "echo other",
	})
	env := fakeEnv(binDir, "R_LOG="+rLog, "PM_LOG="+pmLog)
	var stdout, stderr bytes.Buffer
	ctx := RunContext{Dir: packageDir, Env: env, Stdout: &stdout, Stderr: &stderr}

	exitCode, err := executePackageScript(ctx, packageDir, "build", nil)
	if err != nil {
		t.Fatalf("executePackageScript error: %v", err)
	}
	if exitCode != 0 {
		t.Fatalf("exitCode = %d, want 0; stderr=%q", exitCode, stderr.String())
	}
	if stdout.String() != "main\n" {
		t.Errorf("stdout = %q, want %q", stdout.String(), "main\n")
	}
	log := readLogLines(t, rLog)
	if !reflect.DeepEqual(log, []string{"ARGS:other", "ARGS:other"}) {
		t.Errorf("r log = %#v, want two ARGS:other lines", log)
	}
	if _, err := os.Stat(pmLog); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("package manager executed (log err=%v), want hook bodies rewritten", err)
	}
}

func TestExecutePackageScriptAppendsQuotedArgsToMainOnly(t *testing.T) {
	packageDir := t.TempDir()
	writePackageJSONScripts(t, packageDir, map[string]string{
		"prebuild":  "echo pre:$#",
		"build":     "echo",
		"postbuild": "echo post:$#",
	})
	var stdout, stderr bytes.Buffer
	ctx := RunContext{
		Dir:    packageDir,
		Env:    []string{"PATH=/usr/bin:/bin"},
		Stdout: &stdout,
		Stderr: &stderr,
	}

	exitCode, err := executePackageScript(ctx, packageDir, "build", []string{"hello world", "--flag", "it's"})
	if err != nil {
		t.Fatalf("executePackageScript error: %v", err)
	}
	if exitCode != 0 {
		t.Fatalf("exitCode = %d, want 0; stderr=%q", exitCode, stderr.String())
	}
	want := "pre:0\nhello world --flag it's\npost:0\n"
	if stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
}

func TestShellQuote(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{in: "", want: "''"},
		{in: "abc", want: "'abc'"},
		{in: "hello world", want: "'hello world'"},
		{in: "it's", want: `'it'\''s'`},
		{in: "a'b'c", want: `'a'\''b'\''c'`},
	}
	for _, tt := range tests {
		if got := shellQuote(tt.in); got != tt.want {
			t.Errorf("shellQuote(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func ancestorNodeModulesBins(dir string) []string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		panic(err)
	}
	var bins []string
	for {
		bins = append(bins, filepath.Join(abs, "node_modules", ".bin"))
		parent := filepath.Dir(abs)
		if parent == abs {
			break
		}
		abs = parent
	}
	return bins
}

func TestPrependNodeModulesBin(t *testing.T) {
	dir := t.TempDir()
	nmp := strings.Join(ancestorNodeModulesBins(dir), string(os.PathListSeparator))
	sep := string(os.PathListSeparator)
	tests := []struct {
		name string
		env  []string
		want []string
	}{
		{
			name: "replaces existing PATH preserving order",
			env:  []string{"A=1", "PATH=/usr/bin:/bin", "B=2"},
			want: []string{"A=1", "PATH=" + nmp + sep + "/usr/bin:/bin", "B=2"},
		},
		{
			name: "adds PATH when missing",
			env:  []string{"A=1"},
			want: []string{"A=1", "PATH=" + nmp},
		},
		{
			name: "empty PATH has no trailing separator",
			env:  []string{"PATH="},
			want: []string{"PATH=" + nmp},
		},
		{
			name: "only first PATH entry replaced",
			env:  []string{"PATH=/one", "X=1", "PATH=/two"},
			want: []string{"PATH=" + nmp + sep + "/one", "X=1", "PATH=/two"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := prependNodeModulesBin(tt.env, dir); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("prependNodeModulesBin(%#v) = %#v, want %#v", tt.env, got, tt.want)
			}
		})
	}
}

func TestExecutePackageScriptPrependsAncestorNodeModulesBinToPATH(t *testing.T) {
	root := t.TempDir()
	packageDir := filepath.Join(root, "packages", "app")
	if err := os.MkdirAll(packageDir, 0o755); err != nil {
		t.Fatalf("mkdir package dir: %v", err)
	}
	writeFakeBinary(t, filepath.Join(packageDir, "node_modules", ".bin"), "mytool", "printf 'mytool\\n'\n")
	writeFakeBinary(t, filepath.Join(root, "node_modules", ".bin"), "parenttool", "printf 'parenttool\\n'\n")
	writePackageJSONScripts(t, packageDir, map[string]string{
		"build": "mytool\nparenttool\nprintf 'PATH:%s\\n' \"$PATH\"",
	})
	sep := string(os.PathListSeparator)
	originalPath := "/usr/bin:/bin"
	expectedPath := strings.Join(ancestorNodeModulesBins(packageDir), sep) + sep + originalPath
	var stdout, stderr bytes.Buffer
	ctx := RunContext{
		Dir:    packageDir,
		Env:    []string{"PATH=" + originalPath},
		Stdout: &stdout,
		Stderr: &stderr,
	}

	exitCode, err := executePackageScript(ctx, packageDir, "build", nil)
	if err != nil {
		t.Fatalf("executePackageScript error: %v", err)
	}
	if exitCode != 0 {
		t.Fatalf("exitCode = %d, want 0; stderr=%q", exitCode, stderr.String())
	}
	want := "mytool\nparenttool\nPATH:" + expectedPath + "\n"
	if stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
}

func TestExecutePackageScriptWorksWithoutExistingPATH(t *testing.T) {
	packageDir := t.TempDir()
	writeFakeBinary(t, filepath.Join(packageDir, "node_modules", ".bin"), "mytool", "printf 'mytool ran\\n'\n")
	writePackageJSONScripts(t, packageDir, map[string]string{
		"build": "mytool\nprintf 'PATH:%s\\n' \"$PATH\"",
	})
	expectedPath := strings.Join(ancestorNodeModulesBins(packageDir), string(os.PathListSeparator))
	var stdout, stderr bytes.Buffer
	ctx := RunContext{
		Dir:    packageDir,
		Env:    []string{"HOME=/tmp"},
		Stdout: &stdout,
		Stderr: &stderr,
	}

	exitCode, err := executePackageScript(ctx, packageDir, "build", nil)
	if err != nil {
		t.Fatalf("executePackageScript error: %v", err)
	}
	if exitCode != 0 {
		t.Fatalf("exitCode = %d, want 0; stderr=%q", exitCode, stderr.String())
	}
	want := "mytool ran\nPATH:" + expectedPath + "\n"
	if stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
}

func TestExecutePackageScriptErrorsForMalformedAndMissingInputs(t *testing.T) {
	t.Run("malformed package json", func(t *testing.T) {
		packageDir := t.TempDir()
		writeTestFile(t, filepath.Join(packageDir, "package.json"), "{broken", 0o644)
		ctx := RunContext{Dir: packageDir, Env: []string{"PATH=/usr/bin:/bin"}}

		exitCode, err := executePackageScript(ctx, packageDir, "build", nil)
		if err == nil {
			t.Fatal("executePackageScript error = nil, want parse error")
		}
		if exitCode != 0 {
			t.Errorf("exitCode = %d, want 0", exitCode)
		}
		for _, want := range []string{"parse", "package.json"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error = %q, want it to contain %q", err.Error(), want)
			}
		}
	})

	t.Run("missing script", func(t *testing.T) {
		packageDir := t.TempDir()
		writePackageJSONScripts(t, packageDir, map[string]string{"build": "echo hi"})
		ctx := RunContext{Dir: packageDir, Env: []string{"PATH=/usr/bin:/bin"}}

		exitCode, err := executePackageScript(ctx, packageDir, "test", nil)
		if err == nil {
			t.Fatal("executePackageScript error = nil, want missing script error")
		}
		if exitCode != 0 {
			t.Errorf("exitCode = %d, want 0", exitCode)
		}
		for _, want := range []string{`"test"`, "not found"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error = %q, want it to contain %q", err.Error(), want)
			}
		}
	})

	t.Run("missing package json", func(t *testing.T) {
		packageDir := t.TempDir()
		ctx := RunContext{Dir: packageDir, Env: []string{"PATH=/usr/bin:/bin"}}

		exitCode, err := executePackageScript(ctx, packageDir, "build", nil)
		if err == nil {
			t.Fatal("executePackageScript error = nil, want read error")
		}
		if exitCode != 0 {
			t.Errorf("exitCode = %d, want 0", exitCode)
		}
		if !strings.Contains(err.Error(), "package.json") {
			t.Errorf("error = %q, want it to mention package.json", err.Error())
		}
	})
}
