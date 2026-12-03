## Why

Every ssh that sshroute starts through a jump host is a full login on that jump host: a new sshd session, a PAM session and a systemd-logind session. With `--reconnect` and `--fallback` that adds up fast. On one setup the jump host (amgul) took 1,700 to 6,700 logins an hour:

- a `--reconnect` loop to a host behind a reverse tunnel that was down retried every 2 seconds, forever, logging in on the jump host each time (about 540 logins an hour on its own);
- a status poller ran `sshroute connect <phone> --fallback` every 30 seconds for a dozen hosts, each one a new login on the jump host even though the target was on port 8022 of a phone that was not there;
- stale `--reconnect` loops (an old terminal tab, background Termux sessions on a phone) all reconnected on every network change and left a ghost `zellij attach` on a 0x0 pty on the far end for each loop.

When logind briefly stopped reaping sessions, that rate filled its 8192-session limit in about two hours and new logins came up without `XDG_RUNTIME_DIR`.

## What Changes

- **Jump connection sharing**: the jump hop in the generated `ProxyCommand` gets `ControlMaster=auto`, `ControlPersist` (default 10m) and a `ControlPath` keyed by `%C`, plus keepalives. All connections through the same jump route reuse one login on the jump host. On by default; `jump_mux.enabled: false` in the config or `SSHROUTE_JUMP_MUX=0` turns it off. Only the first hop is shared (nested jumps are left alone).
- **Reconnect backoff**: `--reconnect` doubles the wait after each attempt that fails again, from `--reconnect-delay` up to `--reconnect-max-delay` (new, default 5m). A connection that stayed up for a minute counts as a working session that dropped and resets the wait.
- **Orphaned loops stop**: `--reconnect` also stops on SIGHUP, and before each reconnect it checks that the terminal it started on is still a terminal and that its parent process is still the same. If not, it exits instead of reconnecting with nobody attached.
- **Newest loop wins**: each `--reconnect` loop records its pid in `<state dir>/reconnect/<hash of alias and arguments>.pid`. A loop that finds a newer pid there stops at its next reconnect instead of reconnecting. Nothing is killed: an older loop keeps its live connection until it drops.

- **No 0x0 clients**: when the ssh arguments ask for a remote pty (`-t`/`-tt`) and stdin is a terminal that reports 0x0, `connect` waits for the terminal to get a size before starting ssh. A zellij client on a 0x0 pty shrinks the shared session to 80x24 for everyone on it.

## Capabilities

### Modified Capabilities

- `commands`: `connect --reconnect` gains backoff, `--reconnect-max-delay`, SIGHUP/orphan handling and newest-loop-wins.
- `host-resolution`: the jump hop of a resolved jump chain is multiplexed.

## Impact

- `internal/ssh/reconnect.go` — backoff (`MaxDelay`, `ResetAfter`) and a `KeepGoing` hook in `Supervise`
- `internal/ssh/jumpmux.go` (new) — resolve the jump mux settings, build the extra jump-hop options
- `internal/ssh/executor.go` — `buildProxyCommand` adds the mux options on the first hop
- `internal/config/config.go` — `jump_mux` block
- `cmd/connect.go`, `cmd/reconnect_owner.go` (new), `cmd/ttysize.go` (new), `cmd/root.go` — wiring
- Behaviour change: a `--reconnect` loop to a host that stays down now waits up to 5 minutes between attempts instead of 2 seconds. A second `--reconnect` to the same host with the same command makes the first one stop reconnecting.
