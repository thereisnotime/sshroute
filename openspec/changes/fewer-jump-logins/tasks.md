## 1. Reconnect

- [x] 1.1 `ReconnectConfig.MaxDelay`/`ResetAfter` and exponential backoff in `Supervise`
- [x] 1.2 `--reconnect-max-delay` flag (default 5m), reset after a connection held for 1m
- [x] 1.3 `KeepGoing` hook; stop on SIGHUP, hung-up terminal or changed parent
- [x] 1.4 Newest-loop-wins pid file under `<state dir>/reconnect/`
- [x] 1.5 Wait for a non-zero terminal size before starting ssh with `-t`/`-tt`

## 2. Jump connection sharing

- [x] 2.1 `jump_mux` config block and `SSHROUTE_JUMP_MUX` env
- [x] 2.2 `ResolveJumpMux` (defaults, sun_path and shell-character checks)
- [x] 2.3 Mux options on the first jump hop in `buildProxyCommand`

## 3. Tests

- [x] 3.1 Backoff steps, `Supervise` backoff timing, `KeepGoing`
- [x] 3.2 `ResolveJumpMux` defaults/disable paths, `BuildArgv` with mux on/off
- [x] 3.3 attachment checks, pid-file ownership, `-t` detection

## 4. Docs

- [x] 4.1 README: new flag, reconnect behaviour, `jump_mux`
