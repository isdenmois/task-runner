package runner

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var completionCommandNames = []string{"r", "rr", "rt", "rb", "ri", "rid", "rit", "ru"}

func completionRegistrations(t *testing.T, script string) []string {
	t.Helper()
	re := regexp.MustCompile(`(?m)\bcomplete\s+-c\s+(\S+)`)
	matches := re.FindAllStringSubmatch(script, -1)
	names := make([]string, 0, len(matches))
	for _, match := range matches {
		names = append(names, match[1])
	}
	return names
}

func assertRegistersOnly(t *testing.T, script, want string) {
	t.Helper()
	names := completionRegistrations(t, script)
	if len(names) == 0 {
		t.Fatalf("script has no complete -c registrations:\n%s", script)
	}
	for _, name := range names {
		if name != want {
			t.Errorf("script registers completion for %q, want only %q:\n%s", name, want, script)
		}
	}
}

func TestFishCompletionScriptPerCommand(t *testing.T) {
	t.Run("r", func(t *testing.T) {
		script, err := FishCompletionScript("r")
		if err != nil {
			t.Fatalf("FishCompletionScript(r) error: %v", err)
		}
		assertRegistersOnly(t, script, "r")
		for _, want := range []string{
			"--list-tasks", "--help", "--list", "--version",
			"test (count (commandline -opc)) -eq 1",
			"__fish_seen_subcommand_from completions",
		} {
			if !strings.Contains(script, want) {
				t.Errorf("r script missing %q:\n%s", want, script)
			}
		}
		if strings.Contains(script, "--list-deps") {
			t.Errorf("r script mentions --list-deps:\n%s", script)
		}
		if strings.Contains(script, "'--help --list --version completions'") {
			t.Errorf("r script should omit the built-in completions candidate:\n%s", script)
		}
	})

	for _, cmd := range []string{"rr", "rt", "rb"} {
		t.Run(cmd, func(t *testing.T) {
			script, err := FishCompletionScript(cmd)
			if err != nil {
				t.Fatalf("FishCompletionScript(%s) error: %v", cmd, err)
			}
			assertRegistersOnly(t, script, cmd)
			if !strings.Contains(script, "--list-tasks") {
				t.Errorf("%s script missing --list-tasks:\n%s", cmd, script)
			}
			if !strings.Contains(script, "function ") {
				t.Errorf("%s script missing self-contained helper function:\n%s", cmd, script)
			}
			withoutListTasks := strings.ReplaceAll(script, "--list-tasks", "")
			for _, flag := range []string{"--help", "--list", "--version", "completions"} {
				if strings.Contains(withoutListTasks, flag) {
					t.Errorf("%s script should not offer utility flag %q:\n%s", cmd, flag, script)
				}
			}
			if strings.Contains(script, "complete -c") && !strings.Contains(script, "test (count (commandline -opc)) -eq 1") {
				t.Errorf("%s script does not complete only the first argument:\n%s", cmd, script)
			}
		})
	}

	t.Run("ru", func(t *testing.T) {
		script, err := FishCompletionScript("ru")
		if err != nil {
			t.Fatalf("FishCompletionScript(ru) error: %v", err)
		}
		assertRegistersOnly(t, script, "ru")
		if !strings.Contains(script, "--list-deps") {
			t.Errorf("ru script missing --list-deps:\n%s", script)
		}
		if strings.Contains(script, "--list-tasks") {
			t.Errorf("ru script mentions --list-tasks:\n%s", script)
		}
		if !strings.Contains(script, "function ") {
			t.Errorf("ru script missing self-contained helper function:\n%s", script)
		}
	})

	for _, cmd := range []string{"ri", "rid", "rit"} {
		t.Run(cmd, func(t *testing.T) {
			script, err := FishCompletionScript(cmd)
			if err != nil {
				t.Fatalf("FishCompletionScript(%s) error: %v", cmd, err)
			}
			assertRegistersOnly(t, script, cmd)
			if !strings.Contains(script, "complete -c "+cmd+" -f") {
				t.Errorf("%s script must disable file completion with -f:\n%s", cmd, script)
			}
			for _, unwanted := range []string{"--list-tasks", "--list-deps", " -a ", " -n ", "function "} {
				if strings.Contains(script, unwanted) {
					t.Errorf("%s script should offer nothing; found %q:\n%s", cmd, unwanted, script)
				}
			}
		})
	}
}

