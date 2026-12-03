package ssh

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/thereisnotime/sshroute/internal/config"
)

func TestResolveJumpMux(t *testing.T) {
	t.Run("on by default with a socket dir under ~/.ssh", func(t *testing.T) {
		t.Setenv("SSHROUTE_JUMP_MUX", "")
		s := ResolveJumpMux(&config.Config{})
		if !s.Enabled {
			t.Fatal("jump mux should be on by default")
		}
		if s.Persist != DefaultJumpMuxPersist {
			t.Errorf("persist = %q, want %q", s.Persist, DefaultJumpMuxPersist)
		}
		if want := expandTilde("~/.ssh"); s.Dir != want {
			t.Errorf("dir = %q, want %q", s.Dir, want)
		}
	})

	t.Run("env turns it off", func(t *testing.T) {
		t.Setenv("SSHROUTE_JUMP_MUX", "off")
		if ResolveJumpMux(&config.Config{}).Enabled {
			t.Fatal("SSHROUTE_JUMP_MUX=off should disable it")
		}
	})

	t.Run("config turns it off", func(t *testing.T) {
		t.Setenv("SSHROUTE_JUMP_MUX", "")
		off := false
		if ResolveJumpMux(&config.Config{JumpMux: config.JumpMuxConfig{Enabled: &off}}).Enabled {
			t.Fatal("jump_mux.enabled: false should disable it")
		}
	})

	t.Run("a socket dir too long for sun_path disables it", func(t *testing.T) {
		t.Setenv("SSHROUTE_JUMP_MUX", "")
		dir := filepath.Join(t.TempDir(), strings.Repeat("d", 80))
		if ResolveJumpMux(&config.Config{JumpMux: config.JumpMuxConfig{Dir: dir}}).Enabled {
			t.Fatal("an over-long socket path should disable the mux instead of breaking ssh")
		}
	})

	t.Run("shell characters disable it", func(t *testing.T) {
		t.Setenv("SSHROUTE_JUMP_MUX", "")
		dir := filepath.Join(t.TempDir(), "a b")
		if ResolveJumpMux(&config.Config{JumpMux: config.JumpMuxConfig{Dir: dir}}).Enabled {
			t.Fatal("a dir with a space would split the unquoted ProxyCommand")
		}
	})
}

func TestBuildArgvJumpMux(t *testing.T) {
	old := JumpMux
	t.Cleanup(func() { JumpMux = old })

	inner := &config.SSHParams{Host: "inner.example", Port: 2200, User: "bob"}
	jump := &config.SSHParams{Host: "gw.example", Port: 4034, User: "alice", ResolvedJump: inner}
	params := config.SSHParams{Host: "10.0.0.5", Port: 8022, User: "u0", ResolvedJump: jump}

	JumpMux = JumpMuxSettings{}
	plain := strings.Join(BuildArgv(params, ParsedArgs{}), " ")
	if strings.Contains(plain, "ControlMaster") {
		t.Fatalf("mux off must not add ControlMaster: %s", plain)
	}

	JumpMux = JumpMuxSettings{Enabled: true, Persist: "10m", Dir: "/home/u/.ssh"}
	argv := BuildArgv(params, ParsedArgs{})
	var proxy string
	for _, a := range argv {
		if strings.HasPrefix(a, "ProxyCommand=") {
			proxy = a
		}
	}
	for _, want := range []string{
		"-o ControlMaster=auto",
		"-o ControlPersist=10m",
		"-o ControlPath=/home/u/.ssh/sshroute-%%C",
		"-o ServerAliveInterval=15",
		"-W %h:%p alice@gw.example",
	} {
		if !strings.Contains(proxy, want) {
			t.Errorf("ProxyCommand %q is missing %q", proxy, want)
		}
	}
	// Only the outer jump hop is shared; the nested hop is left as it was.
	if n := strings.Count(proxy, "ControlMaster"); n != 1 {
		t.Errorf("ControlMaster appears %d times, want 1: %s", n, proxy)
	}
	// The target connection itself is never multiplexed (its own options decide that).
	for _, a := range argv {
		if a == "ControlMaster=auto" {
			t.Errorf("target hop got ControlMaster: %v", argv)
		}
	}
}
