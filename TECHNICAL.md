# Technical reference · v0.3.0-rc.1

This checkout supports one active Minecraft Java project. [Open the setup guide](Tutorial.txt) for this version or see the [RC4 guide](source/docs/RC4.md) for multi-game installation.

## Services and console

| User unit | Responsibility |
| --- | --- |
| `bonghos.service` | Serves the embedded web interface, API and live updates. Runs schedules, monitoring and background jobs. |
| `bonghos-minecraft.service` | Supervises the selected Minecraft Java project. |
| `bonghos-playit.service` | Runs the optional Playit agent for player traffic. |

Use `systemctl --user` as the installing account. The supervisor owns the game process. The console connects through a local Unix socket. Closing a browser or detaching from tmux with **Ctrl+B**, then **D**, leaves the game running.

Use `bonghos web status` to check the panel and `bonghos web logs --follow` for live logs. Stop the active game before `bonghos server select SLUG`. This changes the server that receives subsequent operations.

The installer normally places a launcher at `~/.local/bin/bonghos`. If that name was already taken, use `~/bonghos/system/bin/bonghos` directly.

## Terminal reference

The examples use the active project. Use the console while the game is running. Run the backup command separately after stopping the game.

| Task | Command |
| --- | --- |
| Show available commands | `bonghos help` |
| List projects | `bonghos server list` |
| Attach without tmux | `bonghos console --direct` |
| Create a full backup | `bonghos backup full` |
| List accounts | `bonghos user list` |
| Check the installation | `bonghos doctor` |
| Follow panel logs | `journalctl --user -u bonghos.service -f` |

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

Check `bonghos backup storage show` for a separate backup location. To relocate backups, stop the panel and use `bonghos backup storage move /path/to/backups`.

To migrate, stop games, the panel and any active agent. Copy the entire data directory and external storage with permissions intact. Preserve the original until you verify the copy. Run `./setup.sh --repair --home /new/path/bonghos` from matching source, review the user services, then check accounts, game paths and a test restore.

A game backup protects the game. A default portable export excludes local secrets. Protect a complete installation copy as carefully as the original host.

## Access and networking

The panel listens on `127.0.0.1:8080` by default. Keep it private and use SSH for remote administration. Player connections go to the game port or an optional Playit tunnel. The operator manages firewall and router settings.

Each account enrolls in two-factor authentication and receives single-use recovery codes. Owners control roles. By default, Admin can manage files, the console, backups and schedules. Member can start and stop the active server. Viewer can read status and console output. Existing installations may have customized permissions. Review these before granting access.

Optional passkeys are tied to the site origin. If a Turnstile configuration blocks login, use `bonghos security turnstile status` on the host. The operator can disable it with `bonghos security turnstile disable` while correcting the configuration.

Game packages execute under the Linux service account. Use trusted software and isolate workloads that need separate trust boundaries. [Security policy](.github/SECURITY.md)

## Development

Start with the [contributor guide](.github/CONTRIBUTING.md) and [frontend preview](source/web/README.md). The entry point is `source/cmd/bonghos`. Backend packages live in `source/internal` and database migrations in `source/migrations`.

Bonghos draws inspiration from BisectHosting, Hostinger, Apex Hosting, Shockbyte, Crafty Controller and Pterodactyl. [AGPL-3.0-only](LICENSE)
