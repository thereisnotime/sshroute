// Package ssh — reconnect.go supervises an ssh subprocess and reconnects on a dropped connection.
package ssh

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"time"
)

// RunContext executes ssh as a subprocess like Run, but bound to ctx: when ctx is
// cancelled (e.g. SIGINT/SIGTERM) the child is killed. It returns ssh's exit code.
func RunContext(ctx context.Context, argv []string) (int, error) {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) // #nosec G204 -- argv[0] is RealSSH, resolved from trusted sources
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

// ReconnectConfig controls the supervised reconnect loop.
type ReconnectConfig struct {
	Delay    time.Duration // wait before the first reconnect after a drop
	MaxTries int           // cap on reconnects after a drop; 0 means retry forever
	// MaxDelay caps the backoff: each attempt that fails again doubles the wait, up to
	// MaxDelay. 0 or anything below Delay keeps the wait fixed at Delay.
	MaxDelay time.Duration
	// ResetAfter: an attempt that stayed up at least this long counts as a working
	// connection that dropped, and the wait goes back to Delay. 0 means every attempt
	// counts as one (the backoff never grows).
	ResetAfter time.Duration
	// KeepGoing, if set, is asked before every reconnect; false ends the loop. The
	// connect command uses it to stop once the terminal or parent it started from is
	// gone, so an orphaned loop does not keep logging in with nobody at the other end.
	KeepGoing func() bool
	// now is the clock, swappable in tests.
	now func() time.Time
}

// nextDelay returns the wait after an attempt that ran for ran, given the previous
// wait (0 before the first reconnect). A connection that held for ResetAfter starts
// over at Delay; a quick failure doubles the previous wait, capped at MaxDelay.
func (c ReconnectConfig) nextDelay(prev, ran time.Duration) time.Duration {
	if prev == 0 || c.MaxDelay <= c.Delay || c.ResetAfter <= 0 || ran >= c.ResetAfter {
		return c.Delay
	}
	next := prev * 2
	if next > c.MaxDelay {
		next = c.MaxDelay
	}
	return next
}

// AttemptFunc performs one full connect attempt and returns ssh's exit code. It is
// expected to re-detect the network and re-resolve the route on each call so route
// selection follows network changes across reconnects.
type AttemptFunc func() (int, error)

// Supervise runs attempt in a loop, reconnecting only when an attempt exits with
// SSHConnectFailure (255). Any other exit code — clean exit, auth failure, or a
// remote-command exit — stops the loop and is returned. When stop fires (before an
// attempt or during the inter-attempt delay) the loop returns the last exit code.
// MaxTries, if > 0, caps the number of reconnects following a drop. While the target
// keeps failing the wait backs off exponentially (see ReconnectConfig), so a host that
// is down for hours does not cost a login on every jump host every few seconds.
func Supervise(attempt AttemptFunc, cfg ReconnectConfig, stop <-chan struct{}) (int, error) {
	now := cfg.now
	if now == nil {
		now = time.Now
	}
	tries := 0
	var delay time.Duration
	for {
		started := now()
		code, err := attempt()
		if err != nil {
			return code, err
		}
		if code != SSHConnectFailure {
			return code, nil
		}
		// Connection dropped. Stop if asked before scheduling another attempt.
		select {
		case <-stop:
			return code, nil
		default:
		}
		tries++
		if cfg.MaxTries > 0 && tries >= cfg.MaxTries {
			return code, nil
		}
		if cfg.KeepGoing != nil && !cfg.KeepGoing() {
			return code, nil
		}
		delay = cfg.nextDelay(delay, now().Sub(started))
		select {
		case <-stop:
			return code, nil
		case <-time.After(delay):
		}
	}
}
