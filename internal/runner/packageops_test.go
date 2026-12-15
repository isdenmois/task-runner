package runner

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type fakePMCall struct {
	Name string
	Args []string
	Cwd  string
}

func writeFakePackageManager(t *testing.T, dir, name string) {
	t.Helper()
	body := `{
  printf 'CALL:%s\n' "${0##*/}"
  for arg in "$@"; do
    printf 'ARG:%s\n' "$arg"
  done
  printf 'CWD:%s\n' "$(pwd)"
} >> "$FAKE_LOG"

if [ "${0##*/}" = "npm" ] && [ "${1:-}" = "view" ]; then
  for pkg in $FAKE_VIEW_EXISTS; do
    if [ "$pkg" = "${2:-}" ]; then
      printf '1.0.0\n'
      exit 0
    fi
  done
  if [ -n "${FAKE_VIEW_OUT:-}" ] || [ -n "${FAKE_VIEW_ERROR:-}" ]; then
    if [ -n "${FAKE_VIEW_OUT:-}" ]; then
      printf '%s\n' "$FAKE_VIEW_OUT"
    fi
    if [ -n "${FAKE_VIEW_ERROR:-}" ]; then
      printf '%s\n' "$FAKE_VIEW_ERROR" >&2
    fi
  else
    printf 'npm error code E404\n'
    printf 'npm error 404 Not Found\n' >&2
  fi
  exit "${FAKE_VIEW_EXIT:-1}"
fi

if [ -n "${FAKE_OUTPUT:-}" ]; then
  printf '%s\n' "$FAKE_OUTPUT"
fi

is_dev=0
for arg in "$@"; do
  case "$arg" in
    -d|-D) is_dev=1 ;;
  esac
done
if [ "$is_dev" = 1 ] && [ -n "${FAKE_DEV_EXIT:-}" ]; then
  exit "$FAKE_DEV_EXIT"
fi
exit "${FAKE_EXIT:-0}"
`
	writeFakeBinary(t, dir, name, body)
}

func parseFakePMCalls(t *testing.T, path string) []fakePMCall {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read log %s: %v", path, err)
	}
	var calls []fakePMCall
	var cur *fakePMCall
	for _, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		if line == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "CALL:"):
			calls = append(calls, fakePMCall{Name: line[len("CALL:"):]})
			cur = &calls[len(calls)-1]
		case strings.HasPrefix(line, "ARG:"):
			if cur == nil {
				t.Fatalf("ARG line before CALL in log %s", path)
			}
			cur.Args = append(cur.Args, line[len("ARG:"):])
		case strings.HasPrefix(line, "CWD:"):
			if cur == nil {
				t.Fatalf("CWD line before CALL in log %s", path)
			}
			cur.Cwd = line[len("CWD:"):]
		default:
			t.Fatalf("unexpected log line %q in %s", line, path)
		}
	}
	return calls
}

func assertFakeCalls(t *testing.T, logPath, packageDir string, want ...fakePMCall) {
	t.Helper()
	got := parseFakePMCalls(t, logPath)
	for i := range want {
		want[i].Cwd = packageDir
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("calls = %#v, want %#v", got, want)
	}
}

func assertNoFakeCalls(t *testing.T, logPath string) {
	t.Helper()
	if _, err := os.Stat(logPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected no package manager calls; log stat error = %v", err)
	}
}

type packageOpFixture struct {
	t          *testing.T
	packageDir string
	binDir     string
	logPath    string
	env        []string
}

func newPackageOpFixture(t *testing.T, pm PackageManager) *packageOpFixture {
	t.Helper()
	packageDir := t.TempDir()
	writePackageJSON(t, packageDir, `{}`)
	if pm == PackageManagerBun {
		writeTestFile(t, filepath.Join(packageDir, "bun.lock"), "", 0o644)
	}
	binDir := t.TempDir()
	writeFakePackageManager(t, binDir, "bun")
	writeFakePackageManager(t, binDir, "npm")
	logPath := filepath.Join(t.TempDir(), "pm.log")
	return &packageOpFixture{
		t:          t,
		packageDir: packageDir,
		binDir:     binDir,
		logPath:    logPath,
		env:        fakeEnv(binDir, "FAKE_LOG="+logPath),
	}
}

