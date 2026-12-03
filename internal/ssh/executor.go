// Package ssh — executor.go builds the final SSH argv and execs the real ssh binary.
package ssh

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"github.com/thereisnotime/sshroute/internal/config"
)

// SSHConnectFailure is the exit code ssh returns when the connection itself fails
// (timeout, refused, unreachable). Used to distinguish retryable failures from
// remote-command exits or auth failures.
const SSHConnectFailure = 255

// RealSSH is the path to the system SSH binary used for all exec/run calls.
// It defaults to /usr/bin/ssh but is overridden at startup by ResolveSSHBinary.
var RealSSH = "/usr/bin/ssh"

// ResolveSSHBinary returns the path to the real ssh binary using the following priority:
//  1. SSHROUTE_SSH environment variable
//  2. cfg.SSHBinary (from config file field ssh_binary)
//  3. exec.LookPath("ssh"), skipping sshroute's own binary to prevent infinite recursion
//  4. /usr/bin/ssh as last resort
func ResolveSSHBinary(cfg *config.Config) string {
	if v := os.Getenv("SSHROUTE_SSH"); v != "" {
		return v
	}
	if cfg != nil && cfg.SSHBinary != "" {
		return cfg.SSHBinary
	}
	if path, err := exec.LookPath("ssh"); err == nil && !sameFile(path, os.Args[0]) {
		return path
	}
	return "/usr/bin/ssh"
}

func sameFile(a, b string) bool {
	ai, err := os.Stat(a)
	if err != nil {
		return false
	}
	bi, err := os.Stat(b) // #nosec G703 -- b is always os.Args[0] (our own binary path), not user-controlled input
	if err != nil {
		return false
	}
	return os.SameFile(ai, bi)
}

// expandTilde replaces a leading ~ with the current user's home directory.
func expandTilde(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") {
		u, err := user.Current()
		if err != nil {
			return path
		}
		return filepath.Join(u.HomeDir, path[1:])
	}
	return path
}

// BuildArgv constructs the final argv slice from resolved params and remaining args.
//
// Order of arguments:
//
//	argv[0]  = RealSSH
//	-p <port>          (if Port != 0)
//	-i <key>           (if Key != "", ~ expanded)
//	-l <user>          (params.User preferred; parsed.User used as fallback)
//	-o Key=Value ...   (Options entries, sorted for determinism)
//	-J <jump>          (if Jump != "")
//	<params.Host>
//	<parsed.Remaining...>
func BuildArgv(params config.SSHParams, parsed ParsedArgs) []string {
	argv := []string{RealSSH}

	if params.Port != 0 {
		argv = append(argv, "-p", fmt.Sprintf("%d", params.Port))
	}

	if params.Key != "" {
		argv = append(argv, "-i", expandTilde(params.Key))
	}

	resolvedUser := params.User
	if resolvedUser == "" {
		resolvedUser = parsed.User
	}
	if resolvedUser != "" {
		argv = append(argv, "-l", resolvedUser)
	}

	if len(params.Options) > 0 {
		keys := make([]string, 0, len(params.Options))
		for k := range params.Options {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			argv = append(argv, "-o", k+"="+params.Options[k])
		}
	}

	if params.ResolvedJump != nil {
		argv = append(argv, "-o", "ProxyCommand="+buildProxyCommand(params.ResolvedJump, JumpMux))
	} else if params.Jump != "" {
		argv = append(argv, "-J", params.Jump)
	}

	argv = append(argv, params.Host)
	argv = append(argv, parsed.Remaining...)

	return argv
}

// buildProxyCommand constructs an ssh ProxyCommand string from resolved jump params.
// mux adds connection sharing to this hop only: nested hops sit inside another
// ProxyCommand string, where the %%C escaping would need another level.
func buildProxyCommand(jump *config.SSHParams, mux JumpMuxSettings) string {
	parts := []string{RealSSH}
	parts = append(parts, jumpMuxArgs(mux)...)
	if jump.Key != "" {
		parts = append(parts, "-i", expandTilde(jump.Key))
	}
	if jump.Port != 0 {
		parts = append(parts, "-p", fmt.Sprintf("%d", jump.Port))
	}
	if jump.ResolvedJump != nil {
		nested := buildProxyCommand(jump.ResolvedJump, JumpMuxSettings{})
		parts = append(parts, "-o", fmt.Sprintf("ProxyCommand=%s", nested))
	} else if jump.Jump != "" {
		parts = append(parts, "-J", jump.Jump)
	}
	parts = append(parts, "-W", "%h:%p")
	host := jump.Host
	if jump.User != "" {
		host = jump.User + "@" + host
	}
	parts = append(parts, host)
	return strings.Join(parts, " ")
}

// Exec replaces the current process with ssh using the given argv.
// On success this function never returns; the current process is replaced entirely.
func Exec(argv []string) error {
	if err := syscall.Exec(RealSSH, argv, os.Environ()); err != nil { // #nosec G204 -- RealSSH is resolved from trusted sources: env var, config, or LookPath
		return fmt.Errorf("exec %s: %w", RealSSH, err)
	}
	// Unreachable — syscall.Exec replaces the process image.
	return nil
}

// Run executes ssh as a subprocess (keeping sshroute alive) and returns its exit code.
// stdin/stdout/stderr are inherited from the parent. Use this for fallback retry logic.
func Run(argv []string) (int, error) {
	cmd := exec.Command(argv[0], argv[1:]...) // #nosec G204 -- argv[0] is RealSSH, resolved from trusted sources
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode(), nil
		}
		return -1, err
	}
	return 0, nil
}

// DryRun prints the resolved command to stdout without executing it.
func DryRun(argv []string) {
	fmt.Println("[dry-run] " + strings.Join(argv, " "))
}
