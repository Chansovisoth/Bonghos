# Changelog

## [0.3.1-rc.10](https://github.com/Chansovisoth/Bonghos/releases/tag/v0.3.1-rc.10)

- Authorization and secret-boundary hardening: HEAD requests are handled as the read they are routed as, secret classification follows the resolved target that is actually opened (read, download, preview and copy), backups are flagged secret-bearing from every archived entry including nested secrets, default exports keep backup archives and credential files out unless secrets are explicitly opted in, world downloads classify by project-relative path, Hytale device codes stay out of the durable console log, and redaction covers the remaining key names and block-scalar shapes.
- Restores stay inside what the archive contains: an omitted scope derives from the archive type and a broader explicit scope is rejected, so a configuration archive cannot replace the world and jar. Online Bedrock backups include inactive levels, and restoring one swaps only the captured levels so inactive and later-created worlds survive. Archive extraction keeps validated restrictive modes instead of widening them.
- Interrupted updates are recoverable on both platforms: a durable update journal is written before the binary is replaced and updated per phase, Windows rollback no longer deadlocks against the lifecycle lock, a stale helper refuses to downgrade, and any surviving binary copy can run `recover-update` to restore the previous binary, database snapshot and config, or `recover-update --accept` to mark a healthy candidate complete. Linux setup rolls back when the updated panel does not answer a bounded listener health check.
- Bedrock idle auto-stop sees players again: Bedrock list replies reach the idle poller, joins and leaves are recorded, and the idle claim is revalidated under the server lock before stopping. Unknown counts still never stop a server.
- Import and lifecycle hardening: failed multipart imports clean up, ZIP directories are preflighted before allocation on every inspection path, stalled uploads and downloads are cut on progress deadlines, lifecycle admission sees offline workflows, multi-file uploads stage before publishing, admission counts launch heap for the current run, account mutations recheck role, permission and session inside the transaction, and JSON bodies are strict.
- UI: password fields match neighbouring controls in Compact and Comfortable, delete-tunnel matches edit at 38px, route changes move focus to main, page errors offer Retry, error toasts last longer and pause on touch or pointer hold, contrast and target sizes are raised, disabled navigation explains itself, landmarks and table headers are labelled, `dvh` replaces `vh`, forced-colors gets a visible focus ring, Back no longer double-navigates, and a deleted instance behind an operation poll reloads recent failures instead of losing them.

- Known limitation: Terraria player appearances stay dormant (initials fallback) until TShock supports Terraria 1.4.6.
- This is a prerelease. Real-client joins, Bedrock pack and hot backup with a player, Hytale authentication, native backup and AOT cache, and Bedrock Job Object limits and idle auto-stop on tiny11 are still open gates before a stable release; no stable claim is made for rc.10.
- Back up your Bonghos home and external game folders before upgrading.

## [0.3.1-rc.9](https://github.com/Chansovisoth/Bonghos/releases/tag/v0.3.1-rc.9)

- Linux resource limits launch correctly again: only validated systemd session variables reach `systemd-run`, they are stripped before the game execs, launch environment assignments apply after the strip, and limits stay pending until the scope exists instead of claiming applied. Scope failures surface in Start and Console. A slow scope confirmation no longer makes Start report failure for a server that keeps running, literal `$` in game paths and launch assignments is not expanded by newer systemd, and the console history shown after a scope failure goes through the same secret and operator filtering as live history. Hosts without a usable systemd user manager still launch with limits labelled ignored.
- Failed or cancelled setup operations stay visible: the Servers page restores up to 20 failed or cancelled install, import and duplicate operations from the last seven days for their creator or an import manager, instead of the failure vanishing after a refresh. Unpublished import reservations are removed on early and staged failures, and archives are validated before publishing; published trees are retained for recovery, and generic Modded Java archives can still require manual launcher selection.
- Java imports can record explicit Minecraft EULA acceptance for managed copies, without writing into linked folders or overwriting an existing `eula.txt`. Modrinth `.mrpack` imports filter protected files from overrides.
- Empty API lists return `[]` instead of `null` for the affected list endpoints (backups, operations, servers, schedules and related lists). Some Configuration fields can still return `null`.
- Windows top-level CLI help no longer advertises the Linux-only `update --source` option.
- Gate fixes: Minecraft Java launches with an empty bind address on hosts without IPv6 loopback force the IPv4 stack so Forge and NeoForge start; Paper server jar downloads get a ten-minute artifact timeout instead of the 30-second metadata timeout; Minecraft 26.x `System chat:` player-list replies parse again so idle auto-stop sees the roster.
- UI: mobile widths up to 980 px default to Compact when no UI size preference is saved (a saved choice always wins), and the Playit tunnel delete button matches the edit button size.

- Known limitation: Terraria player appearances stay dormant (initials fallback) until TShock supports Terraria 1.4.6.
- This is a prerelease. Real-client joins, stock Windows 11 and soak time are still open gates before a stable release; no stable claim is made for rc.9.
- Back up your Bonghos home and external game folders before upgrading.

