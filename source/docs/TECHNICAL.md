# Technical reference · v0.3.0-rc.4

This checkout supports independent game servers on one host. [RC4 setup and maintenance](RC4.md) · [Offline instructions](../../Tutorial.txt)

## Services and console

| User unit | Responsibility |
| --- | --- |
| `bonghos.service` | Serves the embedded web interface, API and live updates. Runs schedules, monitoring and background jobs. |
| `bonghos-server@ID.service` | Supervises one game. Replace `ID` with its numeric server ID. |
| `bonghos-playit.service` | Runs the optional Playit agent for player traffic. |

Use `systemctl --user` as the installing account. The supervisor owns the game process. The console connects through a local Unix socket. Closing a browser or detaching from tmux with **Ctrl+B**, then **D**, leaves the game running.

Use `server list` to find a server ID. A browser tab can select a server without changing the CLI default. Pass `--server ID` to target commands explicitly. Server-specific API calls use `/api/servers/{id}` and live updates use `/api/servers/{id}/ws`.

## Terminal reference

This section applies to builds from this checkout. The installer adds `~/.local/bin/bonghos` when the shortcut is available. If your shell cannot find it, use the installed executable at `~/bonghos/system/bin/bonghos`. Put `--home DIR` before a command to select another installation.

| Task | Command |
| --- | --- |
| Start the installed user service | `bonghos` or `bonghos web start` |
| Run in a terminal without systemd | `bonghos serve` |
| Check the panel and loaded game services | `bonghos service status` |
| Follow recent panel logs | `bonghos web logs --lines 50 --follow` |
| List projects and show one server’s status | `bonghos server list`, then `bonghos server status --server 2` |
| Attach to the game console | `bonghos console --server 2 --direct` |
| Create a full backup after stopping the game | `bonghos backup full --server 2` |
| Verify one server’s backup | `bonghos backup verify BACKUP_ID --server 2` |
| Inspect the installation in a script | `bonghos doctor --json` |

Use `bonghos web enable` to enable automatic panel startup. `bonghos web disable` disables automatic startup while leaving the panel running. To start before login, systemd lingering must also be enabled for the account.

Replace `2` with a server ID or slug. Press **Ctrl+C** or **Ctrl+D** to leave a direct console. Use `bonghos backup restore --help` to see the supported restore scopes before restoring a stopped game.

## Storage and recovery

Paths below are relative to `BONGHOS_HOME`, which defaults to `~/bonghos`. The source checkout can live elsewhere.

| Path | Contents |
| --- | --- |
| `servers/` | Game files, including worlds, mods and startup scripts |
| `backups/` | Default archive storage |
| `system/config/bonghos.toml` | Panel settings, including web address and port |
| `system/config/secret.key` | Local encryption key. Keep a protected copy with the database. |
| `system/data/bonghos.db` | SQLite accounts, roles, server metadata, schedules and history |
| `system/bin/bonghos` | Installed executable |
| `system/logs/` | Panel and audit logs |

Include linked directories and external storage in your recovery plan. Confirm the drive is mounted before starting games.

To migrate, stop games, the panel and any active agent. Copy the entire data directory and external storage with permissions intact. Preserve the original until you verify the copy. Run `./setup.sh --repair --home /new/path/bonghos` from matching source, review the user services, then check accounts, game paths and a test restore.

A game backup protects the game. A default portable export excludes local secrets. Protect a complete installation copy as carefully as the original host.

## Access and networking

The panel listens on `127.0.0.1:8080` by default. Keep it private and use SSH for remote administration. Player connections go to the game port or an optional Playit tunnel. The operator manages firewall and router settings.

Each account enrolls in two-factor authentication and receives single-use recovery codes. Owners control roles. By default, Admin can manage players, backups and lifecycle actions. Console input, file changes, configuration, project management, restores and schedules require additional grants. Member can start and stop games. Viewer can monitor status and read the console. Existing installations may have customized permissions. Review these before granting access.

For a monitoring panel, set `web_monitor_only = true` under `[web]` in `system/config/bonghos.toml` and restart the panel. This applies to every web role. Local commands, scheduled work and account self-service remain available.

Game packages execute under the Linux service account. Use trusted software and isolate workloads that need separate trust boundaries. [Security policy](../../.github/SECURITY.md)

## Development

Start with the [contributor guide](../../.github/CONTRIBUTING.md) and [frontend preview](../web/README.md). The entry point is `source/cmd/bonghos`. Backend packages live in `source/internal` and database migrations in `source/migrations`.

Bonghos draws inspiration from BisectHosting, Hostinger, Apex Hosting, Shockbyte, Crafty Controller and Pterodactyl. [AGPL-3.0-only](../../LICENSE)
