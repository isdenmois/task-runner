package runner

import (
	"fmt"
	"path/filepath"
	"strings"
)

func RunPackageAlias(ctx RunContext, alias string, args []string) (string, int, error) {
	if err := validatePackageAlias(alias, args); err != nil {
		return "", 0, err
	}
	packageDir, err := FindNearestPackageJSON(ctx.Dir)
	if err != nil {
		return "", 0, err
	}
	pkg, err := readPackageJSON(filepath.Join(packageDir, "package.json"))
	if err != nil {
		return "", 0, err
	}
	pm := detectPackageManager(packageDir, pkg)
	pmPath, err := lookPathEnv(string(pm), ctx.Env)
	if err != nil {
		return "", 0, fmt.Errorf("package manager %q: %w", pm, err)
	}
	childCtx := ctx
	childCtx.Dir = packageDir

	switch alias {
	case "ri":
		return runRI(childCtx, pm, pmPath, args)
	case "rid":
		return runRID(childCtx, pm, pmPath, args)
	case "rit":
		return runRIT(ctx, childCtx, pm, pmPath, args)
	case "ru":
		return runRU(childCtx, pm, pmPath, args)
	}
	return "", 0, fmt.Errorf("unknown package alias %q", alias)
}

func validatePackageAlias(alias string, args []string) error {
	switch alias {
	case "ri":
		return nil
	case "rid", "rit", "ru":
		if len(args) == 0 {
			return fmt.Errorf("%s requires at least one package or flag", alias)
		}
		return nil
	default:
		return fmt.Errorf("unknown package alias %q", alias)
	}
}

func allArgsAreFlags(args []string) bool {
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			return false
		}
	}
	return true
}

func pmArgv(pm PackageManager, bunArgs, npmArgs, rest []string) []string {
	base := npmArgs
	if pm == PackageManagerBun {
		base = bunArgs
	}
	argv := make([]string, 0, len(base)+len(rest))
	argv = append(argv, base...)
	argv = append(argv, rest...)
	return argv
}

func runPackageManagerCommand(ctx RunContext, label string, pmPath string, argv []string) (string, int, error) {
	exitCode, err := runStreaming(ctx, pmPath, argv...)
	if err != nil {
		return "", 0, err
	}
	return label, exitCode, nil
}

func runRI(ctx RunContext, pm PackageManager, pmPath string, args []string) (string, int, error) {
	if allArgsAreFlags(args) {
		argv := pmArgv(pm, []string{"install"}, []string{"install"}, args)
		return runPackageManagerCommand(ctx, "install", pmPath, argv)
	}
	argv := pmArgv(pm, []string{"add"}, []string{"install"}, args)
	return runPackageManagerCommand(ctx, "add", pmPath, argv)
}

func runRID(ctx RunContext, pm PackageManager, pmPath string, args []string) (string, int, error) {
	argv := pmArgv(pm, []string{"add", "-d"}, []string{"install", "-D"}, args)
	return runPackageManagerCommand(ctx, "add dev", pmPath, argv)
}

func runRU(ctx RunContext, pm PackageManager, pmPath string, args []string) (string, int, error) {
	argv := pmArgv(pm, []string{"remove"}, []string{"uninstall"}, args)
	return runPackageManagerCommand(ctx, "remove", pmPath, argv)
}

func runRIT(ctx RunContext, childCtx RunContext, pm PackageManager, pmPath string, args []string) (string, int, error) {
	runtimeArgv := pmArgv(pm, []string{"add"}, []string{"install"}, args)
	exitCode, err := runStreaming(childCtx, pmPath, runtimeArgv...)
	if err != nil {
		return "", 0, err
	}
	if exitCode != 0 {
		return "add", exitCode, nil
	}

	flags, packages := splitFlagsAndPackages(args)
	if len(packages) == 0 {
		return "add", 0, nil
	}
	typesToAdd, err := collectTypePackages(ctx, childCtx, packages)
	if err != nil {
		return "", 0, err
	}
	if len(typesToAdd) == 0 {
		return "add", 0, nil
	}

	devArgs := make([]string, 0, len(flags)+len(typesToAdd))
	devArgs = append(devArgs, flags...)
	devArgs = append(devArgs, typesToAdd...)
	devArgv := pmArgv(pm, []string{"add", "-d"}, []string{"install", "-D"}, devArgs)
	devExitCode, err := runStreaming(childCtx, pmPath, devArgv...)
	if err != nil {
		return "", 0, err
	}
	return "add", devExitCode, nil
}

func splitFlagsAndPackages(args []string) (flags, packages []string) {
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			flags = append(flags, arg)
		} else {
			packages = append(packages, arg)
		}
	}
	return flags, packages
}

type typeCandidate struct {
	typeName string
	base     string
}

func collectTypePackages(ctx RunContext, childCtx RunContext, packages []string) ([]string, error) {
	var candidates []typeCandidate
	seen := make(map[string]bool)
	for _, spec := range packages {
		typeName, base, skip := mapTypePackage(spec)
		if skip || seen[typeName] {
			continue
		}
		seen[typeName] = true
		candidates = append(candidates, typeCandidate{typeName: typeName, base: base})
	}
	if len(candidates) == 0 {
		return nil, nil
	}

	npmPath, err := lookPathEnv("npm", childCtx.Env)
	if err != nil {
		return nil, fmt.Errorf("checking @types packages requires npm: %w", err)
	}

	var typesToAdd []string
	for _, candidate := range candidates {
		stdout, stderr, exitCode, err := runCaptured(childCtx, npmPath, "view", candidate.typeName, "version")
		if err != nil {
			return nil, err
		}
		if exitCode == 0 {
			typesToAdd = append(typesToAdd, candidate.typeName)
			continue
		}
		output := stdout + "\n" + stderr
		lower := strings.ToLower(output)
		if strings.Contains(lower, "404") || strings.Contains(lower, "e404") || strings.Contains(lower, "not found") {
			fmt.Fprintf(ctx.Stderr, "r: no @types package for %s; skipped\n", candidate.base)
			continue
		}
		return nil, fmt.Errorf("npm view %s version failed (exit %d): %s", candidate.typeName, exitCode, strings.TrimSpace(output))
	}
	return typesToAdd, nil
}

func mapTypePackage(spec string) (typeName, base string, skip bool) {
	base = spec
	if i := strings.LastIndex(spec, "@"); i > 0 {
		base = spec[:i]
	}
	if base == "" || strings.HasPrefix(base, "@types/") {
		return "", base, true
	}
	if base[0] == '@' {
		name := strings.TrimPrefix(base, "@")
		name = strings.Replace(name, "/", "__", 1)
		return "@types/" + name, base, false
	}
	return "@types/" + base, base, false
}