## [0.3.1-rc.8](https://github.com/Chansovisoth/Bonghos/releases/tag/v0.3.1-rc.8)

- The Solar icon file is now versioned with the app build, so a stale cached copy cannot hide newly added icons such as the password eye.
- Locked Configuration options show a lock icon beside the option name (Minecraft and Bedrock creation settings, Terraria new-world settings and special seeds, unknown-version fields, and owner-only fields), Hover or tap the icon for the reason, for example "Locked: Only editable on a fresh world."
- Password and secret inputs (Configuration secrets, server passwords, login, account, bot token, Turnstile secret key, activation) use a joined eye toggle instead of a Reveal text button: eye closed while hidden, eye open while shown.
- The dirty Discard/Save bar in Configuration and the file editor stays on one row on mobile: Discard on the left, Save on the right, equal height.
- Mobile Automation order puts Boot delay above Resume after host reboots. PC order is unchanged.

- UI polish: section headings keep clear space from the cards below them, descriptions and warning boxes sit inside card padding on every page (PC and mobile), save and apply buttons inset from group edges, and long explanatory copy is shortened or removed where it restated the control. Em dashes are gone from panel, Docs and CLI copy.

- Secret protection hardening: a secret-directory bypass is closed, secret classification and redaction gaps are filled, and file permissions are no longer widened when Bonghos rewrites protected files.
- Idle auto-stop and admission race fixes: a claimed idle stop is revalidated under the server lock, a player joining or an idle settings change invalidates the claim, roster updates are serialized with stop checks, and restart admission is checked before the server stops.
- Paper custom worlds restore correctly even after their declaration is removed, and reset and restore keep backup identifiers and permissions aligned.
- Minecraft edge cases: allowlist, unknown Bedrock transport and pack handling edges, invalid numeric settings, and Java value encoding are handled without corrupting configuration.
- Panel reliability: unknown API paths return JSON errors, fetch failures show an error with retry instead of an empty state, configuration partial saves warn when a restart is needed, and the demo banner and demo role defaults match the backend.
- Performance and accessibility: panel assets are gzip compressed and content-hash versioned, syntax highlighting loads lazily, player avatars are cached, icons come from the Solar set throughout, and the console announces new output to assistive technology with a bounded history.
- The password eye toggle uses a shut eye while hidden, and the focus ring wraps the whole joined input and eye button in both corner styles.

- Known limitation: Terraria player appearances stay dormant (initials fallback) until TShock supports Terraria 1.4.6.
- Back up your Bonghos home and external game folders before upgrading.

## [0.3.1-rc.7](https://github.com/Chansovisoth/Bonghos/releases/tag/v0.3.1-rc.7)

