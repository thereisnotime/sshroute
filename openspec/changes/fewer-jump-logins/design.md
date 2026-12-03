## Context

Each attempt sshroute makes through a jump host runs `ssh ... -o ProxyCommand="ssh ... -W %h:%p jump" target`. The inner ssh authenticates to the jump host from scratch every time. A failed attempt against an unreachable target still costs a full login on the jump host, because the failure only shows up when the jump host's sshd tries the `-W` forward.

## Decisions

### Multiplex the jump hop, not the target

The jump hop is the connection that gets repeated across many targets and many attempts, and it is the one that is the same for all of them. Sharing it turns N logins on the jump host into one. The target connection stays as it is: its options come from the host profile and the user can already set `ControlMaster` there.

`ControlMaster=auto` with `ControlPersist` lets the first ssh become the master and leave it running in the background; later invocations attach as mux clients and ask the master for a stdio forward (`-W` works over mux). Tested on OpenSSH 9.6: five connections through one jump route gave one login on the jump host, and a forward to a closed port is refused by the master without a new login.

Details that matter:

- `%C` in the `ControlPath` must be written `%%C`, because the outer ssh percent-expands the `ProxyCommand` string once.
- The socket path has to fit in `sun_path` (104 bytes on macOS). `~/.ssh/sshroute-<40 hex>` does; a configured dir that would not fit disables sharing with a debug log instead of breaking ssh.
- The `ProxyCommand` runs through `/bin/sh` unquoted, so dirs with spaces or shell characters disable sharing.
- `ServerAliveInterval=15`/`ServerAliveCountMax=3` on the master so a dead shared connection is dropped within ~45s instead of hanging every client that reuses it.
- Only the first hop: nested hops sit inside another `ProxyCommand` string and would need another level of escaping. Nested jumps are rare.

### Backoff in Supervise

Exponential, from `--reconnect-delay` to `--reconnect-max-delay` (5m). The reset condition is "the attempt ran at least a minute", which tells a session that worked and dropped apart from a connection that never came up, without parsing ssh output. `--reconnect-max-delay 0` (or anything below the delay) keeps the old fixed delay.

### Stop orphaned loops instead of reconnecting them

A loop started on a terminal that has hung up (closed tab, killed Termux session) has nobody at the other end; reconnecting gives the remote a pty without a size and a multiplexer client that never attaches. SIGHUP is added to the signals that end the loop, and before each reconnect the loop checks `isatty(stdin)` (a hung-up tty is no longer one) and that its parent pid has not changed. Loops started without a terminal (services, scripts) only use the parent check.

### Newest loop wins, by pid file

A pid file per alias + argument list, written atomically by each new loop. Older loops read it before reconnecting and step aside if it holds another pid. No signals are sent, so there is no risk of hitting a reused pid, and a loop whose connection is still up is never disturbed. A missing or unreadable file never stops a loop.

## Risks

- Two terminals intentionally attached to the same session with the same command: the older one stops reconnecting after its next drop. Re-running the command in that terminal takes over again.
- A wedged master (network gone but keepalives not yet expired) delays new connections on that route by up to ~45s. The route also changes when the network does, which gives a new `%C` and a new master.
