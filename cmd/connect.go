package cmd

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"github.com/thereisnotime/sshroute/internal/config"
	"github.com/thereisnotime/sshroute/internal/network"
	"github.com/thereisnotime/sshroute/internal/ssh"
	"golang.org/x/term"
)

var (
	fallback       bool
	reconnect      bool
	reconnectDelay time.Duration
	reconnectMax   time.Duration
)

var connectCmd = &cobra.Command{
	Use:               "connect <host>",
	Short:             "Connect to a configured host using the active network profile",
	Args:              cobra.MinimumNArgs(1),
	RunE:              runConnect,
	ValidArgsFunction: completeAliases,
}

func runConnect(cmd *cobra.Command, args []string) error {
	alias := args[0]

	cfg, err := loadConfig()
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}
	ssh.RealSSH = ssh.ResolveSSHBinary(cfg)
	ssh.JumpMux = ssh.ResolveJumpMux(cfg)

	if _, ok := cfg.Hosts[alias]; !ok {
		return fmt.Errorf("host %q not found in config", alias)
	}

	parsed := ssh.ParsedArgs{Remaining: args[1:]}
	if !dryRun && !reconnect {
		waitForTerminalSize(context.Background(), parsed.Remaining)
	}

	if reconnect {
		return runConnectReconnect(cfg, alias, parsed)
	}

	detectedNetwork, err := network.Detect(cfg.Networks)
	if err != nil {
		return fmt.Errorf("detecting network: %w", err)
	}
	slog.Debug("connect: detected network", "network", detectedNetwork)

	if !fallback {
		params, err := ssh.Resolve(cfg, alias, detectedNetwork)
		if err != nil {
			return fmt.Errorf("resolving params: %w", err)
		}
		slog.Debug("connect: resolved params", "host", params.Host, "port", params.Port, "user", params.User)
		argv := ssh.BuildArgv(params, parsed)
		if dryRun {
			ssh.DryRun(argv)
			return nil
		}
		if err := ssh.Exec(argv); err != nil {
			fmt.Fprintf(os.Stderr, "sshroute: exec error: %v\n", err)
			return err
		}
		return nil
	}

	// Fallback mode: try profiles in order (cached route first), retry only on
	// connection failure (exit 255).
	opts := cacheOptions(cfg)
	plan := planFallback(cfg, alias, detectedNetwork, opts)
	if dryRun {
		printDryRunPlan(os.Stdout, plan)
		dryRunOrder(cfg, alias, plan.Order, parsed)
		return nil
	}
	code, attempts, err := ssh.RunFallback(cfg, alias, plan.Order, parsed, ssh.Run)
	recordFallback(opts, alias, detectedNetwork, attempts)
	if err != nil {
		return err
	}
	if code == 0 {
		return nil
	}
	if code != ssh.SSHConnectFailure {
		// Non-connection failure (auth, remote command) — don't retry.
		os.Exit(code)
	}
	return fmt.Errorf("all profiles exhausted for host %q", alias)
}

// dryRunOrder prints the ssh command for every profile in order.
func dryRunOrder(cfg *config.Config, alias string, order []ssh.OrderEntry, parsed ssh.ParsedArgs) {
	for _, e := range order {
		params, err := ssh.Resolve(cfg, alias, e.Profile)
		if err != nil {
			slog.Debug("dry-run: resolve error, skipping", "profile", e.Profile, "error", err)
			continue
		}
		ssh.DryRun(ssh.BuildArgv(params, parsed))
	}
}

// runConnectReconnect supervises the ssh subprocess and reconnects whenever it exits
// with a connection failure (255), re-detecting the network and re-resolving the route
// each cycle so the connection follows network changes. It composes with --fallback.
// attachment is what the reconnect loop was started from: its parent process and
// whether stdin was a terminal.
type attachment struct {
	ppid int
	tty  bool
}

func currentAttachment() attachment {
	return attachment{ppid: os.Getppid(), tty: term.IsTerminal(int(os.Stdin.Fd()))} // #nosec G115 -- a file descriptor always fits in int
}

// lost says why the loop should stop, or "" to keep going. A loop started on a
// terminal stops once that terminal is gone (a hung-up tty is no longer a terminal);
// any loop stops once the process that started it has exited and it was reparented.
// Without this, a session closed under a running loop leaves it reconnecting with a
// dead stdin, so every reconnect leaves a stray 0x0 pty login on the far end.
func (a attachment) lost(now attachment) string {
	if a.tty && !now.tty {
		return "terminal is gone"
	}
	if a.ppid != now.ppid {
		return "parent process exited"
	}
	return ""
}