- Minecraft Phase 5 standards: the capability table is now maintained in code and Docs (re-checked per Minecraft release; unknown versions preserve values), Configuration warns on version drift when server files prove a different version than stored (manual jar/BDS swap) and follows the proven version, every provider download Bonghos installs is hash-verified (a download without a hash to check is refused), archive extraction and restore refuse Windows-reserved names (CON/PRN/AUX/NUL/COM1-9/LPT1-9, trailing dot/space, alternate-data-stream colons) on Linux too so server folders stay portable, imported server.properties is created private (0640) and console logs are tightened to 0640. Backup manifest/restore drills (world/config scopes, replacement and merge) were re-run on disposable fixtures.
- Minecraft Phase 4 lax limits + idle: Configuration gains **Resource limits** — CPU Unrestricted/Priority (weight 1–9, yields under contention, bursts when idle)/Hard cores, RAM Unrestricted/Target (squeeze/alert)/Hard cap, with a visible safety ceiling (default 90% of host RAM, confirm above it, never a hidden clamp), configurable host swap default, and heap cross-validation (a RAM limit must exceed `-Xmx` plus non-heap overhead, checked from both sides). Linux enforces via a per-game systemd scope (CPUWeight/CPUQuota/MemoryHigh/MemoryMax/MemorySwapMax) with the supervisor outside the game cgroup; Windows via the Job Object (weight 1–9, hard CPU rate cap, JobMemoryLimit; RAM target is notification/alert only and swap ignored, both labelled). Unsupported hosts label limits ignored instead of failing the start. Changes apply live where safe, lowering RAM below current use asks first, disabling clears effective values, and Configuration shows usage vs limit, throttling, PSI and memory events; a hard-cap kill is classified separately and never auto-restarts into the same cap. **Idle auto-stop** is opt-in (off by default) for Java and Bedrock: unknown player count never counts as zero, a join cancels the countdown, and wake-on-join is deferred (start manually).
- Minecraft Phase 3 Bedrock depth: Players' Bedrock access section is complete — add players and set permissions inline by gamertag or XUID, toggle the allowlist, and lockout guards ask before removing the last allowlist entry or demoting the last operator, refuse enabling an empty allowlist, and refuse the allow-list + online-mode=false combination Bedrock Dedicated Server will not start with. World and full backups can now run hot while players stay connected: Bonghos runs `save hold`, polls `save query`, copies exactly the listed files truncated to the listed lengths (a copy that would be truncated fails instead of archiving), and always runs `save resume` — on failure immediately, and after a panel crash via the resume marker. Configuration gains Bedrock **Packs** (activate/deactivate and reorder custom behavior/resource packs, missing dependencies and broken manifests surfaced, shipped vanilla/chemistry/experimental layers left to the server) and **Scale presets** (Small group/Friends/Large group set view/tick distance, max players and compression in one atomic write).
- Minecraft Phase 2 Paper/modded: new Paper server type with pinned stable build from PaperMC Fill (SHA-256 verified, pin recorded in `.bonghos/paper-lock.json`), `plugins/` folder, sibling-aware world backup, and jar-only official updates through the protected-backup transaction (plugins/config/worlds preserved, downgrades refused); Paper YAML is edited in Files, with no bespoke YAML editor. Modded creation installs Fabric, Forge or NeoForge through separate official-installer adapters (SHA-256 verified, latest stable or pinned loader version). Importing a Modrinth `.mrpack` installs server files only (`env.server`), verifies SHA-512/SHA-1 hashes, applies `overrides/` then `server-overrides/` (never `client-overrides/`, never planted `eula.txt`), installs the named loader, and writes a pack lock manifest. Client-pack sniffing refuses CurseForge client packs, client instances and Velocity proxies (Velocity deferred, labelled unsupported) with actionable guidance; CurseForge import is server-pack only. Pack scripts and installers are never auto-run on inspection or import.
- Minecraft Phase 1 creation/editor/player/admission: official Java creation offers seed, level type (normal/flat/large biomes/amplified/single biome, spelled for the selected version), generator-settings JSON and hardcore (survival + hard); Bedrock creation offers seed, allow-cheats and default player permission instead of Java options. Creation settings lock once the world exists (editor disabled, API refuses changes), matching Terraria. Configuration's server.properties editor is now a curated capability-gated catalog served by the backend (25+ Java fields, Bedrock compression/movement/privacy gaps filled): every field round-trips, invalid values are rejected before writing, dead/unknown-version fields hide or preserve instead of guessing. Players gains a Bedrock access section: allowlist entries with ignores-player-limit, and per-player visitor/member/operator permissions (permissions.json by XUID, settable by gamertag, reloaded live while running). Memory admission is game-independent: starting sums re-detected Java Xmx (modded heap is re-read from the pack, not the stale database copy) or configurable native presets for running + starting servers, warns at 85% of host RAM, requires explicit confirmation at 100%, and reserves atomically so concurrent starts cannot both pass unconfirmed; thresholds and presets are configurable in Settings → Memory admission and `bonghos.toml`.
- Minecraft foundations: imported Vanilla/Bedrock/modded versions are detected with confirmed/inferred/unknown confidence (inferred or unknown versions never drive migrations or Java/transport guesses); server.properties editing is lossless per edition (Java escapes/continuation/duplicates/MOTD/comments preserved, Bedrock values stay literal, permissions never downgraded); Configuration gains a Game rules section with desired values stored in Bonghos versus actual world values, applied only explicitly to the running server; Bedrock servers can update through the protected transaction (worlds, lists, keys, config and custom packs preserved, failed startup rolls back whole state); endpoints distinguish bind from advertised address; Java config backups/restores include YAML config and plugins/. Managed Playit stays explicitly unsupported for Bedrock because playit's experimental NetherNet tunnel requires a WaterdogPE proxy in front of Bedrock Dedicated Server.
- Bedrock networking is deployment- and version-aware: Configuration always shows transport, server-udp-ports and server-public-ip with an explicit unknown state when unset, absent transport is no longer assumed to be RakNet (both possible listeners plus LAN discovery are reserved), UDP ports are not pinned unconditionally, and managed Playit tunnels are labelled unsupported for Bedrock instead of faking an endpoint. level-name/level-seed creation warnings appear at creation and in Configuration.
- Modded Automatic Java now maps a known Minecraft version to its exact required Java (Forge 1.20.1 launches Java 17 even when Java 25 is also installed) and refuses to guess for unknown versions, prompting for a manual selection in Configuration instead of silently using the newest install. Explicit and imported Java selections are preserved.
- Bedrock servers are private by default: new servers start with the allowlist on, the first player is added from Players → Manage player (console command while running, `allowlist.json` while stopped), and an enabled-but-empty allowlist warns in Players and Configuration instead of silently locking everyone out. Existing and imported servers keep their current setting; imported empty allowlists warn.

- Known limitation: Terraria player appearances stay dormant (initials fallback) until TShock supports Terraria 1.4.6.
- Back up your Bonghos home and external game folders before upgrading.

## [0.3.1-rc.6](https://github.com/Chansovisoth/Bonghos/releases/tag/v0.3.1-rc.6)

