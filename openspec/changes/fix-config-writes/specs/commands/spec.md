## MODIFIED Requirements

### Requirement: add — create or update a host profile
`sshroute add <alias>` SHALL write SSH params for the alias under the specified `--network` (default: `default`). Omitted flags retain their current values if the profile already exists, including fields `add` has no flag for (`options`). Only the edited host entry SHALL be rewritten; the rest of the file (comments, blank lines, key order, `~` in key paths) SHALL be kept as written. When the config path is a symlink, the file it points to SHALL be updated and the symlink kept.

#### Scenario: New alias
- **WHEN** the alias does not exist in the config
- **THEN** a new entry is created with the provided flags, in the indentation the file already uses

#### Scenario: Partial update of existing alias
- **WHEN** the alias exists and only `--port` is passed
- **THEN** only the port is updated; all other fields, including `options`, remain unchanged

#### Scenario: Other hosts untouched
- **WHEN** a profile of one alias is updated
- **THEN** every line outside that alias's entry is byte-identical to before, and `key: ~/...` paths are still written with `~`

#### Scenario: Symlinked config
- **WHEN** the config path is a symlink to a file in another directory
- **THEN** that file is updated, keeps its permissions, and the config path is still a symlink

#### Scenario: Edit would make the config invalid
- **WHEN** the resulting config fails validation
- **THEN** the command fails and the file is left unchanged

#### Scenario: Shared profile
- **WHEN** the profile to update is a YAML anchor, an alias, or uses a merge key (`<<`)
- **THEN** the command fails with an error asking to edit the file by hand, and the file is left unchanged

### Requirement: remove — delete a host entry
`sshroute remove <alias>` SHALL remove all profiles for the alias from the config. Fails if the alias does not exist. Only the lines of that alias's entry (and one separating blank line) SHALL be removed; a symlinked config SHALL stay a symlink.

#### Scenario: Alias exists
- **WHEN** the alias is present in the config
- **THEN** the entry is deleted and the rest of the file is unchanged

#### Scenario: Alias not found
- **WHEN** the alias is absent from the config
- **THEN** an error is returned and the config is not modified