func (f *packageOpFixture) ctx(dir string, extraEnv ...string) (RunContext, *bytes.Buffer, *bytes.Buffer) {
	f.t.Helper()
	if dir == "" {
		dir = f.packageDir
	}
	var stdout, stderr bytes.Buffer
	env := append([]string{}, f.env...)
	env = append(env, extraEnv...)
	return RunContext{
		Dir:    dir,
		Env:    env,
		Stdout: &stdout,
		Stderr: &stderr,
	}, &stdout, &stderr
}

func TestRunPackageAliasCommands(t *testing.T) {
	tests := []struct {
		name          string
		alias         string
		args          []string
		env           []string
		wantLabel     string
		wantExit      int
		wantBunArgs   []string
		wantNpmArgs   []string
		wantErrSubstr string
		noCall        bool
	}{
		{
			name:        "ri no args installs",
			alias:       "ri",
			wantLabel:   "install",
			wantBunArgs: []string{"install"},
			wantNpmArgs: []string{"install"},
		},
		{
			name:        "ri flags only installs",
			alias:       "ri",
			args:        []string{"--frozen-lockfile"},
			wantLabel:   "install",
			wantBunArgs: []string{"install", "--frozen-lockfile"},
			wantNpmArgs: []string{"install", "--frozen-lockfile"},
		},
		{
			name:        "ri flags and packages adds",
			alias:       "ri",
			args:        []string{"--save-exact", "react", "react-dom"},
			wantLabel:   "add",
			wantBunArgs: []string{"add", "--save-exact", "react", "react-dom"},
			wantNpmArgs: []string{"install", "--save-exact", "react", "react-dom"},
		},
		{
			name:        "ri multiple packages preserve order",
			alias:       "ri",
			args:        []string{"zod", "react@18"},
			wantLabel:   "add",
			wantBunArgs: []string{"add", "zod", "react@18"},
			wantNpmArgs: []string{"install", "zod", "react@18"},
		},
		{
			name:        "ri failure returns exit code and label",
			alias:       "ri",
			args:        []string{"react"},
			env:         []string{"FAKE_EXIT=7"},
			wantLabel:   "add",
			wantExit:    7,
			wantBunArgs: []string{"add", "react"},
			wantNpmArgs: []string{"install", "react"},
		},
		{
			name:        "rid package adds dev dependency",
			alias:       "rid",
			args:        []string{"typescript"},
			wantLabel:   "add dev",
			wantBunArgs: []string{"add", "-d", "typescript"},
			wantNpmArgs: []string{"install", "-D", "typescript"},
		},
		{
			name:        "rid flags and packages preserve order",
			alias:       "rid",
			args:        []string{"--exact", "typescript", "--save-dev"},
			wantLabel:   "add dev",
			wantBunArgs: []string{"add", "-d", "--exact", "typescript", "--save-dev"},
			wantNpmArgs: []string{"install", "-D", "--exact", "typescript", "--save-dev"},
		},
		{
			name:          "rid empty args is usage error",
			alias:         "rid",
			wantErrSubstr: "rid requires at least one package or flag",
			noCall:        true,
		},
		{
			name:        "rid flags only is allowed",
			alias:       "rid",
			args:        []string{"--exact"},
			wantLabel:   "add dev",
			wantBunArgs: []string{"add", "-d", "--exact"},
			wantNpmArgs: []string{"install", "-D", "--exact"},
		},
		{
			name:        "ru package removes dependency",
			alias:       "ru",
			args:        []string{"lodash"},
			wantLabel:   "remove",
			wantBunArgs: []string{"remove", "lodash"},
			wantNpmArgs: []string{"uninstall", "lodash"},
		},
		{
			name:        "ru flags and packages preserve order",
			alias:       "ru",
			args:        []string{"--save", "lodash"},
			wantLabel:   "remove",
			wantBunArgs: []string{"remove", "--save", "lodash"},
			wantNpmArgs: []string{"uninstall", "--save", "lodash"},
		},
		{
			name:        "ru failure returns exit code and label",
			alias:       "ru",
			args:        []string{"lodash"},
			env:         []string{"FAKE_EXIT=9"},
			wantLabel:   "remove",
			wantExit:    9,
			wantBunArgs: []string{"remove", "lodash"},
			wantNpmArgs: []string{"uninstall", "lodash"},
		},
		{
			name:          "ru empty args is usage error",
			alias:         "ru",
			wantErrSubstr: "ru requires at least one package or flag",
			noCall:        true,
		},
		{
			name:        "ru flags only is allowed",
			alias:       "ru",
			args:        []string{"--help"},
			wantLabel:   "remove",
			wantBunArgs: []string{"remove", "--help"},
			wantNpmArgs: []string{"uninstall", "--help"},
		},
		{
			name:          "rit empty args is usage error",
			alias:         "rit",
			wantErrSubstr: "rit requires at least one package or flag",
			noCall:        true,
		},
		{
			name:          "invalid alias is error",
			alias:         "rx",
			wantErrSubstr: "rx",
			noCall:        true,
		},
	}
	for _, tt := range tests {
		for _, pm := range []PackageManager{PackageManagerBun, PackageManagerNPM} {
			t.Run(tt.name+"/"+string(pm), func(t *testing.T) {
				f := newPackageOpFixture(t, pm)
				ctx, _, _ := f.ctx("", tt.env...)

				label, exitCode, err := RunPackageAlias(ctx, tt.alias, tt.args)
				if tt.wantErrSubstr != "" {
					if err == nil || !strings.Contains(err.Error(), tt.wantErrSubstr) {
						t.Fatalf("error = %v, want containing %q", err, tt.wantErrSubstr)
					}
					if label != "" || exitCode != 0 {
						t.Errorf("label, exitCode = %q, %d, want empty, 0", label, exitCode)
					}
					if tt.noCall {
						assertNoFakeCalls(t, f.logPath)
					}
					return
				}
				if err != nil {
					t.Fatalf("RunPackageAlias error: %v", err)
				}
				if label != tt.wantLabel {
					t.Errorf("label = %q, want %q", label, tt.wantLabel)
				}
				if exitCode != tt.wantExit {
					t.Errorf("exitCode = %d, want %d", exitCode, tt.wantExit)
				}
				wantArgs := tt.wantNpmArgs
				if pm == PackageManagerBun {
					wantArgs = tt.wantBunArgs
				}
				assertFakeCalls(t, f.logPath, f.packageDir, fakePMCall{
					Name: string(pm),
					Args: wantArgs,
				})
			})
		}
	}
}