- Pagination never wraps: at most nine square buttons in one row on PC and mobile, with two ellipses for long lists (for example `‹ 1 … 12 13 … 17 ›`). Tapping an ellipsis opens a go-to-page prompt with a numeric keypad; invalid or out-of-range page numbers are rejected in place.
- Minecraft secret protection: secret values (RCON/management secrets, Terraria password, Bedrock keys/config secrets) are masked in Configuration for everyone, revealed only by the Owner through an audited action, and refused to non-owner roles in Files, secret-bearing backup downloads, and whole-server downloads. Backups containing secrets are flagged. Console, logs, audit details and portable exports redact secret values; the properties writer never downgrades file permissions.
- Minecraft world scope: world backup, reset, download and replacement-restore now cover the full resolved scope — the level-name world, exact Paper Nether/End siblings and bukkit.yml custom worlds — so old dimensions no longer resurrect after a reset or restore. `session.lock` is never archived. Restore names its mode: Replacement (default, removes files absent from the backup) or Merge (keeps them). The emergency pre-restore backup is verified and protected.
- New Minecraft Java servers are private by default (whitelist and enforce-whitelist on), with a warning when disabling the whitelist. Existing servers are untouched.
- Configuration is version-aware: the `pvp` property is only offered where it still exists (before 1.21.9; newer versions use the `pvp` gamerule), unknown versions preserve existing values, Bedrock transport shows an explicit unknown state instead of assuming RakNet, and view/simulation distance are clamped to the range Java accepts (3–32).
- Bedrock config backups include `keys/`, `config/` and development packs. The unused JVM extra-args field was removed.
- Known limitation: Terraria player appearances stay dormant (initials fallback) until TShock supports Terraria 1.4.6.
- Back up your Bonghos home and external game folders before upgrading.

## [0.3.1-rc.5](https://github.com/Chansovisoth/Bonghos/releases/tag/v0.3.1-rc.5)

- Terraria: special seeds (including Skyblock) fold into the formatted seed bitmask so they no longer override the chosen world evil, and lock once the world exists. Advanced settings gain process priority (default 1) and server language. Configuration notes cover 1.4.6 crossplay and the TShock 1.4.6 gap.
- Hytale: automatic backups run every 30 minutes into the private backup directory, the AOT cache is used when present, early plugins are accepted when installed, and the required Java version is detected from the installed build (Java 25 today, 27 for Update 9). Maximum view radius defaults to the recommended 12 with a warning above it, and per-world PvP/fall damage/NPC settings are editable in Configuration.
- Overview's server menu gains a Schedule shortcut to that server's Schedules page.
- UI fixes: labelled menu buttons (including Backup) keep their natural width on mobile instead of collapsing to a single-icon square, heading back buttons are square at the same height as neighbouring controls, Role Permissions modal contents are rounded, and server card menu buttons match the height of the controls beside them. The panel no longer serves a stale cached UI after an update.
- Docs: the guide and its screenshots now match the current panel, with full-page PC screenshots, natural server names, and real player faces.
- Known limitation: Terraria player appearances stay dormant (initials fallback) until TShock supports Terraria 1.4.6.
- Back up your Bonghos home and external game folders before upgrading.

## [0.3.1-rc.4](https://github.com/Chansovisoth/Bonghos/releases/tag/v0.3.1-rc.4)

- UI overhaul: Pointy/Rounded corners, joined controls with square seams, square single-icon and pagination buttons, grouped Configuration tables (two columns on desktop), hyperlink breadcrumbs, and a mobile UI size option (Comfortable/Compact).
- Files editor Discard/Save stay disabled until something changes, with a sticky bottom action bar; Move/Copy dialogs show a breadcrumb destination.
- Sidebar drag is natural/raw with no magnetic snap, one-tap scrim close, and a slide animation that finishes before hiding.
- Audit fixes: Servers/Files/Backups/Schedules sort and filter, supervisor and console hang/drain handling, keyboard access and focus/aria for the sidebar and Files, destructive-action confirmations, and an unsaved-changes guard.
- Update safety: the channel persists only after a successful update, the panel verifies a downloadable asset exists for your platform, Linux refuses downgrades and reports restart failures, and a stable release fails closed instead of publishing Linux-only or unsigned artifacts.
- Panel service units set TimeoutStopSec=20s so stops are bounded instead of inheriting the systemd default.
- Linux: install or update from the tagged source with setup.sh as shown in the release notes. Linux installs on v0.3.1-rc.1 predate the update-check code and need a manual pull and rebuild first.
- Known limitation: Terraria player appearances stay dormant (initials fallback) until TShock supports Terraria 1.4.6.
- Back up your Bonghos home and external game folders before upgrading.

## [0.3.1-rc.3](https://github.com/Chansovisoth/Bonghos/releases/tag/v0.3.1-rc.3)

- Queue operations instead of rejecting them with "another operation is in progress": same-server work serializes, different servers run in parallel, disk-heavy work is bounded to two at a time, and Force stop works anytime.
- Files: copy folders, a Created column with sorting, and a one-line horizontally scrollable breadcrumb on mobile. Servers shows folder size before Created.
- Terraria world options in create and Configuration: Name, Seed, Size, Difficulty, and Evil (Corruption/Crimson, encoded in the formatted seed). Once a world exists those settings are locked.
- Terraria player appearances on the Players page via an optional server-side TShock plugin (vanilla clients, no SSC). Dormant until TShock supports Terraria 1.4.6 — Bonghos installs 1.4.6.2 while TShock 6.2.1 targets 1.4.5.8; initials show meanwhile. Plugin default target is now net9.0.
- Numbered pagination for Users and Activity, role permissions grouped by page, side-by-side modal footers with Close icons, and full-row Release/Prerelease tabs.
- Back up your Bonghos home and external game folders before upgrading.

