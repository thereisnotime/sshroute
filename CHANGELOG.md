# Changelog

All notable changes to sshroute are documented here.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses [Semantic Versioning](https://semver.org/).

---

## [0.2.14](https://github.com/thereisnotime/sshroute/compare/v0.2.13...v0.2.14) (2026-12-30)


### Bug Fixes

* **config:** handle comments, anchors and odd file shapes when editing ([42188de](https://github.com/thereisnotime/sshroute/commit/42188ded3c5ad6ad25c566bc29015b5011f5197b))
* **config:** keep the config file intact on add and remove ([4f90311](https://github.com/thereisnotime/sshroute/commit/4f903116fb7b35f3dcf43c6e7ddb9bd3dc1056cb))
* **config:** keep the config file intact on add and remove ([8f86ae6](https://github.com/thereisnotime/sshroute/commit/8f86ae6321edbbc0375669837d8d432273308f6b))
* **deps:** bump Go to 1.27.5 and golang.org/x/net to v0.64.0 ([d8b48dc](https://github.com/thereisnotime/sshroute/commit/d8b48dcd0acabc4a876ca9184059e7044a010c80))

## [0.2.13](https://github.com/thereisnotime/sshroute/compare/v0.2.12...v0.2.13) (2026-11-14)


### Features

* **cache:** add route cache state file with locking and config ([3d3a508](https://github.com/thereisnotime/sshroute/commit/3d3a508097d71c8f70acee6be1799ccadb8a4183))
* **connect:** remember the last working route in fallback mode ([2c173bb](https://github.com/thereisnotime/sshroute/commit/2c173bb107032dff72d78e3bc096781063b7bbf2))
* **connect:** try the last working route first in fallback mode ([ce52d00](https://github.com/thereisnotime/sshroute/commit/ce52d0076d0bceebeecd850853561c119168a84a))


### Bug Fixes

* **deps:** bump Go to 1.27.4 and update all modules ([34c5756](https://github.com/thereisnotime/sshroute/commit/34c5756e7a8433734dc18ae8c7ce424826a23131))
* **deps:** bump Go to 1.27.4 and update all modules ([a308a3b](https://github.com/thereisnotime/sshroute/commit/a308a3bfac5fb5563e5b1ee5094efab97a432dae))

## [0.2.12](https://github.com/thereisnotime/sshroute/compare/v0.2.11...v0.2.12) (2026-09-01)


### Dependencies

* **deps:** bump actions/attest-build-provenance from 4.1.1 to 4.2.2 ([996b6cb](https://github.com/thereisnotime/sshroute/commit/996b6cb3581160cc589c2e6a68e68c44e23dd38b))
* **deps:** bump actions/attest-build-provenance from 4.1.1 to 4.2.2 ([b3c9a76](https://github.com/thereisnotime/sshroute/commit/b3c9a765056401eb9e11d4c59c637fd12dad8651))
* **deps:** bump github/codeql-action/analyze from 4.37.2 to 4.37.8 ([a1eead5](https://github.com/thereisnotime/sshroute/commit/a1eead561999943e63c4d40bd49f5e815aa9a085))
* **deps:** bump github/codeql-action/analyze from 4.37.2 to 4.37.8 ([f60fc09](https://github.com/thereisnotime/sshroute/commit/f60fc09d275af8e75dfc0f3254b3e8fc0017aa2d))
* **deps:** bump github/codeql-action/autobuild from 4.37.2 to 4.37.8 ([cd92577](https://github.com/thereisnotime/sshroute/commit/cd92577610ad9aa0abe2885e2bf29791f5bd27c5))
* **deps:** bump github/codeql-action/autobuild from 4.37.2 to 4.37.8 ([fd0d7d9](https://github.com/thereisnotime/sshroute/commit/fd0d7d95ad5dec86929ef8f11c04538d563b0464))
* **deps:** bump github/codeql-action/init from 4.37.2 to 4.37.8 ([5ce8781](https://github.com/thereisnotime/sshroute/commit/5ce878157fdd2bd978724282b2452db463982453))
* **deps:** bump github/codeql-action/init from 4.37.2 to 4.37.8 ([b939241](https://github.com/thereisnotime/sshroute/commit/b9392419d4e74db38efbabbbb13a07fd695da41b))
* **deps:** bump github/codeql-action/upload-sarif ([f0828f4](https://github.com/thereisnotime/sshroute/commit/f0828f43de567c6711eb5f92d47b9dfdecb088ed))
* **deps:** bump github/codeql-action/upload-sarif from 4.37.2 to 4.37.8 ([3909039](https://github.com/thereisnotime/sshroute/commit/39090396dacaa52175bf5990c184dba79286f1ae))

## [0.2.11](https://github.com/thereisnotime/sshroute/compare/v0.2.10...v0.2.11) (2026-08-19)


### Bug Fixes

* **deps:** bump Go to 1.26.6, update actions and deps ([#66](https://github.com/thereisnotime/sshroute/issues/66)) ([aec2946](https://github.com/thereisnotime/sshroute/commit/aec29469e5f10e840c699ae268b9eea7e0d7875e))

## [0.2.10](https://github.com/thereisnotime/sshroute/compare/v0.2.9...v0.2.10) (2026-07-15)


### Bug Fixes

* **update:** accept release-please signing identity + warn louder without cosign ([#55](https://github.com/thereisnotime/sshroute/issues/55)) ([93cb3fc](https://github.com/thereisnotime/sshroute/commit/93cb3fc66641e966778885a45a778e9f2d7da71c))

## [0.2.9](https://github.com/thereisnotime/sshroute/compare/v0.2.8...v0.2.9) (2026-07-15)


### Features

* **update:** add self-update command with sha256 + cosign verification ([#52](https://github.com/thereisnotime/sshroute/issues/52)) ([651bb70](https://github.com/thereisnotime/sshroute/commit/651bb70b91d6d387aa5f8bf2b41b84c566f265fb))

## [0.2.8](https://github.com/thereisnotime/sshroute/compare/v0.2.7...v0.2.8) (2026-07-15)


### Features

* add --reconnect for supervised auto-reconnect ([3fe54e2](https://github.com/thereisnotime/sshroute/commit/3fe54e21404009bd1b94c5ac08874fedd26dd903))
* **connect:** add --reconnect to supervise and reconnect on drop ([4062175](https://github.com/thereisnotime/sshroute/commit/4062175d5dfe2bb5c3fa0ab19d2416e4b9ca5548))


### Bug Fixes

* **deps:** bump golang.org/x/text to v0.39.0 ([baef4bf](https://github.com/thereisnotime/sshroute/commit/baef4bfdf80c419ea06bee289eee6d7f8fa6f8ad))


### Dependencies

* bump go toolchain to 1.26.5 ([c17ea56](https://github.com/thereisnotime/sshroute/commit/c17ea5694f59ec61614e4dae83b0c0de4450c833))
* **deps:** bump go modules and GitHub Actions to latest ([e656ea5](https://github.com/thereisnotime/sshroute/commit/e656ea5e69faf26487a8086076b426b942ab055d))

## [0.1.1] - 2026-04-07

### Changed

- Expanded CLI reference documentation — every command and flag is now fully documented in the README.
- Added Community section to README covering how to obtain, report issues, and contribute.
- Added CONTRIBUTING.md with coding standards, project layout, and test instructions.
- Added SECURITY.md with private vulnerability reporting via GitHub Security Advisories.
- Added GitHub issue templates for bug reports and feature requests.
- Added CHANGELOG.md following Keep a Changelog format.
- OpenSSF Best Practices badge added to README.

### Fixed

- Restored canonical Apache 2.0 LICENSE text so pkg.go.dev detects the license correctly.
- Fixed gosec suppression annotations (`// #nosec G204/G304`) — previous `//nolint:gosec` comments only worked with golangci-lint, not gosec directly.
- Handled unhandled `f.Close()` error in `cmd/config.go`.
- Added interface name validation in `internal/network/iface.go` to prevent path traversal.
- Pinned `sigstore/cosign-installer`, `aquasecurity/trivy-action`, `github/codeql-action`, and all other GitHub Actions to SHA digests.
- Pinned `go install` tool versions (`gosec@v2.25.0`, `govulncheck@v1.1.4`).
- Pinned Dockerfile `FROM` images to digest SHAs.
- Updated `trivy-action` to v0.35.0 — v0.30.0 internally referenced a deleted `setup-trivy@v0.2.2` action, breaking CI.

### Added

- Unit tests across all internal packages — coverage improved from 0% to ~60%.
- Fuzz test for SSH argument parser (`FuzzParseArgs`).
- Branch protection now requires one approving review before merge.

---

## [0.1.0] - 2026-04-07

Initial public release.

### Added

- Network-aware SSH routing: detects active network or VPN and selects the right host, port, identity file, and jump host automatically.
- Four network detection methods: `route` (kernel routing table), `interface` (sysfs operstate), `ping` (ICMP with fallback to system `ping`), and `exec` (arbitrary shell command, exit 0 = match).
- Priority-ordered network evaluation — lower `priority` value is checked first; alphabetical tie-break for determinism.
- AND logic within a network: all checks must pass for the network to match.
- Per-host profiles: a required `default` profile plus optional per-network overrides; unset fields inherit from `default`.
- Shadow / transparent mode: install as `ssh` earlier in `$PATH`; unknown hosts pass through to `/usr/bin/ssh` unchanged.
- CLI commands: `init`, `connect`, `list`, `add`, `remove`, `network`, `network list`, `network test`, `config`, `config edit`, `version`.
- `--dry-run` flag to preview the resolved SSH command without executing.
- Output formats: `table` (default), `json`, `yaml` for all list commands.
- XDG-aware config path resolution with `$SSHROUTE_CONFIG` override.
- Atomic config writes (temp file + rename) with 0600 permissions.
- `sshroute init` to create a starter config with commented examples.
- Example configs: `basic`, `multi-network`, `wireguard-backconnect`, `jump-hosts`.
- GoReleaser pipeline: binaries for Linux/macOS/Windows on amd64 and arm64, cosign keyless signing, SBOM generation.
- CI: build, test with race detector, Codecov coverage, gosec SAST, govulncheck + Trivy SCA, OpenSSF Scorecard.

[0.1.0]: https://github.com/thereisnotime/sshroute/releases/tag/v0.1.0