func TestFishCompletionScriptCombinedContainsAllUniqueHelpers(t *testing.T) {
	combined, err := FishCompletionScript("")
	if err != nil {
		t.Fatalf("FishCompletionScript(\"\") error: %v", err)
	}
	registered := map[string]int{}
	for _, name := range completionRegistrations(t, combined) {
		registered[name]++
	}
	for _, cmd := range completionCommandNames {
		script, err := FishCompletionScript(cmd)
		if err != nil {
			t.Fatalf("FishCompletionScript(%s) error: %v", cmd, err)
		}
		if !strings.Contains(combined, script) {
			t.Errorf("combined script missing per-command script for %s", cmd)
		}
		if registered[cmd] == 0 {
			t.Errorf("combined script has no completions registered for %s", cmd)
		}
	}
	if len(registered) != len(completionCommandNames) {
		t.Errorf("combined script registers completions for %v, want only %v", registered, completionCommandNames)
	}

	defRe := regexp.MustCompile(`(?m)^function\s+([A-Za-z0-9_]+)`)
	defs := defRe.FindAllStringSubmatch(combined, -1)
	seen := map[string]bool{}
	for _, def := range defs {
		name := def[1]
		if seen[name] {
			t.Errorf("combined script defines helper %q more than once", name)
		}
		seen[name] = true
	}
	if len(seen) == 0 {
		t.Errorf("combined script defines no helper functions:\n%s", combined)
	}
}

func TestFishCompletionScriptUnknownCommandErrors(t *testing.T) {
	for _, cmd := range []string{"bash", "fish", "bogus", "R"} {
		t.Run(cmd, func(t *testing.T) {
			script, err := FishCompletionScript(cmd)
			if err == nil {
				t.Fatalf("FishCompletionScript(%q) = %q, want error", cmd, script)
			}
			if script != "" {
				t.Errorf("script = %q, want empty on error", script)
			}
		})
	}
}

func writeFakeRForCompletions(t *testing.T) string {
	t.Helper()
	binDir := t.TempDir()
	writeFakeBinary(t, binDir, "r", `if [ "$1" = "--list-tasks" ]; then
printf 'test\tRun tests\nbuild\techo b\n'
exit 0
fi
if [ "$1" = "--list-deps" ]; then
printf 'react\nzod\n'
exit 0
fi
exit 1
`)
	return binDir
}

func fishSingleQuote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `'`, `\'`)
	return "'" + s + "'"
}

func fishTestEnv(t *testing.T, binDir string) []string {
	t.Helper()
	path := binDir
	if processPath := os.Getenv("PATH"); processPath != "" {
		path += string(os.PathListSeparator) + processPath
	}
	home := t.TempDir()
	return []string{
		"PATH=" + path,
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"XDG_DATA_HOME=" + filepath.Join(home, ".local", "share"),
	}
}

func runFishCompletions(t *testing.T, fishPath, binDir, script, input string) string {
	t.Helper()
	scriptPath := filepath.Join(t.TempDir(), "completions.fish")
	if err := os.WriteFile(scriptPath, []byte(script), 0o644); err != nil {
		t.Fatalf("write script: %v", err)
	}
	commandText := fmt.Sprintf("source %s; complete -C%s", fishSingleQuote(scriptPath), fishSingleQuote(input))
	cmd := exec.Command(fishPath, "-c", commandText)
	cmd.Env = fishTestEnv(t, binDir)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("fish command %q failed: %v; stderr: %s", commandText, err, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("fish command %q wrote stderr: %s", commandText, stderr.String())
	}
	return stdout.String()
}

