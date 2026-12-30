## Why

`sshroute add` and `sshroute remove` load the config, change the parsed struct and write the whole struct back. That round trip damages the file:

- The atomic write renames a temp file over the config path. When the config is a symlink (a dotfiles repo, a team repo, see docs/corporate.md), the link is replaced by a plain file and the repo copy silently stops being used.
- `Load` expands `~` in every `key` in memory, and the save writes those expanded paths back, for every host in the file. A config shared between Linux and macOS breaks.
- `add` builds the profile from its flags only and assigns it over the existing one. Fields it has no flag for (`options`) are dropped, and flags left out reset to their defaults (`--port` back to 22). The spec already says omitted flags keep their values.
- Comments, blank lines, key order and flow style are lost, because the file is regenerated from a Go struct.

## What Changes

- New `config.Open` / `Document`: edits go to the YAML node tree, and `Write` re-encodes only the host entries that changed and splices them into the original text. Everything else is written back byte for byte. If the splice cannot be done, or does not decode to the same config as the edited tree, the whole tree is re-encoded (comments kept, blank lines not).
- Writes resolve symlinks first and replace the file the link points to, keeping its permissions. `config.Save` uses the same writer.
- `add` starts from the existing profile and only overrides the flags given on the command line (`cmd.Flags().Changed`). A new profile still takes every flag with its default.
- `remove` deletes only that host's lines (and one separating blank line).
- The edited config is validated before it is written, and the output must decode to exactly the edited config with the same comments; an invalid result leaves the file untouched.
- Profiles that are YAML anchors, aliases or use merge keys (`<<`) are refused with an error, since editing them in place would change every entry that shares them.
- Writes keep the file's mode but drop group and other write (the config can hold `exec` checks).
- CRLF files stay CRLF; `---` / `null` documents and comment-only files are treated as empty configs and keep their comments.

## Capabilities

### Modified Capabilities

- `commands`: `add` and `remove` keep the rest of the file as written and write through symlinks.

## Impact

- `internal/config/edit.go` (new), `internal/config/loader.go` (`Save` writes through symlinks), `cmd/add.go`, `cmd/remove.go`.
- No config format change. `Load` still expands `~` for the commands that use the keys.