## [0.3.1-rc.2](https://github.com/Chansovisoth/Bonghos/releases/tag/v0.3.1-rc.2)

- Add Release / Prerelease update channel selection in Settings → About. Checking never switches the stored channel; confirmation happens on Update, and the channel persists only then.
- Add a sticky prerelease channel to `bonghos update` (`--prerelease` / `--stable` / `--check` / `--yes`); updates never downgrade.
- Check for updates from the public releases feed with caching instead of the rate-limited GitHub API, and verify a downloadable asset exists for your platform before offering an update.
- Preview images, audio, and video (with seeking) in Files. SVG previews are inert; binaries and archives show "Preview not supported" with Download.
- Open a server's Overview from its sidebar name, and tidy Settings, Sessions/Invites, and Performance.
- Fix update-check cache mutation by cloning cached results on every path.
- Back up your Bonghos home and external game folders before upgrading.

## [0.3.1-rc.1](https://github.com/Chansovisoth/Bonghos/releases/tag/v0.3.1-rc.1)

- Windows: keep the tray running when no browser is available, tighten the home ACL, detect missing game runtimes before launch, and reject wrong-platform Terraria/Bedrock imports.
- Playit on Windows: find the official CLI, use a named pipe for the agent, poll claims in the background, and name offline agents instead of blaming their version.
- Fix Bedrock downloads stalled by the default user agent, discover Java in Windows install locations, and refresh Hytale auth status after token rejection.
- Back up your Bonghos home and external game folders before upgrading.

## [0.3.0](https://github.com/Chansovisoth/Bonghos/releases/tag/v0.3.0)

- Manage Minecraft Java, Bedrock, Hytale, and Terraria servers from the same Linux panel.
- Open Schedules and Backups without selecting a server. System → Performance shows host metrics and resource usage for each running server.
- Revoke pending invitations and manage active sessions. The Users page shows the Pending invitations section only when there are pending invitations.
- Back up your Bonghos home and external game folders before upgrading. Windows builds remain available as a preview.

## [0.3.0-rc.6](https://github.com/Chansovisoth/Bonghos/releases/tag/v0.3.0-rc.6)

- Published the next 0.3.0 release candidate for Linux and the native Windows preview. See RC5 below for the feature and upgrade notes.

## 0.3.0-rc.5

- Added portable Linux and Windows builds, native Windows console validation, and backup progress.
- Provider-registered bot destinations wait for approval. Existing destinations without explicit routes may need approval again.
- Schedules stop running if their owner loses scheduling permission. An authorized editor can adopt a schedule whose owner is unavailable.
- Official Bedrock and Terraria archives retain a SHA-256 digest per URL. If upstream replaces a file, verify its new digest independently before approving it with `bonghos download approve URL SHA256`.
- Limited viewer responses and tightened outbound connections and helper execution.