func TestRunPackageAliasNoPackageJSON(t *testing.T) {
	f := newPackageOpFixture(t, PackageManagerNPM)
	dir := t.TempDir()
	ctx, _, _ := f.ctx(dir)

	label, exitCode, err := RunPackageAlias(ctx, "ri", nil)
	if err == nil {
		t.Fatal("RunPackageAlias error = nil, want no package.json error")
	}
	if label != "" || exitCode != 0 {
		t.Errorf("label, exitCode = %q, %d, want empty, 0", label, exitCode)
	}
	if !strings.Contains(err.Error(), "no package.json found in "+dir+" or any parent directory") {
		t.Errorf("error = %q, want clear missing package.json message", err)
	}
	assertNoFakeCalls(t, f.logPath)
}

func TestRunPackageAliasMalformedPackageJSON(t *testing.T) {
	f := newPackageOpFixture(t, PackageManagerNPM)
	writePackageJSON(t, f.packageDir, `{broken`)
	ctx, _, _ := f.ctx("")

	label, exitCode, err := RunPackageAlias(ctx, "ri", nil)
	if err == nil {
		t.Fatal("RunPackageAlias error = nil, want parse error")
	}
	if label != "" || exitCode != 0 {
		t.Errorf("label, exitCode = %q, %d, want empty, 0", label, exitCode)
	}
	if !strings.Contains(err.Error(), "package.json") || !strings.Contains(err.Error(), "parse") {
		t.Errorf("error = %q, want parse error mentioning package.json", err)
	}
	assertNoFakeCalls(t, f.logPath)
}

