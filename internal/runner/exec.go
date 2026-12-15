package runner

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
)

type ExecNotFoundError struct{ Name string }

func (e *ExecNotFoundError) Error() string {
	return fmt.Sprintf("executable %q not found in PATH", e.Name)
}

func lookPathEnv(name string, env []string) (string, error) {
	if name == "" {
		return "", errors.New("executable name is empty")
	}
	if strings.ContainsRune(name, filepath.Separator) {
		return name, nil
	}
	pathValue := ""
	for _, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			pathValue = kv[len("PATH="):]
			break
		}
	}
	for _, dir := range filepath.SplitList(pathValue) {
		if dir == "" {
			continue
		}
		candidate := filepath.Join(dir, name)
		info, err := os.Stat(candidate)
		if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
			continue
		}
		return candidate, nil
	}
	return "", &ExecNotFoundError{Name: name}
}

func runCaptured(ctx RunContext, name string, args ...string) (stdout, stderr string, exitCode int, err error) {
	path, err := lookPathEnv(name, ctx.Env)
	if err != nil {
		return "", "", 0, err
	}
	cmd := exec.Command(path, args...)
	cmd.Dir = ctx.Dir
	cmd.Env = ctx.Env
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return outBuf.String(), errBuf.String(), waitExitCode(exitErr.ProcessState), nil
		}
		return outBuf.String(), errBuf.String(), 0, err
	}
	return outBuf.String(), errBuf.String(), 0, nil
}

func runStreaming(ctx RunContext, name string, args ...string) (int, error) {
	path, err := lookPathEnv(name, ctx.Env)
	if err != nil {
		return 0, err
	}
	cmd := exec.Command(path, args...)
	cmd.Dir = ctx.Dir
	cmd.Env = ctx.Env
	cmd.Stdin = ctx.Stdin
	cmd.Stdout = ctx.Stdout
	cmd.Stderr = ctx.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	if err := cmd.Start(); err != nil {
		return 0, err
	}
	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()
	for {
		select {
		case sig := <-sigCh:
			if sysSig, ok := sig.(syscall.Signal); ok {
				_ = syscall.Kill(-cmd.Process.Pid, sysSig)
			}
		case waitErr := <-waitCh:
			signal.Stop(sigCh)
			if waitErr != nil {
				var exitErr *exec.ExitError
				if errors.As(waitErr, &exitErr) {
					return waitExitCode(exitErr.ProcessState), nil
				}
				return 0, waitErr
			}
			return 0, nil
		}
	}
}

func waitExitCode(state *os.ProcessState) int {
	if ws, ok := state.Sys().(syscall.WaitStatus); ok {
		if ws.Signaled() {
			return 128 + int(ws.Signal())
		}
		if code := ws.ExitStatus(); code >= 0 {
			return code
		}
	}
	return state.ExitCode()
}
