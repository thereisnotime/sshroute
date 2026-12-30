# AGENTS.md

sshroute: a network-aware SSH router in Go. It detects the active network, picks the profile of a host
and starts the real `ssh`.

## Layout

- `cmd/`: Cobra commands, flags and wiring only. No business logic.
- `internal/config`: load, validate and edit the YAML config
- `internal/network`: the checks `route`, `interface`, `ping` and `exec`
- `internal/ssh`: argument parsing, route resolution, starting ssh
- `internal/routecache`: the state file of the route cache
- `openspec/specs/`: what it does today. A change in behaviour updates the spec first.

## Rules

1. New behaviour ships with its test. Run `just test` and `go vet ./...` before a commit.
2. Editing a user's config must keep comments, anchors, order and symlinks. Refuse an edit that would break the file.
3. A cache error never changes the result of a connection.
4. Error messages are lowercase, without a full stop.
5. Conventional Commits, no `Co-Authored-By` trailers. release-please reads the types.
6. No real hostnames, addresses or keys in fixtures, examples or docs.

More in [CONTRIBUTING.md](CONTRIBUTING.md).
