## ADDED Requirements

### Requirement: the jump hop shares one connection per route
When a resolved profile has a jump host, the ssh command in the generated `ProxyCommand` SHALL carry `ControlMaster=auto`, `ControlPersist` (default `10m`, `jump_mux.persist`), `ControlPath=<dir>/sshroute-%%C` (default dir `~/.ssh`, `jump_mux.dir`) and `ServerAliveInterval=15`/`ServerAliveCountMax=3`, so repeated connections through the same jump route reuse one login on the jump host. Only the first hop SHALL be shared. Sharing SHALL be off when `jump_mux.enabled` is false, when `SSHROUTE_JUMP_MUX` is `0`/`false`/`off`/`no`, or when the socket path would exceed 103 bytes or the dir/persist values contain spaces or shell characters.

#### Scenario: Many connections through one jump host
- **WHEN** several `sshroute connect` runs go through the same jump route within the persist time
- **THEN** the jump host sees one login, and each run gets its own forward over it

#### Scenario: Sharing turned off
- **WHEN** `SSHROUTE_JUMP_MUX=0` is set
- **THEN** the `ProxyCommand` is built exactly as before
