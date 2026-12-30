# Troubleshooting

Three commands answer most questions:

```sh
sshroute network list                    # which networks are defined and which one is active
sshroute connect myserver --dry-run      # the ssh command it would run
sshroute -v connect myserver             # debug log on stderr
```

## Error messages

| Message | Cause and fix |
|---|---|
| `host "x" not found in config` | The alias is not in the config that was loaded. A missing config file counts as empty, so check the path: `--config`, `SSHROUTE_CONFIG`, then `~/.config/sshroute/config.yaml`. `-v` prints the path |
| `missing required "default" profile` | Every host needs a `default` profile with a `host`. It is used when no network matches |
| `resolve "x": circular jump chain detected` | Two hosts use each other as `jump`. Follow the `jump` fields of both |
| `unknown type "x" (must be route, interface, ping, or exec)` | Typo in a network check |
| `all profiles exhausted for host "x"` | With `--fallback`, ssh exited with 255 on every route. Run one of the commands from `--fallback --dry-run` by hand with `-v` to see why |
| `config already exists at ... (use --force to overwrite)` | `sshroute init` keeps your file. `--force` replaces it |
| `the edit cannot be written without breaking the file (YAML anchors or aliases?); edit it by hand` | `add` and `remove` refuse edits that would damage YAML anchors, aliases or merge keys. Use `sshroute config edit` |
| `exec /usr/bin/ssh: no such file or directory` | ssh is somewhere else, as in Termux or Nix. Set `ssh_binary` in the config or `SSHROUTE_SSH` |

## It picks the wrong route

- **The wrong network is active.** The first network in `priority` order whose checks all pass wins, lowest number first. Two networks that share a subnet need one more check to tell them apart.
- **It takes a jump host you did not ask for.** A profile is laid over `default`, so a `jump` in `default` is inherited. See [the inheritance gotcha](multi-zone-roaming.md#the-profile-inheritance-gotcha).
- **`exec` checks never pass.** They run through `sh -c`, not your login shell, and stop after 5 seconds.
- **`interface` checks never pass.** They need the state `up` in `/sys/class/net/<name>/operstate`. Some VPN interfaces report `unknown` there. Use a `route` check for those.
- **`--fallback` starts with an unexpected route.** It tries the route that worked last time first. `sshroute resolve myserver --fallback` shows the order and why, `sshroute cache clear myserver` forgets it. See [Route cache](route-cache.md).

## It does not try the next route

Only a connection failure, ssh exit code 255, moves on to the next route, and only with `--fallback`. A remote command that fails is passed through as it is.

If each dead route takes long, lower `ConnectTimeout` in `~/.ssh/config`.

## Shadow mode does nothing

`which ssh` must print the link to sshroute. If it does not, the folder of the link has to come before `/usr/bin` in `PATH`. Tools that call `/usr/bin/ssh` directly are not covered. See [Shadow mode](shadow-mode.md).

## Still stuck

Open a [bug report](https://github.com/thereisnotime/sshroute/issues/new/choose) with the output of `--dry-run` and `-v`. Replace hostnames, addresses, users and key paths first.