These notes follow this branch. See [GitHub Releases](https://github.com/Chansovisoth/Bonghos/releases) for all published versions.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

- Linux setup now defaults to an installer checkout alongside servers, backups and system data. Run `bonghos update` to update from a clean tracking branch.
- Added a native Windows x64 preview with a local setup wizard, tray, optional service and signed update verification.
- Added Owner controls to restart the Web UI, restart Bonghos with its active games, or shut down gracefully.

- Removed linked servers stay out of automatic discovery. Their files remain available for manual linking, and active servers must be stopped before removal.
- Promoted the multi-game RC4 source to `main`. See the [previous single-server changelog](https://github.com/Chansovisoth/Bonghos/blob/5f6eab8e9b194149c0ec80aece75a1a7b4d23594/source/docs/CHANGELOG.md) for earlier releases.
- Upgrades stop early when a legacy external backup directory needs to be moved.

### CLI

- Restored background panel startup and `bonghos web` controls. The installer can add a per-user shortcut for the selected data folder.
- Added `server status`, multi-server service status, and optional server targeting when verifying a backup.
- Reject invalid restore scopes and force-stop arguments. Direct consoles detach on EOF, first-run setup exits on closed input, and password reset revokes sessions in the same database transaction.

### Documentation

- Updated the login page, schedule editor, permissions and service descriptions to reflect support for multiple games.
- Shortened setup and added separate [RC4 instructions](RC4.md) for game requirements, first login, upgrades and recovery.

## [0.3.0-rc.4](https://github.com/Chansovisoth/Bonghos/releases/tag/v0.3.0-rc.4) — 14 December 2026

- Added Terraria support, including worlds, backups, updates and Playit tunnels.
- Added the LAN address to About, improved Hytale runtime selection and hid incomplete projects.
- Updated Go and SQLite, tightened game launch and console permissions, and corrected access to Activity.
- Review existing role grants and Java paths before upgrading. [Read the upgrade notes](https://github.com/Chansovisoth/Bonghos/releases/tag/v0.3.0-rc.4).

## Earlier development notes

See [GitHub Releases](https://github.com/Chansovisoth/Bonghos/releases) for the intervening versions.

### Fixed (reported from a live modded server)

- The supervisor looked up its active project in an `app_state` table that does
  not exist in the schema, so it could not find the project to run. A new test
  now prepares every SQL statement in the tree against a migrated database, so
  this whole class of drift fails at `go test` rather than in front of a user.
- The Activity page failed with `no such column: created_at`; the column is
  `occurred_at`. Caught by the same test, plus an API test for the endpoint.
- Console history never replayed. History was bounded by lines (500) while the
  frame limit is bytes (64 KiB), so a modded boot overflowed one frame and the
  write error was ignored, leaving connecting clients with no backlog at all.
  History is now bounded by bytes as well as lines and replayed in chunks.
- Console output carried raw PTY escape sequences into the browser and the
  stored history. They are now stripped, including carriage-return overwrites
  from progress bars; Minecraft colour codes are preserved and the raw log file
  keeps everything.
- JVM detection treated a generated `user_jvm_args.txt` as authoritative for
  ServerPackCreator packs, so edits were discarded when the pack regenerated it
  at launch. Detection now recognises a script that regenerates its argument
  file and uses the variable that actually owns the settings.
- `-Xms(\S+)` swallowed the closing quote in `JAVA_ARGS="-Xmx4G -Xms4G"`,
  corrupting the assignment when memory was saved.
- `UpdateJVMArgFile` applied the second substitution to the original line,
  discarding the first, so with both values on one line the Xms change was
  silently lost.
- CPU samples could record about 1.8e19 when the process tick counter went
  backwards. The calculation now guards counter resets, PID reuse, unreadable
  `/proc`, and NaN, and clamps to the available cores.
- Player polling issued `list` every twelve seconds into the operator's
  console. Bookkeeping commands are now suppressed from the console stream
  while still being parsed and logged. The suppressible list is closed, so
  nothing can be run invisibly.

### Added

- TOTP enrolment now shows a scannable QR code: block characters in the
  terminal during `bonghos setup` and `bonghos admin create`, and an SVG on the
  Web UI activation page. The QR encodes the same `otpauth://` URI as before.
  Rendering is best-effort — a non-interactive or narrow terminal, or any
  encoding failure, falls back to the secret and URI and never interrupts
  account creation. The QR is generated server-side, so the browser needs no
  JavaScript QR library and enrolment keeps working offline. The secret and URI
  are still never written to the audit trail or application logs.
- A durable server event timeline (`server_events`, `GET /api/events`)
  recording starting, startup progress, ready, stop, force stop, crashes,
  backups and restores, plus recognised failures such as an unaccepted EULA, a
  port already in use, the wrong Java version or too large a heap. Startup
  phases are recorded once per run rather than once per matching log line.
- Overview is now the single live dashboard: server state, Java PID, uptime,
  CPU, process and host memory, disk, load, players, service status, CPU and
  memory trends, and the recent timeline. Host and Performance are demoted to
  detail views and no longer clutter the navigation.
- The Configuration page names the file that actually controls the JVM
  settings, explains when a pack regenerates its argument file, and links
  straight to that file in the editor.
- Vendored `rsc.io/qr` (BSD-3-Clause) under `source/third_party/qr`, consistent
  with the other vendored dependencies, so builds stay offline-reproducible.

## [0.1.1] — 2026-08-03

### Fixed

- Live updates never worked. The frontend sent `{"type": "subscribe"}` while the
  WebSocket hub read the `action` key, so no client subscribed to anything and
  console output, performance charts, import and backup progress, player updates
  and activity silently never arrived. The hub now accepts either key, the
  frontend sends the canonical one, and CI checks that the two sides agree.
- Restoring a backup through the Web UI replaced live server files without
  taking an emergency pre-restore copy first. The CLI did this correctly; the
  HTTP handler called `Restore` directly. Restore now creates a verified full
  backup first and refuses to continue if that fails.
- Restore scope was silently ignored. The UI sent `world` while the backend
  compared against `world_only`, so a world-only restore became a full restore
  that overwrote mods and startup scripts. Scope names are normalized and
  unknown values are rejected instead of defaulting to a full restore.
- Backup archives could overwrite each other. Names use one-second resolution,
  so the emergency copy taken immediately before a restore could collide with an
  existing archive and invalidate its stored checksum. Names now disambiguate
  with the backup ID and the manager refuses to overwrite.
- Listing schedules required only `server.view`, and the audit trail and host
  page were readable by every role. None of these belong to a Member's five
  permitted actions or a Viewer's view list. Backups were also removed from the
  Viewer role.
- Player actions were built by an inline switch that had drifted from
  `minecraft.PlayerCommand`, so `ban_ip`, `pardon_ip` and `send_message` were
  rejected by the API despite being implemented. All callers now share one set
  of validated templates.
- The file manager never enforced a text-editing size limit, and new projects
  did not default to recovering after an unclean shutdown.

### Added

- API tests driving the real HTTP handler through `httptest`, covering login,
  resistance to account enumeration, CSRF rejection, session revocation,
  disabled accounts, the exact Member and Viewer restrictions, Owner
  protections, and restore safety and scope handling. The previous release
  claimed an end-to-end suite that existed only as an uncommitted script.
- Importing an existing directory now refuses when a Java process is already
  running in it, on both the API and CLI paths. Detection is best-effort: it
  reads `/proc`, so it only sees the current user's processes.
- Drag-and-drop archive upload with real progress, speed, estimated time
  remaining and a working Cancel button, uploading through `XMLHttpRequest`
  so the transfer can be observed and aborted.
- The two-step login flow: credentials, then the authenticator code. Step one
  contacts nothing, so the interface reveals no more than the API does.
- Per-page WebSocket subscriptions that unsubscribe on navigation and
  re-subscribe after a reconnect.

### Fixed after the v0.1.1 review

- A world-only restore resolved the world directory from the *destination*
  server.properties. If `level-name` changed after the backup was taken, the
  restore looked for the new name, matched nothing in the archive and reported
  success while changing nothing. The archive's own server.properties is now
  authoritative, and a scoped restore that matches nothing fails loudly instead
  of silently doing nothing.
- URL downloads ignored `free_space_reserve_mb`: the option existed and the
  downloader enforced it, but the handler never passed it through. Archive
  extraction never checked free space at all. Both now respect the configured
  reserve.
- Source builds stamped `0.1.0` regardless of the tag, because the version is
  declared separately in setup.sh, main.go and the Makefile. CI now fails if
  those three disagree with each other, with the documentation, or with the tag
  being released.
- The restore dialog claimed the previous files were kept alongside as
  `.bonghos-pre-restore`, but those are removed once each replacement succeeds.
  The durable undo is the emergency backup, and the dialog now says so.
- A world-only restore put the archived world back under its own name but left
  `level-name` naming a different one, so the server kept loading the old world
  and the operator saw no change after an apparently successful restore.
  Restoring a world now repoints `level-name` at it, and the API, CLI and UI
  report the change. `Manager.Restore` returns a `RestoreResult` describing what
  it did instead of only an error.

## [0.1.0] — 2026-08-02

First release. Bonghos is a free-forever, open-source, self-hosted web control
panel for modded Minecraft Java Edition servers on Linux, running natively with
no Docker or containers.

### Added

**Installation and updates**
- Root `setup.sh` providing guided install, `--dev`, `--build`, `--update`,
  `--update --pull`, `--repair`, `--uninstall`, `--home` and `--help`
- Fast-forward-only Git updates that never reset, clean, stash, merge or rebase
  local work, and stop safely on diverged history or uncommitted changes
- Updates that build and test in a temporary area before touching the installed
  runtime, install the executable atomically, and roll back on failed health
  verification
- Safety copies of the database and configuration before every update
- Root `Tutorial.txt` with complete copyable instructions

**Portable runtime**
- Runtime root resolved from `--home`, then `BONGHOS_HOME`, then `$HOME/bonghos`
- Runtime containing only `servers/`, `backups/` and `system/`
- Internal paths stored relative to the root, so the directory can be moved to
  another location or copied to another computer
- `bonghos doctor`, `doctor --repair` and `doctor --fix-permissions`
- Portable `bonghos export` and `bonghos import`, with optional secret
  inclusion behind an explicit typed confirmation
- Encryption key at `system/config/secret.key` (mode 0600) used for
  authenticated encryption of TOTP secrets, never logged or exposed by the API

**Accounts and authorization**
- Multiple accounts with mandatory RFC 6238 TOTP two-factor authentication
- Owner, Admin, Member and Viewer roles enforced in the backend
- Member limited to exactly: view status, start, stop, restart, view players
- Viewer read-only
- Final-Owner protection: the last Owner cannot be deleted or demoted
- Admin-created single-use, expiring invitations; no public registration
- Argon2id password hashing, encrypted TOTP secrets, hashed one-use recovery codes
- Anti-enumeration login with dummy verification work, generic errors and rate
  limiting
- Server-side sessions with HttpOnly and SameSite cookies, CSRF tokens and
  session revocation
- Audit logging of authentication, lifecycle, player, file, configuration,
  backup, schedule, user and portability events

**Server projects**
- Display names with generated, validated, permanent directory slugs
- Import by archive upload (drag-and-drop or file picker), server-side URL
  download, local archive path, or existing directory (copy, move or link)
- Streaming uploads and downloads with progress, speed, ETA and cancellation
- Server-side downloads that continue across browser disconnection
- Persistent operations in SQLite so the UI can reconnect and show progress,
  interruptions and failures
- Safe extraction: traversal, absolute path, Windows path, symlink and
  hard-link protection, decompression-bomb, size and file-count limits, and
  free-space checks
- SSRF protection: HTTPS by default, blocked loopback, private, link-local,
  multicast, unspecified and cloud-metadata addresses, rejected credentials in
  URLs, redirect revalidation and re-resolution, redirect limits, timeouts and
  size caps, with an Owner-managed trusted-domain allowlist
- Startup-script detection that inspects script contents rather than trusting
  filenames, ranks candidates, and detects blocking interactive prompts and
  offers a reviewable patch
- JVM configuration detection across argument files, shell variables and
  pack-specific files, with the controlling source file shown per value
- Safe JVM editing with validation, timestamped backups, atomic writes and
  comment preservation
- Server icons converted to exactly 64×64 PNG, served through an authenticated
  endpoint

**Runtime**
- systemd user services `bonghos.service` and `bonghos-minecraft.service`
- Supervisor owning the Minecraft process, pseudo-terminal, console stream,
  process group and runtime state
- `bonghos-minecraft.service` deliberately not enabled unconditionally at boot;
  the control plane starts it after validating the active project
- Restart policies (`never`, `on-failure`, `always`) with delay, exponential
  backoff and crash-loop protection, where requested shutdown intent always
  overrides the restart policy
- Graceful stop with `save-all flush`, escalation only after timeout, and
  process-group cleanup
- Boot autostart per project with configurable delay, unclean-shutdown recovery
  and duplicate-start prevention
- Optional on-demand tmux console session named exactly `bonghos`, created
  lazily by `bonghos console` only, never at boot or server start
- `bonghos console --direct` for tmux-free console access
- Killing the tmux session or server never stops, restarts or signals Minecraft
- Framed local Unix-domain supervisor socket restricted to the Bonghos user

**Operations**
- Start, graceful stop, restart and force stop, serialized against conflicts
- Live console in the Web UI, CLI and tmux, all reaching the same supervisor
- Process and host monitoring with historical metrics, honestly labelling
  resident memory as RSS rather than Java heap
- Online and historical player lists from log parsing plus `list` polling only
  while subscribers are present
- Player actions (kick, ban, pardon, ban IP, whitelist, op, deop) using fixed
  command templates with validated parameters
- Persistent scheduler running without a browser, supporting once, hourly,
  daily, weekly, monthly, fixed interval and cron, with timezones, multi-step
  warning sequences, offline and missed-run policies, conflict handling,
  duplicate-run protection and full execution history
- Backups: full, world-and-player-data and configuration-only, online or
  offline, with `save-on` always restored after online backups
- Backup verification with checksums, retention policies with safety rules, and
  restore with emergency pre-restore backups and restore-as-new-instance
- Constrained file manager scoped to the server root
- Filesystem watching so manual SSH and SFTP edits are respected rather than
  overwritten

**Interfaces**
- Embedded Web UI served by the single Go executable, bound to `127.0.0.1` by
  default
- Authenticated WebSocket subscriptions per page, with all background work
  continuing when no browser is connected
- CLI covering serve, supervisor, console, doctor, setup, users, servers,
  backups, export, import, service management and version

### Security

- Canonical path containment everywhere, never string-prefix comparison
- Argument arrays instead of shell string concatenation
- No arbitrary shell execution anywhere; the Web UI console is never a shell
- Security headers and a Content Security Policy for the embedded frontend
- Secrets never written to logs, audit records or API responses

### Notes

- The frontend is dependency-free HTML, CSS and JavaScript rather than the
  React, TypeScript, Vite and Tailwind stack originally specified, so the
  project builds reproducibly offline with no JavaScript supply chain. The
  rationale is documented in `source/web/README.md`.
- Go dependencies are vendored under `source/third_party/`.
- The SQLite driver requires cgo. Builds must use `CGO_ENABLED=1`; a
  `CGO_ENABLED=0` build compiles and starts but fails on the first database
  access. Cross-compiling for ARM64 needs `gcc-aarch64-linux-gnu`.

### Known limitations

- Not yet verified against a real modded Minecraft server on real hardware;
  test fixtures are synthetic
- Supervisor crash and restart behaviour, boot autostart, unclean-shutdown
  recovery, tmux console lifecycle, restore and retention pruning are
  implemented and manually exercised, but not yet covered by automated
  integration tests
- systemd integration was validated in an environment without a live user
  manager
- ARM64 builds are produced by the toolchain but untested on ARM hardware
- Interrupted URL downloads restart from zero; range-based resumption is
  designed for but not implemented
- `export --include-secrets` is not separately passphrase-encrypted in v0.1.0;
  protect those archives like password files
- One Minecraft server runs at a time

### Deferred

CurseForge browsing, search, API keys and project-link resolution; Modrinth
browsing; vanilla Java and Bedrock server types; multiple simultaneously
running servers; multiple physical nodes; in-game metrics such as TPS and MSPT.

### Never planned

Docker or any container runtime; billing or subscriptions; public registration;
browser shell access; automatic router, firewall, port-forwarding or tunnel
configuration; required telemetry.

[Unreleased]: https://github.com/Chansovisoth/Bonghos/compare/v0.3.0-rc.4...main
[0.1.1]: https://github.com/Chansovisoth/Bonghos/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/Chansovisoth/Bonghos/releases/tag/v0.1.0
