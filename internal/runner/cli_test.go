package runner

import (
	"bytes"
	"strings"
	"testing"
)

func runForTest(t *testing.T, invoked string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = Run(invoked, args, t.TempDir(), nil, strings.NewReader(""), &out, &errOut)
	return code, out.String(), errOut.String()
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

func TestRunPlaceholderInvocations(t *testing.T) {
	tests := []struct {
		invoked string
		args    []string
	}{
		{"r", nil},
		{"r", []string{"build"}},
		{"r", []string{"--list"}},
		{"rr", []string{"dev"}},
		{"rt", nil},
		{"rb", []string{"--fast"}},
		{"ri", []string{"lodash"}},
		{"rid", []string{"typescript"}},
		{"rit", []string{"zod"}},
		{"ru", []string{"lodash"}},
	}
	for _, tt := range tests {
		name := tt.invoked
		if len(tt.args) > 0 {
			name += " " + strings.Join(tt.args, " ")
		}
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := runForTest(t, tt.invoked, tt.args...)
			if code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if stderr != "r: not implemented\n" {
				t.Errorf("stderr = %q, want %q", stderr, "r: not implemented\n")
			}
		})
	}
}
