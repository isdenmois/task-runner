package runner

import (
	"fmt"
	"strings"
)

var completionCommands = []string{"r", "rr", "rt", "rb", "ri", "rid", "rit", "ru"}

// FishCompletionScript returns the fish completion script for one command, or
// the combined script for all commands when command is empty.
func FishCompletionScript(command string) (string, error) {
	if command == "" {
		scripts := make([]string, 0, len(completionCommands))
		for _, cmd := range completionCommands {
			script, err := fishCommandCompletionScript(cmd)
			if err != nil {
				return "", err
			}
			scripts = append(scripts, script)
		}
		return strings.Join(scripts, "\n"), nil
	}
	return fishCommandCompletionScript(command)
}

func fishCommandCompletionScript(command string) (string, error) {
	switch command {
	case "r":
		return `function __fish_r_list_tasks
    r --list-tasks 2>/dev/null
end

complete -c r -f -n 'test (count (commandline -opc)) -eq 1' -a '(__fish_r_list_tasks)'
complete -c r -f -n 'test (count (commandline -opc)) -eq 1' -a '--help --list --version completions'
complete -c r -f -n '__fish_seen_subcommand_from completions' -a 'fish'
`, nil
	case "rr", "rt", "rb":
		helper := "__fish_" + command + "_list_tasks"
		return fmt.Sprintf(`function %s
    r --list-tasks 2>/dev/null
end

complete -c %s -f -n 'test (count (commandline -opc)) -eq 1' -a '(%s)'
`, helper, command, helper), nil
	case "ru":
		return `function __fish_ru_list_deps
    r --list-deps 2>/dev/null
end

complete -c ru -f -n 'test (count (commandline -opc)) -eq 1' -a '(__fish_ru_list_deps)'
`, nil
	case "ri", "rid", "rit":
		return fmt.Sprintf("complete -c %s -f\n", command), nil
	default:
		return "", fmt.Errorf("unknown completion command %q", command)
	}
}
