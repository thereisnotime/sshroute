## ADDED Requirements

### Requirement: connect --reconnect backs off while the host stays down
`--reconnect-delay` (default `2s`) SHALL be the wait before the first reconnect after a drop. While attempts keep failing, the wait SHALL double after each one, up to `--reconnect-max-delay` (default `5m`; `0` keeps the wait fixed). An attempt that stayed connected for at least one minute SHALL reset the wait to `--reconnect-delay`. SIGHUP SHALL stop supervision like SIGINT and SIGTERM.

#### Scenario: Backoff while the host stays unreachable
- **WHEN** `--reconnect` is set and consecutive attempts fail within seconds
- **THEN** the waits between them are 2s, 4s, 8s, ... capped at `--reconnect-max-delay`

#### Scenario: A working session that drops starts over
- **WHEN** an attempt stayed connected for at least a minute and then exits with 255
- **THEN** the next reconnect waits only `--reconnect-delay`

#### Scenario: Hangup
- **WHEN** SIGHUP is received
- **THEN** the ssh child is torn down and supervision stops

### Requirement: connect --reconnect does not outlive its terminal
Before each reconnect, a loop that started with a terminal on stdin SHALL stop if stdin is no longer a terminal, and any loop SHALL stop if its parent process has changed.

#### Scenario: Terminal closed under a running loop
- **WHEN** the terminal a `--reconnect` loop runs in is closed and the connection then drops
- **THEN** sshroute exits instead of reconnecting

### Requirement: only the newest reconnect loop for a host and command reconnects
Each `--reconnect` loop SHALL record its pid in a file under the state directory keyed by the alias and the ssh arguments. A loop SHALL stop instead of reconnecting when that file holds a different pid. A missing or unreadable file SHALL NOT stop a loop. A loop SHALL remove the file on exit only if it still holds its own pid.

#### Scenario: The same command started again
- **WHEN** `sshroute connect h --reconnect -- -tt zellij attach -c p` is running and the same command is started again elsewhere
- **THEN** the first loop keeps its current connection but stops at its next drop instead of reconnecting

### Requirement: connect does not start a remote pty from a 0x0 terminal
When the ssh arguments before the remote command request a pty (`-t`, `-tt`, or `t` in a combined flag) and stdin is a terminal whose size is 0x0, `connect` SHALL wait until the terminal has a non-zero size before starting ssh, and SHALL say so once on stderr. Stdin that is not a terminal SHALL NOT be waited on.

#### Scenario: Terminal held with no view
- **WHEN** `sshroute connect h -- -tt zellij attach -c p` runs on a pty whose size is 0x0
- **THEN** no connection is made until the pty gets a size
