## 1. Config editing

- [x] 1.1 `internal/config/edit.go`: `Open`, `Document.Profile/SetProfile/RemoveHost/Bytes/Write`, host-entry splicing with a round-trip check and full re-encode fallback
- [x] 1.2 Handle `hosts: {}` (the `sshroute init` starter) and `hosts:` with no value
- [x] 1.3 `resolveSymlinks` (relative, chained and dangling links) and `writeAtomic` keeping the file mode
- [x] 1.4 `Save` writes through symlinks

## 2. Commands

- [x] 2.1 `add` merges into the existing profile, overriding only flags that were given
- [x] 2.2 `add` and `remove` use `Document`

## 3. Tests and docs

- [x] 3.1 `internal/config/edit_test.go`: byte-identical no-op, single-host edit, append, remove, starter config, flow fallback, missing file, invalid edit, symlinks
- [x] 3.2 `cmd/cmd_test.go`: options/port/`~` kept on partial update, symlinked config, remove keeps the rest
- [x] 3.3 README quick start shows a partial update
