package cmd

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/thereisnotime/sshroute/internal/routecache"
)

// loopOwner makes the most recently started --reconnect loop for a given host and
// remote command the only one that reconnects. Every loop writes its pid to a file
// keyed by alias + arguments; before reconnecting, a loop checks the file still holds
// its own pid and stops if a newer loop took over. Nothing is killed: an older loop
// keeps its live connection and only bows out the next time it would reconnect.
//
// Without this, every terminal that was ever left running the same command (an old
// tab, a background Termux session) reconnects on each network change, and the far
// end collects one extra login and a ghost `zellij attach` per stale loop.
type loopOwner struct {
	path string
	pid  int
}

// claimLoop records this process as the owner of the loop for alias+args. It returns
// nil (no ownership tracking) when the state directory is unusable, so a read-only
// home never stops a connection.
func claimLoop(alias string, args []string) *loopOwner {
	p, err := loopPath(alias, args)
	if err != nil {
		return nil
	}
	o := &loopOwner{path: p, pid: os.Getpid()}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return nil
	}
	tmp := fmt.Sprintf("%s.%d.tmp", p, o.pid)
	if err := os.WriteFile(tmp, []byte(strconv.Itoa(o.pid)+"\n"), 0o600); err != nil {
		return nil
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return nil
	}
	return o
}

// superseded reports whether a newer loop has claimed the same alias+args. A missing
// or unreadable file means no: only a positive sign of a newer owner stops a loop.
func (o *loopOwner) superseded() bool {
	if o == nil {
		return false
	}
	b, err := os.ReadFile(o.path)
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		return false
	}
	return pid != o.pid
}

// release removes the claim if it is still ours.
func (o *loopOwner) release() {
	if o == nil || o.superseded() {
		return
	}
	_ = os.Remove(o.path)
}

// loopPath is <state dir>/reconnect/<hash of alias and args>.pid, next to the route
// cache state file.
func loopPath(alias string, args []string) (string, error) {
	state, err := routecache.DefaultPath()
	if err != nil {
		return "", err
	}
	h := sha256.Sum256([]byte(alias + "\x00" + strings.Join(args, "\x00")))
	return filepath.Join(filepath.Dir(state), "reconnect", hex.EncodeToString(h[:12])+".pid"), nil
}
