// Package ssh — jumpmux.go shares one ssh connection per jump route.
package ssh

import (
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/thereisnotime/sshroute/internal/config"
)

// JumpMuxSettings is the resolved jump connection sharing setup.
type JumpMuxSettings struct {
	Enabled bool
	Persist string // ssh ControlPersist value
	Dir     string // directory for the control sockets, already expanded
}

// JumpMux is applied to the jump hop of every ProxyCommand BuildArgv builds. It is
// off until ResolveJumpMux sets it at startup, so library callers and tests keep the
// plain ProxyCommand.
var JumpMux JumpMuxSettings

// DefaultJumpMuxPersist keeps an idle shared jump connection around this long.
const DefaultJumpMuxPersist = "10m"

// maxSocketPath is the shortest sun_path limit of the platforms we build for (macOS
// 104, Linux 108), minus the NUL. ssh refuses a longer ControlPath outright.
const maxSocketPath = 103

// muxSocketName is the socket file name; ssh expands %C to a 40-character hash of
// the local host, remote host, port, user and ProxyJump, so every jump route gets
// its own connection. It is written %%C because the outer ssh expands the
// ProxyCommand string once (turning %% into %) before running it.
const muxSocketName = "sshroute-%%C"

// ResolveJumpMux works out the jump connection sharing settings from the config and
// the SSHROUTE_JUMP_MUX environment variable (0/false/off/no turns it off). It turns
// sharing off, with a debug log, when the socket directory is unusable.
func ResolveJumpMux(cfg *config.Config) JumpMuxSettings {
	var jc config.JumpMuxConfig
	if cfg != nil {
		jc = cfg.JumpMux
	}
	s := JumpMuxSettings{Enabled: jc.Enabled == nil || *jc.Enabled, Persist: jc.Persist, Dir: jc.Dir}
	switch strings.ToLower(os.Getenv("SSHROUTE_JUMP_MUX")) {
	case "0", "false", "off", "no":
		s.Enabled = false
	}
	if !s.Enabled {
		return s
	}
	if s.Persist == "" {
		s.Persist = DefaultJumpMuxPersist
	}
	if s.Dir == "" {
		s.Dir = "~/.ssh"
	}
	s.Dir = strings.TrimRight(expandTilde(s.Dir), "/")
	if err := checkMuxDir(s.Dir, s.Persist); err != nil {
		slog.Debug("jump mux: disabled", "error", err)
		s.Enabled = false
	}
	return s
}

func checkMuxDir(dir, persist string) error {
	// The ProxyCommand runs through /bin/sh unquoted, so keep the values to plain words.
	if strings.ContainsAny(dir, " \t\n'\"\\$`;&|<>()*?%") || strings.ContainsAny(persist, " \t\n'\"\\$`;&|<>()*?%") {
		return fmt.Errorf("jump_mux dir/persist must not contain spaces or shell characters: %q %q", dir, persist)
	}
	if l := len(dir) + 1 + len("sshroute-") + 40; l > maxSocketPath {
		return fmt.Errorf("control socket path in %s would be %d bytes, over the %d byte limit", dir, l, maxSocketPath)
	}
	if fi, err := os.Stat(dir); err != nil {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("creating %s: %w", dir, err)
		}
	} else if !fi.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	return nil
}

// jumpMuxArgs returns the extra ssh arguments for a jump hop: share one connection
// per route (the first caller becomes the master and stays for Persist after the
// last client leaves), and keepalives so a dead shared connection is noticed and
// replaced instead of hanging every client that reuses it.
func jumpMuxArgs(s JumpMuxSettings) []string {
	if !s.Enabled {
		return nil
	}
	return []string{
		"-o", "ControlMaster=auto",
		"-o", "ControlPersist=" + s.Persist,
		"-o", "ControlPath=" + s.Dir + "/" + muxSocketName,
		"-o", "ServerAliveInterval=15",
		"-o", "ServerAliveCountMax=3",
	}
}