func TestRunPackageAliasMissingChosenPackageManager(t *testing.T) {
	tests := []struct {
		name      string
		selected  PackageManager
		installed string
	}{
		{name: "bun selected missing", selected: PackageManagerBun, installed: "npm"},
		{name: "npm selected missing", selected: PackageManagerNPM, installed: "bun"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			packageDir := t.TempDir()
			writePackageJSON(t, packageDir, `{}`)
			if tt.selected == PackageManagerBun {
				writeTestFile(t, filepath.Join(packageDir, "bun.lock"), "", 0o644)
			}
			binDir := t.TempDir()
			writeFakePackageManager(t, binDir, tt.installed)
			logPath := filepath.Join(t.TempDir(), "pm.log")
			ctx := RunContext{
				Dir: packageDir,
				Env: fakeEnv(binDir, "FAKE_LOG="+logPath),
			}

			label, exitCode, err := RunPackageAlias(ctx, "ri", nil)
			if err == nil {
				t.Fatal("RunPackageAlias error = nil, want missing package manager error")
			}
			if label != "" || exitCode != 0 {
				t.Errorf("label, exitCode = %q, %d, want empty, 0", label, exitCode)
			}
			var notFound *ExecNotFoundError
			if !errors.As(err, &notFound) {
				t.Errorf("error = %T %v, want wrapped *ExecNotFoundError", err, err)
			}
			if !strings.Contains(err.Error(), string(tt.selected)) || !strings.Contains(err.Error(), "not found in PATH") {
				t.Errorf("error = %q, want chosen manager %q and not found in PATH", err, tt.selected)
			}
			assertNoFakeCalls(t, logPath)
		})
	}
}

func TestRunPackageAliasRunsInPackageDirFromNestedDir(t *testing.T) {
	for _, pm := range []PackageManager{PackageManagerBun, PackageManagerNPM} {
		t.Run(string(pm), func(t *testing.T) {
			f := newPackageOpFixture(t, pm)
			nested := filepath.Join(f.packageDir, "sub", "deep")
			if err := os.MkdirAll(nested, 0o755); err != nil {
				t.Fatalf("mkdir nested: %v", err)
			}
			ctx, _, _ := f.ctx(nested)

			label, exitCode, err := RunPackageAlias(ctx, "ri", []string{"react"})
			if err != nil {
				t.Fatalf("RunPackageAlias error: %v", err)
			}
			if label != "add" || exitCode != 0 {
				t.Errorf("label, exitCode = %q, %d, want add, 0", label, exitCode)
			}
			wantArgs := []string{"install", "react"}
			if pm == PackageManagerBun {
				wantArgs = []string{"add", "react"}
			}
			assertFakeCalls(t, f.logPath, f.packageDir, fakePMCall{
				Name: string(pm),
				Args: wantArgs,
			})
		})
	}
}

func TestRunPackageAliasRitHappyPathOrder(t *testing.T) {
	tests := []struct {
		pm      PackageManager
		runtime []string
		dev     []string
	}{
		{pm: PackageManagerBun, runtime: []string{"add", "react"}, dev: []string{"add", "-d", "@types/react"}},
		{pm: PackageManagerNPM, runtime: []string{"install", "react"}, dev: []string{"install", "-D", "@types/react"}},
	}
	for _, tt := range tests {
		t.Run(string(tt.pm), func(t *testing.T) {
			f := newPackageOpFixture(t, tt.pm)
			ctx, _, errBuf := f.ctx("", "FAKE_VIEW_EXISTS=@types/react")

			label, exitCode, err := RunPackageAlias(ctx, "rit", []string{"react"})
			if err != nil {
				t.Fatalf("RunPackageAlias error: %v", err)
			}
			if label != "add" || exitCode != 0 {
				t.Errorf("label, exitCode = %q, %d, want add, 0", label, exitCode)
			}
			if errBuf.Len() != 0 {
				t.Errorf("stderr = %q, want empty", errBuf.String())
			}
			assertFakeCalls(t, f.logPath, f.packageDir,
				fakePMCall{Name: string(tt.pm), Args: tt.runtime},
				fakePMCall{Name: "npm", Args: []string{"view", "@types/react", "version"}},
				fakePMCall{Name: string(tt.pm), Args: tt.dev},
			)
		})
	}
}

