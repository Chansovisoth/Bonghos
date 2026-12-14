# Bonghos

**A free, open-source web control panel for self-hosted game servers on Linux.**

*Bonghos* (បង្ហោះ) is the Khmer word for **hosting**.

- Repository: <https://github.com/Chansovisoth/Bonghos>
- License: AGPL-3.0-only
- Status: v0.3.0-rc.4 — early, actively developed. See [Known limitations](#known-limitations).

Bonghos imports, configures, runs, monitors, schedules, backs up, restores and manages
game servers directly on Linux. The panel runs natively with no Docker, cloud account,
subscription, or telemetry.

---

## Quick start

```bash
git clone --branch v0.3.0-rc.4 https://github.com/Chansovisoth/Bonghos.git ~/bonghos-source
cd ~/bonghos-source
./setup.sh
```

That's the whole installation. The guided installer checks dependencies, builds
everything, creates your Owner account with two-factor authentication, and offers to
install the systemd services.

Then open <http://127.0.0.1:8080>.

**New here? Read [`Tutorial.txt`](Tutorial.txt)** — it has complete copyable instructions
for everything from installation to backups to migration.

---

## Free forever

Bonghos is and will remain:

- Free, with no paid tier, license key or subscription
- Open source under AGPL-3.0-only
- Usable with no Bonghos account, no advertisements and no required telemetry
- Usable with no external database

Any future telemetry would be disabled by default and strictly opt-in.

---

## Features

**Server projects**
- Concurrent game servers on one Linux host, each with its own runtime and management pages
- Add packs by drag-and-drop upload, file picker, direct server-side URL download,
  local archive, or importing an existing directory
- Streaming uploads with progress, speed, ETA and cancellation
- Server-side downloads that continue after you close the browser
- Safe extraction with traversal, symlink, size and file-count protection
- Automatic startup-script and JVM-configuration detection
- 64×64 PNG server icons

**Running servers**
- Start, graceful stop, restart and force stop
- Live console in the Web UI, in the terminal, or via an optional tmux session
- Java selection and safe RAM/JVM argument editing
- Restart policies with backoff and crash-loop protection
- Autostart after reboot with unclean-shutdown recovery
- Log diagnostics in Overview and Console, with explanations, suggested fixes,
  matching evidence, and a copyable report retained in the activity timeline

**Operations**
- Process and host monitoring with historical charts
- Online and historical player lists; kick, ban, whitelist and operator management
- Persistent schedules that run without a browser (start/stop/restart/commands/
  broadcasts/saves/backups), with timezones and multi-step warning sequences
- Full, world-only and configuration-only backups, online or offline
- Backup verification, retention policies and restore (including restore-as-new)
- Constrained file manager scoped to the server directory
- File syntax highlighting for 43 languages, including JSON, Python, Java,
  JavaScript, shell/Batch/PowerShell scripts, YAML, TOML and server settings,
  with an optional language override

**Accounts and security**
- Multiple accounts with **mandatory** TOTP two-factor authentication, enrolled
  by scanning a QR code in the terminal or the Web UI (with the secret and
  `otpauth://` URI always shown as a fallback)
- Owner / Admin / Member / Viewer roles enforced in the backend
- Admin-created invitations; no public registration
- Argon2id passwords, encrypted TOTP secrets, hashed one-use recovery codes
- Anti-enumeration login, rate limiting, CSRF protection, audit logging

**Portability**
- One self-contained runtime directory you can move or copy anywhere
- `doctor --repair` re-resolves everything after a move
- Portable export/import archives

### Server log diagnostics

Overview and Console show recognized problems for the current or last server
run, with suggested steps and a **Copy report** action. Expand a matching entry
in **Recent activity** to review previous findings. Matching log evidence is
visible only to roles with console access.

The built-in rules cover unsupported network address families (IPv4/IPv6),
occupied ports, unavailable bind addresses, generic bind failures, unaccepted
EULAs, incompatible Java versions, heap allocation failures, heap exhaustion,
other JVM memory failures, full storage, world locks, and missing or incompatible
mod dependencies. A generic bind warning never establishes a port conflict;
the specific exception takes precedence when recognized. Repeated matches are
recorded once per issue per run, including console replay after reconnecting.

These are log-based suggestions, not a complete health check. Unknown errors
remain available in the console and server logs. Bonghos does not apply fixes
automatically. For packs that regenerate `user_jvm_args.txt`, change JVM options
in the source configuration, such as `JAVA_ARGS` in `variables.txt`.

References for maintaining the rules:
[Java networking properties](https://docs.oracle.com/en/java/javase/21/docs/api/java.base/java/net/doc-files/net-properties.html),
[Java memory troubleshooting](https://docs.oracle.com/en/java/javase/21/troubleshoot/troubleshooting-memory-leaks.html),
[Linux bind errors](https://man7.org/linux/man-pages/man2/bind.2.html), and
[NeoForge user guide](https://docs.neoforged.net/user/docs/).

---

## Running multiple servers

Open **Servers** to create, import, or manage a server. The server picker
changes the server for that browser tab. Select **Set CLI default** to change the
saved target used by unqualified CLI commands and legacy API routes.

```bash
bonghos server list
bonghos server start --server 2
bonghos console --server 2 --direct
bonghos backup create world --server 2
```

Scoped API routes start with `/api/servers/{id}`. The same prefix has a `/ws`
endpoint for live updates. Each server needs distinct local endpoints. For Bedrock NetherNet, give each instance its own `server-port` and
`server-udp-ports`. For older RakNet servers, configure distinct IPv4 and IPv6
ports and disable LAN discovery when the default ports would overlap. You can record a public address on each server’s Overview page.

Open **Servers → Create Server** to install Vanilla Java or Bedrock directly from Minecraft.
Choose a version, configure the world and listener ports, and review the license. Once the download
and setup finish, open the server and press **Start** to generate the world. Vanilla Java uses the
Java major version declared in its Minecraft metadata. Bedrock offers the published Linux release
and preview. You can also enter an exact stable Bedrock version if Minecraft still hosts its archive.
Choose **Use a Bedrock ZIP on the host** to use the same setup with a package you already have.
The dialog also supports importing existing servers.

Under **Settings → Playit.gg**, link the official agent. If the agent is managed
on Playit.gg, choose **Edit on Playit.gg** (or **Manage guest account** for guests),
change the tunnel’s local port there, then refresh the tunnel list in Bonghos.

For agents with tunnel management enabled, expand an existing tunnel or choose
**Add tunnel**. Select **Minecraft Java (TCP)**, **Terraria (TCP)** or **Hytale (UDP)**. A **Game server**
target follows the server’s listening port and pauses forwarding while it is stopped.
A **Local port** target forwards to whichever service listens on that loopback port.
TCP and UDP can use the same port number.

Under **Settings → Bots**, expand a Discord or Telegram group and a channel or topic.
Choose a game server and set its notifications. Minecraft Java, Terraria and Hytale support
player join and leave alerts alongside server start and stop alerts.

| Game | Installation |
| --- | --- |
| Modded Minecraft Java | Import a server pack or directory and choose its startup script. |
| Vanilla Minecraft Java | Select **Download from Minecraft** and choose a version. |
| Minecraft Bedrock | Select **Download from Minecraft** or **Use a Bedrock ZIP on the host**. The official Linux package requires x86-64. |
| Terraria | Choose **Download from Terraria** for the latest PC release or import a vanilla Linux x86-64 server package. |
| Hytale | Install Java 25. On Linux x86-64 choose **Download from Hytale** and authorize the download, or import an official server archive or folder. Use Overview or Console to authenticate the running server separately. |

Hytale **Configuration** edits the active `config.json` and `hytale-network.properties`.
Use **Manage mods** to upload, enable or disable JAR and ZIP mods, then restart the game.
Duplicating a server leaves the original authentication and Discovery credentials behind.

Under **Update**, stopped servers can repair a flat installation or roll back a retained
release. Rollback replaces the game binaries and assets while keeping the current saves,
settings and mods. Take a backup before changing versions.

Hytale world and full backups use the game's own snapshot while it is running.
Servers started with an older supervisor need a stop and start to enable online snapshots.
Restore requires a stopped server. Use **Players** to manage Hytale players.

Use the game console to manage Bedrock players. Stop Bedrock and Terraria before taking backups. Bonghos applies resource
limits to its own concurrent disk-heavy jobs. Game processes run under the
Bonghos Linux account, so install game files and mods from sources you trust.

### Terraria dedicated servers

1. Open **Servers → Create Server → Terraria**. **Download from Terraria** uses the PC entry from [Re-Logic’s release list](https://terraria.org/api/get/dedicated-servers-names). The installer keeps the Linux x86-64 files and their bundled runtime. You can also import a vanilla server archive or directory with the Linux files in the root or in `Linux/`.
2. Set the world name, size, difficulty, optional seed, password and player limit. The first start generates the world. Large worlds can take several minutes. Size, seed and difficulty affect generation only. Journey worlds require Journey characters.
3. To use an existing world, upload the `.wld` file in **Files → Worlds** while stopped. Set **Configuration → World file** to its relative path and choose **Use existing file only** to prevent accidental generation. Absolute paths from another host must be changed. World files and the ban list must stay inside the project.
4. Start the server. On the LAN, connect using the host address and the configured TCP port, initially `7777`. Use a different free port for each simultaneous listener. With [Playit’s Terraria preset](https://playit.gg/support/terraria-dedicated-server-linux/), forward TCP to `127.0.0.1` on the server’s port and give friends the public hostname and port. The server must accept loopback connections. Bonghos disables automatic router port mapping.
5. Edit `serverconfig.txt` through **Configuration** or **Files**, then restart. The supervisor uses a private runtime copy with English console output for readiness and [player events](https://loafhosts.com/guides/terraria-server-logs/). **Console** supports `playing`, `save`, `say` and `exit`. **Players** tracks observed character names and allows kicking and banning connected players. Vanilla bans are IP-based. Manage removals through `banlist.txt` while stopped.
6. **Download world** exports the active `.wld` in a ZIP. **World backup** includes server world files and their rollback copies. Characters and inventories live on players’ devices. **Config backup** includes `serverconfig.txt`, the configured ban list, and the Bonghos icon when present. New archives use `backups/terraria/vanilla/`. Stop the server before a backup, download or restore. Schedule backups for a stopped window.
7. **Update** checks the installed `changelog.txt` against the official PC release, creates a verified protected backup, and replaces the Linux runtime. **Roll back previous update** restores the complete saved state, including worlds. Back up newer progress first.

These instructions cover vanilla Terraria. tModLoader and TShock have different launchers, configurations and permission models.

## Architecture: no Docker, no containers

Bonghos runs **natively** on Linux. There is no Dockerfile, no Compose file, no
Kubernetes manifest, and no container runtime anywhere in the project.

```
systemd user manager
    │
    ├── bonghos.service
    │       └── Bonghos control plane
    │           ├── Embedded Web UI
    │           ├── REST API + WebSocket API
    │           ├── Authentication and authorization
    │           └── Scheduler, imports, backups, monitoring
    │
    └── bonghos-server@<id>.service  (one per server)
            └── Bonghos supervisor
                └── Game process or modpack startup script
```

**systemd and the supervisor own the game process lifecycle.**

tmux is an *optional console client*, created lazily only when you run
`bonghos console`. Killing the tmux session, or the whole tmux server, does not stop,
restart or signal Minecraft. Minecraft runs fine with tmux not installed at all.

Optional console access:

```
bonghos console --server ID  →  per-server tmux session  →  console client
                                                    ↓
                                        supervisor Unix socket
                                                    ↓
                                        running Minecraft console
```

Bonghos and Minecraft run as a **normal Linux user**. Root is never required.

---

## Technology stack

| Layer | Choice |
|---|---|
| Backend, CLI, supervisor | Go 1.27.5+ |
| Database | SQLite (WAL, foreign keys, versioned migrations) |
| Frontend | Dependency-free HTML/CSS/JavaScript, embedded via Go `embed` |
| Process management | systemd **user** services |
| Console transport | Framed Unix-domain socket |
| Backups | `tar.zst` (falls back to `tar.gz`) |

Production ships as **one executable** with the Web UI compiled in. No Node.js, no
npm, no separate frontend process at runtime.

> **Known deviation — the frontend stack.** The specification asked for React,
> TypeScript, Vite, Tailwind, shadcn-style components, TanStack Query, Motion, Recharts,
> Vitest, React Testing Library, Playwright and pnpm. **None of that is present.** The
> frontend is dependency-free HTML, CSS and JavaScript, chosen so the project builds
> reproducibly offline with no JavaScript supply chain. The rationale is in
> [`source/web/README.md`](source/web/README.md).
>
> This is a real trade-off, not a free win. The visual design, layout, motion and
> accessibility goals are met, and there is no build step to break — but the project
> also has **no browser-level tests**, because Vitest, RTL and Playwright came with the
> stack that was dropped and nothing replaced them. A frontend/backend protocol
> mismatch that silently disabled every live update shipped in v0.1.0 for exactly this
> reason. If you want the specified stack, this is the piece to revisit first.

---

## Repository layout

```
Bonghos/
├── setup.sh          Install, build, update, repair, uninstall
├── Tutorial.txt      Complete instructions for users
├── README.md         This file
├── LICENSE           AGPL-3.0-only
├── .github/          Community files, issue templates, CI
└── source/           Everything developers need
    ├── cmd/bonghos/  Executable entry point
    ├── internal/     Implementation packages
    ├── migrations/   Versioned SQLite migrations
    ├── web/src/      Frontend source
    ├── deploy/       systemd unit templates
    ├── docs/         CHANGELOG
    └── Makefile      Developer commands
```

Normal users never need to look inside `source/`.

---

## Installation

### From Git (recommended)

```bash
git clone --branch v0.3.0-rc.4 https://github.com/Chansovisoth/Bonghos.git ~/bonghos-source
cd ~/bonghos-source
./setup.sh
```

### From an extracted source archive

```bash
cd ~/Downloads/Bonghos-0.3.0-rc.4
chmod +x setup.sh
./setup.sh
```

`setup.sh` and `Tutorial.txt` are at the top level of the archive.

### Options

```bash
./setup.sh                  # guided install
./setup.sh --dev            # verify development dependencies
./setup.sh --build          # build and test without installing
./setup.sh --update         # install the source present here
./setup.sh --update --pull  # fast-forward Git, then update
./setup.sh --repair         # repair installation and services
./setup.sh --uninstall      # remove services and executable, keep data
./setup.sh --home DIR       # custom runtime location
./setup.sh --help
```

### Runtime dependencies

Required: a 64-bit Linux system, Java 17 or 21 (for Minecraft), `tar`, `gzip`.
Optional: `tmux` (console), `xz-utils` for .tar.xz and `libarchive-tools` for .7z and .rar.

Build-time only: Git, a C compiler (`gcc`) and Go. Go 1.22 or newer can
automatically download the patched toolchain specified by `source/go.mod`.
The SQLite driver requires `CGO_ENABLED=1`. Building for ARM64 from an x86
machine also requires `gcc-aarch64-linux-gnu`.

---

## Directory structure

Keep the source checkout and the installed runtime separate:

```
~/bonghos-source/     cloned or extracted source (the code)
~/bonghos/            installed runtime (your data)
```

The runtime root contains exactly three things:

```
~/bonghos/
├── servers/     real Minecraft files — worlds, mods, configs, scripts
├── backups/     portable backup archives
└── system/      Bonghos internals (bin, config, database, logs, runtime, temp)
```

Minecraft files stay **normal files**. Edit them over SSH, SFTP or with any editor —
Bonghos watches for external changes and will not overwrite your manual edits. Backups
are plain archives you can extract without Bonghos:

```bash
tar --zstd -xf 2026-08-02_04-00-00_full.tar.zst
```

SQLite stores only Bonghos metadata: users, schedules, audit records and operational
state. It is never a second source of truth for Minecraft files.

### Custom location

```bash
./setup.sh --home /mnt/storage/bonghos
# or
export BONGHOS_HOME=/mnt/storage/bonghos
```

Resolution order: `--home`, then `BONGHOS_HOME`, then `$HOME/bonghos`.

---

## Moving and migrating

Paths are stored relative to the runtime root, so the whole directory is portable.

**To another directory:**

```bash
systemctl --user stop bonghos.service
systemctl --user stop 'bonghos-server@*.service'
mv ~/bonghos /mnt/storage/bonghos
/mnt/storage/bonghos/system/bin/bonghos --home /mnt/storage/bonghos doctor --repair
/mnt/storage/bonghos/system/bin/bonghos --home /mnt/storage/bonghos service repair
```

**To another computer:**

```bash
rsync -a ~/bonghos/ user@new-host:~/bonghos/
~/bonghos/system/bin/bonghos doctor --repair
```

Because `system/config/secret.key` travels with it, accounts and authenticator apps
keep working. **Losing `secret.key` makes encrypted data permanently unrecoverable.**

Or use portable exports:

```bash
bonghos export --output bonghos-export.tar.zst
bonghos import <archive>
```

---

## Updating

Bonghos updates from source. There is no Web UI button that silently downloads and
installs unverified code.

```bash
# Retrieve source and update in one command (clean Git checkout)
cd ~/bonghos-source
./setup.sh --update --pull

# Retrieve manually, review, then update
cd ~/bonghos-source
git pull --ff-only
./setup.sh --update

# From a newly extracted source archive (no Git metadata)
cd ~/Downloads/Bonghos-0.2.0
./setup.sh --update
```

Understanding the difference:

| Command | What it does |
|---|---|
| `git pull --ff-only` | Updates the local source checkout only |
| `./setup.sh --update` | Builds and installs the source present here |
| `./setup.sh --update --pull` | Fast-forwards a clean checkout, then updates |

Updates build and **run the tests in a temporary area first** — a failure stops the
update before anything installed is touched. The executable is replaced atomically and
rolled back automatically if health verification fails.

`--pull` is fast-forward-only and **never** runs `reset --hard`, `clean -fd`, `stash`,
an automatic merge or a rebase. If you have local changes or diverged history, it stops
and shows you the commands to inspect the situation yourself.

Always preserved: `servers/`, `backups/`, `bonghos.toml`, `secret.key`, `bonghos.db`,
`logs/`.

---

## Users and roles

No public registration. The first Owner is created during setup; everyone else is
invited by an Owner or Admin.

| | Owner | Admin | Member | Viewer |
|---|:--:|:--:|:--:|:--:|
| View status, players | ✓ | ✓ | ✓ | ✓ |
| Start / stop / restart | ✓ | ✓ | ✓ | |
| Console (view / use) | ✓ | view | | view |
| Force stop | ✓ | ✓ | | |
| Manage players | ✓ | ✓ | | |
| Files, configuration, JVM | ✓ | | | |
| Import / upload / download | ✓ | | | |
| View and create backups | ✓ | ✓ | | |
| Restore backups and manage schedules | ✓ | | | |
| Manage users | ✓ | partial | | |
| Security, host, portability | ✓ | | | |

These are the default permissions. Existing customized roles keep their explicit
grants on upgrade. Review them before exposing a panel. Reserve files, project
management, configuration, restore, console input and schedules for operators
trusted with the host. Admins cannot manage Owners. The last active Owner cannot
be deleted or demoted.

TOTP is mandatory for every account, with its own secret and one-use recovery codes.
Login errors are identical whether the username, password or code was wrong.

---

## Networking is your responsibility

Bonghos binds to `127.0.0.1` by default and **never** configures port forwarding,
firewall rules, routers, tunnels, Cloudflare Tunnel, playit.gg, Tailscale, VPNs or
reverse proxies. That stays entirely with you.

For remote access, tunnel over SSH from your own machine:

```bash
ssh -L 8080:127.0.0.1:8080 user@your-server
```

Bonghos shows its listening address and whether Minecraft appears to be listening
locally — but local listening never proves public reachability.

---

## Security

- Argon2id password hashing; TOTP secrets encrypted with authenticated encryption
- Anti-enumeration login with dummy verification work and rate limiting
- Server-side sessions, HttpOnly + SameSite cookies, CSRF tokens, security headers, CSP
- Canonical path containment everywhere (never string-prefix comparison)
- Safe archive extraction: traversal, absolute paths, symlink and hard-link escapes,
  decompression bombs, file-count and size limits
- SSRF protection on URL downloads: HTTPS by default, blocked loopback/private/
  link-local/metadata addresses, redirect revalidation, size and disk-space limits
- The supervisor accepts one console command at a time while the game is running.
  The command limit is 1,024 bytes. Game plugins determine what commands can do.
- Audit logging that never records passwords, TOTP codes or secrets, session cookies,
  encryption keys or sensitive URL parameters

### Game software and host access

Treat servers, mods, native binaries, plugins and restored backups as executable
software. Modded Java servers run their selected in-project `.sh` script with
Bash. A trusted operator can still install code with the service account's
access. Use a dedicated unprivileged account. Isolate untrusted workloads on a
separate host or VM. File validation and a limited child environment provide no
OS-level isolation.

Java must be discoverable on the host through an absolute service `PATH` entry
or a supported JDK location under `/usr/lib/jvm`, `/opt/java` or `/opt/jdk*`.
Keep these directories outside writable projects. Configure custom JDKs for both
the panel and the supervisor before upgrading. Games receive a minimal environment.
Check launchers that previously relied on inherited variables or custom tools.

### Monitoring without web control

For a monitoring panel, set `web_monitor_only = true` under `[web]` in
`$BONGHOS_HOME/system/config/bonghos.toml` and restart the panel. Update an
existing key in place. This setting defaults to `false`. It limits every web
role, including Owner, to its permitted views of servers, performance, console,
players, backups, activity and host information. Console input, server lifecycle
actions, installs, file changes, restores, schedule changes and role editing are
blocked. Account self-service remains available. Existing schedules, local CLI
actions, running games and automatic starts are independent of this setting.

Report vulnerabilities privately — see [`.github/SECURITY.md`](.github/SECURITY.md).

---

## Development

```bash
cd source
make build     # build into ./bin/bonghos
make test      # run the test suite
make vet       # go vet
make run       # run with BONGHOS_HOME=./devhome
make fmt       # gofmt
```

Or verify your environment first with `./setup.sh --dev`.

The frontend has no JavaScript build step: edit `source/web/src/` and rebuild to
re-embed. Run `go mod download` in `source/` with network access before building
offline. Keep Go's module checksum verification enabled.

Contributions welcome — see [`.github/CONTRIBUTING.md`](.github/CONTRIBUTING.md).

---

## Known limitations

This release candidate is still undergoing compatibility testing.

- **Covered by unit tests** (`source/internal/*/`): canonical path containment,
  archive-extraction safety, authenticated encryption, TOTP against the RFC 6238
  vector, the role permission matrix, scheduler next-run calculation, SSRF URL
  validation, slug generation, and running-process detection.
- **Covered by API tests** (`source/internal/app/`): these drive the real HTTP handler
  through `httptest` — login, resistance to account enumeration, CSRF rejection,
  session revocation, disabled accounts, the exact Member and Viewer restrictions,
  Owner protections, and restore safety and scope handling.
- Scoped HTTP and WebSocket isolation, upgrade metadata, schedule dispatch,
  interrupted restore recovery, and linked storage checks have automated coverage.
- Isolated live checks exercised concurrent Vanilla and Fabric Java servers,
  Java and Terraria on the same host, two Bedrock instances using NetherNet,
  real systemd user-service recovery, and
  the server picker and console in Chromium at desktop and phone widths.
- Startup recovery passed across a Linux guest reboot. The managed server
  recovered first, and the linked server waited for a separate ext4 disk to
  mount. Physical hardware and public tunnel providers remain unverified.
- Hytale 0.8.1 online world backup and offline restore were tested on a local
  server with Java 25. Internet play requires separate account and tunnel verification.
- ARM64 builds are supported by the toolchain but have not been run on ARM hardware.
- URL downloads restart from zero if interrupted (range-resume is designed for, not
  implemented).

Do not treat this as production-ready for a server you care about until you have taken
your own backups and tested a restore.

---

## Roadmap

**Deferred from v1, kept extensible:**

- CurseForge browsing, search, API keys and project-link resolution
- Modrinth browsing
- Multiple physical nodes
- Game-specific update and moderation integrations
- In-game metrics (TPS, MSPT, JVM heap, chunk and entity counts) via an optional mod
- HTTP range-based download resumption

The source-type and server-type models are already generalized
(`curseforge`/`modrinth`/`manual-upload`/`direct-url`/`existing-directory`;
`minecraft-java-modded`/`minecraft-java-vanilla`/`minecraft-bedrock-vanilla`) so these
can be added without redesigning the schema.

**Never planned:** Docker or containers, billing, public registration, browser shell
access, automatic network configuration, required telemetry.

---

## Acknowledgements

Bonghos learns from the usability and reliability of BisectHosting, Hostinger, Apex
Hosting, Shockbyte, Crafty Controller and Pterodactyl. It copies none of their branding,
proprietary assets or layouts.

It grew out of a hand-rolled tmux autostart script — which is exactly what the
systemd + supervisor architecture replaces.

---

## License

AGPL-3.0-only. See [`LICENSE`](LICENSE).

If you run a modified Bonghos as a network service, the AGPL requires you to offer your
users the corresponding source code.
