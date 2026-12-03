package cmd

import (
	"context"
	"fmt"
	"os"
	"time"

	"golang.org/x/term"
)

// sshOptsWithValue are the ssh flags that take the next argument as their value.
const sshOptsWithValue = "BbcDEeFIiJLlmOoPpQRSWw"

// wantsTTY reports whether the ssh arguments ask for a remote pty (-t, -tt, or -t
// combined with other flags), looking only at the options before the remote command.
func wantsTTY(args []string) bool {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" || len(a) < 2 || a[0] != '-' {
			return false
		}
		for j := 1; j < len(a); j++ {
			c := a[j]
			if c == 't' {
				return true
			}
			if containsByte(sshOptsWithValue, c) {
				if j == len(a)-1 {
					i++ // value is the next argument
				}
				break
			}
		}
	}
	return false
}

func containsByte(s string, c byte) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return true
		}
	}
	return false
}

// waitForTerminalSize holds off starting an ssh that asks for a remote pty while the
// local terminal reports 0x0 (a pty nobody has sized yet: a terminal held by a
// multiplexer or app with no view attached). ssh would pass that 0x0 on, and a
// zellij or tmux client on a 0x0 pty pins the shared session to 80x24 for everyone.
// It returns once the terminal has a size, stdin is not a terminal, or ctx ends.
func waitForTerminalSize(ctx context.Context, args []string) {
	fd := int(os.Stdin.Fd()) // #nosec G115 -- a file descriptor always fits in int
	if !wantsTTY(args) || !term.IsTerminal(fd) {
		return
	}
	told := false
	for {
		w, h, err := term.GetSize(fd)
		if err != nil || (w > 0 && h > 0) {
			return
		}
		if !told {
			fmt.Fprintln(os.Stderr, "sshroute: this terminal has no size yet (0x0), waiting for one before starting ssh with a remote pty")
			told = true
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}