func TestRunPackageAliasRitMissingTypesNoticeAndSkip(t *testing.T) {
	for _, pm := range []PackageManager{PackageManagerBun, PackageManagerNPM} {
		t.Run(string(pm), func(t *testing.T) {
			f := newPackageOpFixture(t, pm)
			ctx, _, errBuf := f.ctx("")

			label, exitCode, err := RunPackageAlias(ctx, "rit", []string{"react"})
			if err != nil {
				t.Fatalf("RunPackageAlias error: %v", err)
			}
			if label != "add" || exitCode != 0 {
				t.Errorf("label, exitCode = %q, %d, want add, 0", label, exitCode)
			}
			wantStderr := "r: no @types package for react; skipped\n"
			if errBuf.String() != wantStderr {
				t.Errorf("stderr = %q, want %q", errBuf.String(), wantStderr)
			}
			runtime := []string{"install", "react"}
			if pm == PackageManagerBun {
				runtime = []string{"add", "react"}
			}
			assertFakeCalls(t, f.logPath, f.packageDir,
				fakePMCall{Name: string(pm), Args: runtime},
				fakePMCall{Name: "npm", Args: []string{"view", "@types/react", "version"}},
			)
		})
	}
}

func TestRunPackageAliasRitMissingTypeDetectionCaseInsensitive(t *testing.T) {
	tests := []struct {
		name string
		env  []string
	}{
		{
			name: "default e404 both streams",
			env:  nil,
		},
		{
			name: "stdout lowercase e404",
			env:  []string{"FAKE_VIEW_OUT=e404"},
		},
		{
			name: "stdout 404",
			env:  []string{"FAKE_VIEW_OUT=404"},
		},
		{
			name: "stderr not found mixed case",
			env:  []string{"FAKE_VIEW_ERROR=Package NOT FOUND"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newPackageOpFixture(t, PackageManagerBun)
			ctx, _, errBuf := f.ctx("", tt.env...)

			label, exitCode, err := RunPackageAlias(ctx, "rit", []string{"react"})
			if err != nil {
				t.Fatalf("RunPackageAlias error: %v", err)
			}
			if label != "add" || exitCode != 0 {
				t.Errorf("label, exitCode = %q, %d, want add, 0", label, exitCode)
			}
			wantStderr := "r: no @types package for react; skipped\n"
			if errBuf.String() != wantStderr {
				t.Errorf("stderr = %q, want %q", errBuf.String(), wantStderr)
			}
			assertFakeCalls(t, f.logPath, f.packageDir,
				fakePMCall{Name: "bun", Args: []string{"add", "react"}},
				fakePMCall{Name: "npm", Args: []string{"view", "@types/react", "version"}},
			)
		})
	}
}

func TestRunPackageAliasRitViewErrorAborts(t *testing.T) {
	for _, pm := range []PackageManager{PackageManagerBun, PackageManagerNPM} {
		t.Run(string(pm), func(t *testing.T) {
			f := newPackageOpFixture(t, pm)
			ctx, _, errBuf := f.ctx("",
				"FAKE_VIEW_ERROR=getaddrinfo ENOTFOUND registry.npmjs.org",
				"FAKE_VIEW_EXIT=2",
			)

			label, exitCode, err := RunPackageAlias(ctx, "rit", []string{"react"})
			if err == nil {
				t.Fatal("RunPackageAlias error = nil, want view error")
			}
			if label != "" || exitCode != 0 {
				t.Errorf("label, exitCode = %q, %d, want empty, 0", label, exitCode)
			}
			msg := err.Error()
			for _, want := range []string{"npm view @types/react version", "exit 2", "ENOTFOUND registry.npmjs.org"} {
				if !strings.Contains(msg, want) {
					t.Errorf("error = %q, want containing %q", msg, want)
				}
			}
			if errBuf.Len() != 0 {
				t.Errorf("stderr = %q, want empty notice output", errBuf.String())
			}
			runtime := []string{"install", "react"}
			if pm == PackageManagerBun {
				runtime = []string{"add", "react"}
			}
			assertFakeCalls(t, f.logPath, f.packageDir,
				fakePMCall{Name: string(pm), Args: runtime},
				fakePMCall{Name: "npm", Args: []string{"view", "@types/react", "version"}},
			)
		})
	}
}

