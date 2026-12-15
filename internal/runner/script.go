package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func executePackageScript(ctx RunContext, packageDir, name string, args []string) (int, error) {
	pkgPath := filepath.Join(packageDir, "package.json")
	pkg, err := readPackageJSON(pkgPath)
	if err != nil {
		return 0, err
	}
	mainBody, ok := pkg.Scripts[name]
	if !ok {
		return 0, fmt.Errorf("script %q not found in %s", name, pkgPath)
	}

	type scriptStep struct {
		name    string
		command string
	}
	var steps []scriptStep
	if pre, exists := pkg.Scripts["pre"+name]; exists {
		steps = append(steps, scriptStep{name: "pre" + name, command: RewriteScriptBody(pre)})
	}
	mainCommand := RewriteScriptBody(mainBody)
	for _, arg := range args {
		mainCommand += " " + shellQuote(arg)
	}
	steps = append(steps, scriptStep{name: name, command: mainCommand})
	if post, exists := pkg.Scripts["post"+name]; exists {
		steps = append(steps, scriptStep{name: "post" + name, command: RewriteScriptBody(post)})
	}

	stepCtx := ctx
	stepCtx.Dir = packageDir
	stepCtx.Env = prependNodeModulesBin(ctx.Env, packageDir)
	invoked := ctx.Invoked
	if invoked == "" {
		invoked = "r"
	}
	for _, step := range steps {
		fmt.Fprintf(stepCtx.Stderr, "%s: %s: %s\n", invoked, step.name, step.command)
		exitCode, err := runStreaming(stepCtx, "/bin/sh", "-c", step.command)
		if err != nil {
			return 0, err
		}
		if exitCode != 0 {
			return exitCode, nil
		}
	}
	return 0, nil
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func prependNodeModulesBin(env []string, dir string) []string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = filepath.Clean(dir)
	}
	var bins []string
	for current := abs; ; {
		bins = append(bins, filepath.Join(current, "node_modules", ".bin"))
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		current = parent
	}
	sep := string(os.PathListSeparator)
	prepended := strings.Join(bins, sep)

	out := append([]string(nil), env...)
	for i, kv := range out {
		if strings.HasPrefix(kv, "PATH=") {
			existing := kv[len("PATH="):]
			newPath := prepended
			if existing != "" {
				newPath = prepended + sep + existing
			}
			out[i] = "PATH=" + newPath
			return out
		}
	}
	return append(out, "PATH="+prepended)
}