// reconnectResetAfter: a connection that stayed up this long was a working session
// that dropped, so the next reconnect waits only --reconnect-delay again.
const reconnectResetAfter = time.Minute

func runConnectReconnect(cfg *config.Config, alias string, parsed ssh.ParsedArgs) error {
	if dryRun {
		detectedNetwork, err := network.Detect(cfg.Networks)
		if err != nil {
			return fmt.Errorf("detecting network: %w", err)
		}
		if fallback {
			plan := planFallback(cfg, alias, detectedNetwork, cacheOptions(cfg))
			printDryRunPlan(os.Stdout, plan)
			dryRunOrder(cfg, alias, plan.Order, parsed)
			return nil
		}
		params, err := ssh.Resolve(cfg, alias, detectedNetwork)
		if err != nil {
			return fmt.Errorf("resolving params: %w", err)
		}
		ssh.DryRun(ssh.BuildArgv(params, parsed))
		return nil
	}

	// SIGHUP too: when the terminal goes away (a closed Termux session, a dropped
	// outer ssh) the loop must end instead of reconnecting with nobody attached.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	started := currentAttachment()
	owner := claimLoop(alias, parsed.Remaining)
	defer owner.release()

	attempt := func() (int, error) {
		waitForTerminalSize(ctx, parsed.Remaining)
		if ctx.Err() != nil {
			return -1, nil
		}
		detectedNetwork, err := network.Detect(cfg.Networks)
		if err != nil {
			return -1, fmt.Errorf("detecting network: %w", err)
		}
		slog.Debug("reconnect: detected network", "network", detectedNetwork)
		return attemptOnce(ctx, cfg, alias, detectedNetwork, parsed)
	}

	code, err := ssh.Supervise(attempt, ssh.ReconnectConfig{
		Delay:      reconnectDelay,
		MaxDelay:   reconnectMax,
		ResetAfter: reconnectResetAfter,
		KeepGoing: func() bool {
			if why := started.lost(currentAttachment()); why != "" {
				fmt.Fprintf(os.Stderr, "sshroute: %s, not reconnecting\n", why)
				return false
			}
			if owner.superseded() {
				fmt.Fprintf(os.Stderr, "sshroute: a newer sshroute is reconnecting to %s with the same command, leaving it to that one\n", alias)
				return false
			}
			return true
		},
	}, ctx.Done())
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		// Interrupted by SIGINT/SIGTERM/SIGHUP — normal shutdown.
		return nil
	}
	if code != 0 {
		owner.release() // os.Exit skips the deferred release
		os.Exit(code)
	}
	return nil
}

// attemptOnce runs one connection for the detected network — a single route, or the
// fallback try-order (cached route first) when --fallback is set — using a
// context-bound subprocess so a signal tears the child down. It returns ssh's exit
// code: 0 on success, the first non-255 code encountered, or 255 if every profile
// failed to connect.
func attemptOnce(ctx context.Context, cfg *config.Config, alias, netw string, parsed ssh.ParsedArgs) (int, error) {
	if !fallback {
		params, err := ssh.Resolve(cfg, alias, netw)
		if err != nil {
			return -1, fmt.Errorf("resolving params: %w", err)
		}
		return ssh.RunContext(ctx, ssh.BuildArgv(params, parsed))
	}
	opts := cacheOptions(cfg)
	plan := planFallback(cfg, alias, netw, opts)
	run := func(argv []string) (int, error) { return ssh.RunContext(ctx, argv) }
	code, attempts, err := ssh.RunFallback(cfg, alias, plan.Order, parsed, run)
	if ctx.Err() == nil {
		// Do not record attempts cut short by SIGINT/SIGTERM.
		recordFallback(opts, alias, netw, attempts)
	}
	if err != nil {
		return -1, err
	}
	return code, nil
}

func init() {
	rootCmd.AddCommand(connectCmd)
	connectCmd.Flags().BoolVar(&fallback, "fallback", false, "try all profiles in priority order on connection failure")
	connectCmd.Flags().BoolVar(&reconnect, "reconnect", false, "supervise the connection and reconnect on drop, re-detecting the route each time")
	connectCmd.Flags().BoolVar(&noCache, "no-cache", false, "ignore and do not update the fallback route cache (also SSHROUTE_CACHE=0)")
	connectCmd.Flags().DurationVar(&reconnectDelay, "reconnect-delay", 2*time.Second, "wait before reconnecting after a drop when --reconnect is set")
	connectCmd.Flags().DurationVar(&reconnectMax, "reconnect-max-delay", 5*time.Minute, "while the host stays unreachable, double the wait between reconnect attempts up to this (0 keeps it fixed at --reconnect-delay)")
}