func TestRunPackageAliasRitMapsScopedVersionedAndAppliesFlags(t *testing.T) {
	tests := []struct {
		pm      PackageManager
		runtime []string
		dev     []string
	}{
		{
			pm:      PackageManagerBun,
			runtime: []string{"add", "--save-exact", "react@18", "--exact", "@scope/pkg@1.2.3", "@scope/plain", "zod"},
			dev:     []string{"add", "-d", "--save-exact", "--exact", "@types/react", "@types/scope__pkg", "@types/scope__plain", "@types/zod"},
		},
		{
			pm:      PackageManagerNPM,
			runtime: []string{"install", "--save-exact", "react@18", "--exact", "@scope/pkg@1.2.3", "@scope/plain", "zod"},
			dev:     []string{"install", "-D", "--save-exact", "--exact", "@types/react", "@types/scope__pkg", "@types/scope__plain", "@types/zod"},
		},
	}
	args := []string{"--save-exact", "react@18", "--exact", "@scope/pkg@1.2.3", "@scope/plain", "zod"}
	for _, tt := range tests {
		t.Run(string(tt.pm), func(t *testing.T) {
			f := newPackageOpFixture(t, tt.pm)
			ctx, _, errBuf := f.ctx("",
				"FAKE_VIEW_EXISTS=@types/scope__pkg @types/react @types/scope__plain @types/zod",
			)

			label, exitCode, err := RunPackageAlias(ctx, "rit", args)
			if err != nil {
				t.Fatalf("RunPackageAlias error: %v", err)
			}
			if label != "add" || exitCode != 0 {
				t.Errorf("label, exitCode = %q, %d, want add, 0", label, exitCode)
			}
			if errBuf.Len() != 0 {
				t.Errorf("stderr = %q, want empty", errBuf.String())
			}
			assertFakeCalls(t, f.logPath, f.packageDir,
				fakePMCall{Name: string(tt.pm), Args: tt.runtime},
				fakePMCall{Name: "npm", Args: []string{"view", "@types/react", "version"}},
				fakePMCall{Name: "npm", Args: []string{"view", "@types/scope__pkg", "version"}},
				fakePMCall{Name: "npm", Args: []string{"view", "@types/scope__plain", "version"}},
				fakePMCall{Name: "npm", Args: []string{"view", "@types/zod", "version"}},
				fakePMCall{Name: string(tt.pm), Args: tt.dev},
			)
		})
	}
}

func TestRunPackageAliasRitSkipsAtTypesPackages(t *testing.T) {
	for _, pm := range []PackageManager{PackageManagerBun, PackageManagerNPM} {
		t.Run(string(pm), func(t *testing.T) {
			f := newPackageOpFixture(t, pm)
			ctx, _, _ := f.ctx("", "FAKE_VIEW_EXISTS=@types/react")
			args := []string{"react", "@types/foo", "@types/bar@1.2"}

			label, exitCode, err := RunPackageAlias(ctx, "rit", args)
			if err != nil {
				t.Fatalf("RunPackageAlias error: %v", err)
			}
			if label != "add" || exitCode != 0 {
				t.Errorf("label, exitCode = %q, %d, want add, 0", label, exitCode)
			}
			runtime := append([]string{"install"}, args...)
			dev := []string{"install", "-D", "@types/react"}
			if pm == PackageManagerBun {
				runtime = append([]string{"add"}, args...)
				dev = []string{"add", "-d", "@types/react"}
			}
			assertFakeCalls(t, f.logPath, f.packageDir,
				fakePMCall{Name: string(pm), Args: runtime},
				fakePMCall{Name: "npm", Args: []string{"view", "@types/react", "version"}},
				fakePMCall{Name: string(pm), Args: dev},
			)
		})
	}
}