func loadFishScript(t *testing.T, fishPath, binDir, script string) {
	t.Helper()
	scriptPath := filepath.Join(t.TempDir(), "completions.fish")
	if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}
	cmd := exec.Command(fishPath, "-c", "source "+fishSingleQuote(scriptPath))
	cmd.Env = fishTestEnv(t, binDir)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("sourcing script failed: %v; stderr: %s", err, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("sourcing script wrote stderr: %s", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Errorf("sourcing script wrote stdout: %s", stdout.String())
	}
}

func TestFishCompletionScriptsIntegrationWithFish(t *testing.T) {
	fishPath, err := exec.LookPath("fish")
	if err != nil {
		t.Skip("fish not found in PATH")
	}
	binDir := writeFakeRForCompletions(t)

	combined, err := FishCompletionScript("")
	if err != nil {
		t.Fatalf("FishCompletionScript(\"\") error: %v", err)
	}
	loadFishScript(t, fishPath, binDir, combined)
	for _, cmd := range completionCommandNames {
		script, err := FishCompletionScript(cmd)
		if err != nil {
			t.Fatalf("FishCompletionScript(%s) error: %v", cmd, err)
		}
		loadFishScript(t, fishPath, binDir, script)

		output := runFishCompletions(t, fishPath, binDir, script, cmd+" ")
		checkCompletionOutput(t, cmd, output)
		combinedOutput := runFishCompletions(t, fishPath, binDir, combined, cmd+" ")
		checkCompletionOutput(t, cmd, combinedOutput)
	}

	rScript, err := FishCompletionScript("r")
	if err != nil {
		t.Fatalf("FishCompletionScript(r) error: %v", err)
	}
	for label, script := range map[string]string{"per-command": rScript, "combined": combined} {
		completionsOut := runFishCompletions(t, fishPath, binDir, script, "r completions ")
		if !strings.Contains(completionsOut, "fish") {
			t.Errorf("%s script: r completions output = %q, want fish", label, completionsOut)
		}
	}
	// Combined script must still complete each command, not just r.
	for _, cmd := range []string{"rr", "rt", "rb"} {
		out := runFishCompletions(t, fishPath, binDir, combined, cmd+" ")
		if !strings.Contains(out, "test\tRun tests") || !strings.Contains(out, "build") {
			t.Errorf("combined script: %s output = %q, want tasks", cmd, out)
		}
	}
	ruOut := runFishCompletions(t, fishPath, binDir, combined, "ru ")
	if !strings.Contains(ruOut, "react") || !strings.Contains(ruOut, "zod") {
		t.Errorf("combined script: ru output = %q, want react and zod", ruOut)
	}
}

func checkCompletionOutput(t *testing.T, cmd, output string) {
	t.Helper()
	switch cmd {
	case "r":
		for _, want := range []string{"test\tRun tests", "build\techo b", "--help", "--list", "--version"} {
			if !strings.Contains(output, want) {
				t.Errorf("r completion output = %q, want %q", output, want)
			}
		}
		if strings.Contains(output, "completions") {
			t.Errorf("r completion output = %q, must not offer %q", output, "completions")
		}
	case "rr", "rt", "rb":
		for _, want := range []string{"test\tRun tests", "build\techo b"} {
			if !strings.Contains(output, want) {
				t.Errorf("%s completion output = %q, want %q", cmd, output, want)
			}
		}
		for _, unwanted := range []string{"--help", "--list", "--version", "completions"} {
			if strings.Contains(output, unwanted) {
				t.Errorf("%s completion output = %q, must not offer %q", cmd, output, unwanted)
			}
		}
	case "ru":
		for _, want := range []string{"react", "zod"} {
			if !strings.Contains(output, want) {
				t.Errorf("ru completion output = %q, want %q", output, want)
			}
		}
	case "ri", "rid", "rit":
		if strings.TrimSpace(output) != "" {
			t.Errorf("%s completion output = %q, want no completions", cmd, output)
		}
	default:
		t.Fatalf("unexpected command %q", cmd)
	}
}