func TestRunPackageAliasRitFlagsOnlySkipsTypeChecks(t *testing.T) {
	tests := []struct {
		args []string
		bun  []string
		npm  []string
	}{
		{args: []string{"--help"}, bun: []string{"add", "--help"}, npm: []string{"install", "--help"}},
		{args: []string{"--exact"}, bun: []string{"add", "--exact"}, npm: []string{"install", "--exact"}},
	}
	for _, tc := range tests {
		for _, pm := range []PackageManager{PackageManagerBun, PackageManagerNPM} {
			t.Run(strings.Join(tc.args, " ")+"/"+string(pm), func(t *testing.T) {
				f := newPackageOpFixture(t, pm)
				ctx, _, _ := f.ctx("")

				label, exitCode, err := RunPackageAlias(ctx, "rit", tc.args)
				if err != nil {
					t.Fatalf("RunPackageAlias error: %v", err)
				}
				if label != "add" || exitCode != 0 {
					t.Errorf("label, exitCode = %q, %d, want add, 0", label, exitCode)
				}
				wantArgs := tc.npm
				if pm == PackageManagerBun {
					wantArgs = tc.bun
				}
				assertFakeCalls(t, f.logPath, f.packageDir, fakePMCall{
					Name: string(pm),
					Args: wantArgs,
				})
			})
		}
	}
}

func TestRunPackageAliasRitRuntimeFailureStopsBeforeViewAndDev(t *testing.T) {
	for _, pm := range []PackageManager{PackageManagerBun, PackageManagerNPM} {
		t.Run(string(pm), func(t *testing.T) {
			f := newPackageOpFixture(t, pm)
			ctx, _, errBuf := f.ctx("", "FAKE_VIEW_EXISTS=@types/react", "FAKE_EXIT=5")
			args := []string{"--exact", "react"}

			label, exitCode, err := RunPackageAlias(ctx, "rit", args)
			if err != nil {
				t.Fatalf("RunPackageAlias error: %v", err)
			}
			if label != "add" || exitCode != 5 {
				t.Errorf("label, exitCode = %q, %d, want add, 5", label, exitCode)
			}
			if errBuf.Len() != 0 {
				t.Errorf("stderr = %q, want empty", errBuf.String())
			}
			runtime := append([]string{"install"}, args...)
			if pm == PackageManagerBun {
				runtime = append([]string{"add"}, args...)
			}
			assertFakeCalls(t, f.logPath, f.packageDir, fakePMCall{
				Name: string(pm),
				Args: runtime,
			})
		})
	}
}

func TestRunPackageAliasRitDevFailureReturnsExitCode(t *testing.T) {
	for _, pm := range []PackageManager{PackageManagerBun, PackageManagerNPM} {
		t.Run(string(pm), func(t *testing.T) {
			f := newPackageOpFixture(t, pm)
			ctx, _, _ := f.ctx("", "FAKE_VIEW_EXISTS=@types/react", "FAKE_DEV_EXIT=9")

			label, exitCode, err := RunPackageAlias(ctx, "rit", []string{"react"})
			if err != nil {
				t.Fatalf("RunPackageAlias error: %v", err)
			}
			if label != "add" || exitCode != 9 {
				t.Errorf("label, exitCode = %q, %d, want add, 9", label, exitCode)
			}
			runtime := []string{"install", "react"}
			dev := []string{"install", "-D", "@types/react"}
			if pm == PackageManagerBun {
				runtime = []string{"add", "react"}
				dev = []string{"add", "-d", "@types/react"}
			}
			assertFakeCalls(t, f.logPath, f.packageDir,
				fakePMCall{Name: string(pm), Args: runtime},
				fakePMCall{Name: "npm", Args: []string{"view", "@types/react", "version"}},
				fakePMCall{Name: string(pm), Args: dev},
			)
		})
	}
}

func TestRunPackageAliasRitNeedsNPMOnlyWhenTypesChecked(t *testing.T) {
	setup := func(t *testing.T) (*packageOpFixture, RunContext) {
		t.Helper()
		packageDir := t.TempDir()
		writePackageJSON(t, packageDir, `{}`)
		writeTestFile(t, filepath.Join(packageDir, "bun.lock"), "", 0o644)
		binDir := t.TempDir()
		writeFakePackageManager(t, binDir, "bun")
		logPath := filepath.Join(t.TempDir(), "pm.log")
		ctx := RunContext{
			Dir: packageDir,
			Env: fakeEnv(binDir, "FAKE_LOG="+logPath),
		}
		return &packageOpFixture{t: t, packageDir: packageDir, binDir: binDir, logPath: logPath}, ctx
	}

	t.Run("needed for package", func(t *testing.T) {
		f, ctx := setup(t)
		var errBuf bytes.Buffer
		ctx.Stderr = &errBuf

		label, exitCode, err := RunPackageAlias(ctx, "rit", []string{"react"})
		if err == nil {
			t.Fatal("RunPackageAlias error = nil, want missing npm error")
		}
		if label != "" || exitCode != 0 {
			t.Errorf("label, exitCode = %q, %d, want empty, 0", label, exitCode)
		}
		var notFound *ExecNotFoundError
		if !errors.As(err, &notFound) {
			t.Errorf("error = %T %v, want wrapped *ExecNotFoundError", err, err)
		}
		if !strings.Contains(err.Error(), "npm") || !strings.Contains(err.Error(), "not found in PATH") {
			t.Errorf("error = %q, want npm not found in PATH", err)
		}
		assertFakeCalls(t, f.logPath, f.packageDir, fakePMCall{
			Name: "bun",
			Args: []string{"add", "react"},
		})
	})

	t.Run("flags only does not need npm", func(t *testing.T) {
		f, ctx := setup(t)

		label, exitCode, err := RunPackageAlias(ctx, "rit", []string{"--exact"})
		if err != nil {
			t.Fatalf("RunPackageAlias error: %v", err)
		}
		if label != "add" || exitCode != 0 {
			t.Errorf("label, exitCode = %q, %d, want add, 0", label, exitCode)
		}
		assertFakeCalls(t, f.logPath, f.packageDir, fakePMCall{
			Name: "bun",
			Args: []string{"add", "--exact"},
		})
	})

	t.Run("only @types package does not need npm", func(t *testing.T) {
		f, ctx := setup(t)

		label, exitCode, err := RunPackageAlias(ctx, "rit", []string{"@types/foo"})
		if err != nil {
			t.Fatalf("RunPackageAlias error: %v", err)
		}
		if label != "add" || exitCode != 0 {
			t.Errorf("label, exitCode = %q, %d, want add, 0", label, exitCode)
		}
		assertFakeCalls(t, f.logPath, f.packageDir, fakePMCall{
			Name: "bun",
			Args: []string{"add", "@types/foo"},
		})
	})
}

func TestRunPackageAliasRitDedupesTypes(t *testing.T) {
	for _, pm := range []PackageManager{PackageManagerBun, PackageManagerNPM} {
		t.Run(string(pm), func(t *testing.T) {
			f := newPackageOpFixture(t, pm)
			ctx, _, _ := f.ctx("", "FAKE_VIEW_EXISTS=@types/react")
			args := []string{"react", "react@18", "react"}

			label, exitCode, err := RunPackageAlias(ctx, "rit", args)
			if err != nil {
				t.Fatalf("RunPackageAlias error: %v", err)
			}
			if label != "add" || exitCode != 0 {
				t.Errorf("label, exitCode = %q, %d, want add, 0", label, exitCode)
			}
			runtime := append([]string{"install"}, args...)
			dev := []string{"install", "-D", "@types/react"}
			if pm == PackageManagerBun {
				runtime = append([]string{"add"}, args...)
				dev = []string{"add", "-d", "@types/react"}
			}
			assertFakeCalls(t, f.logPath, f.packageDir,
				fakePMCall{Name: string(pm), Args: runtime},
				fakePMCall{Name: "npm", Args: []string{"view", "@types/react", "version"}},
				fakePMCall{Name: string(pm), Args: dev},
			)
		})
	}
}

func TestRunPackageAliasRitDedupeNoticeOnce(t *testing.T) {
	f := newPackageOpFixture(t, PackageManagerBun)
	ctx, _, errBuf := f.ctx("")

	label, exitCode, err := RunPackageAlias(ctx, "rit", []string{"react", "react@18"})
	if err != nil {
		t.Fatalf("RunPackageAlias error: %v", err)
	}
	if label != "add" || exitCode != 0 {
		t.Errorf("label, exitCode = %q, %d, want add, 0", label, exitCode)
	}
	wantStderr := "r: no @types package for react; skipped\n"
	if errBuf.String() != wantStderr {
		t.Errorf("stderr = %q, want %q", errBuf.String(), wantStderr)
	}
	assertFakeCalls(t, f.logPath, f.packageDir,
		fakePMCall{Name: "bun", Args: []string{"add", "react", "react@18"}},
		fakePMCall{Name: "npm", Args: []string{"view", "@types/react", "version"}},
	)
}
