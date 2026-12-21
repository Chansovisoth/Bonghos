# Running Bonghos RC4

[Install RC4](../../README.md#install-bonghos) · [Open the panel](../../README.md#open-the-panel) · [Release files](https://github.com/Chansovisoth/Bonghos/releases/tag/v0.3.0-rc.4)

This guide covers Linux RC4 and updates in this checkout. See the [native Windows preview](WINDOWS.md) for Windows setup. The examples use the default installation at `~/bonghos`. [Terminal reference](TECHNICAL.md#terminal-reference)

## Before you install

- Use a regular account on 64-bit Linux. Ubuntu 24.04 LTS is the primary target. Setup builds Bonghos from source. Allow space for the build cache, your games and at least one full backup.
- Install Git before cloning (`sudo apt install git` on Ubuntu). The build also needs Go 1.22 or newer with automatic toolchain selection, GCC, tar and gzip. On systems with APT, setup offers to install missing packages. The first build downloads the Go toolchain and modules as needed.
- **Installing from an archive?** Get `Bonghos-0.3.0-rc.4-source.tar.gz` and `SHA256SUMS.txt` from the release. Run `sha256sum --check --ignore-missing SHA256SUMS.txt` in the download folder and look for `OK` beside the archive name. Extract it, enter the folder containing `setup.sh` and run `bash setup.sh`. A standalone binary skips the guided installer.
- To store games on another drive, run `./setup.sh --home /mnt/games/bonghos` during installation. Use the same `--home` option when updating or repairing.

## Add a game

Open **Servers → Create Server**. Use a separate folder and a free listening port for each game. Only install packages and scripts you trust. They run with your Linux account’s permissions.

| Game | What to choose | Before starting |
| --- | --- | --- |
| Minecraft Java | **Download from Minecraft** and select a release. | Install the Java version requested by that release and review the EULA. |
| Modded Minecraft Java | Import the server pack or an existing directory. | Check the startup script, Java version and memory limit. Use the server edition of the pack. |
| Minecraft Bedrock | **Download from Minecraft** or **Use a Bedrock ZIP on the host**. | The Linux package needs x86-64. Check all UDP ports for conflicts. |
| Hytale | **Download from Hytale** or import the official archive. | For the built-in download, use Linux x86-64 and Java 25. Approve the download, then authenticate the running server in **Overview** or **Console**. |
| Terraria | **Download from Terraria** or import a vanilla server package. | Use Linux x86-64. The default port is TCP 7777. |

Open the new server and press **Start**. Check **Overview** and **Console** for startup progress. A first launch can take time while the game creates its world.

- **Switch servers** with the picker. Each browser tab keeps its own selection. **Set CLI default** separately changes the target of terminal commands without a server ID.
- **Invite players** using the game’s address and port. For an optional tunnel, link an agent in **Settings → Playit.gg** and choose the matching game and protocol. Keep port 8080 private.
- **Set up alerts** in **Settings → Bots**. Choose a Discord channel or Telegram topic, then select the server and events.

## Give someone access

Invite each person separately. Start with **Viewer** for monitoring. Review role permissions before granting console input, file access, configuration changes or restores. Each person needs an authenticator app.

To restrict everyone, including the Owner, to monitoring from the browser, set `web_monitor_only = true` in the existing `[web]` section of `~/bonghos/system/config/bonghos.toml` and restart the panel. Review existing schedules separately.

## Use the terminal

Run these commands as the account that installed Bonghos. Replace `2` with the ID from the list.

```bash
bh="$HOME/bonghos/system/bin/bonghos"
"$bh" server list
"$bh" server start --server 2
"$bh" console --server 2 --direct
```

For a custom location, use the installed binary and put `--home` before the command, for example `/mnt/games/bonghos/system/bin/bonghos --home /mnt/games/bonghos doctor`.

## Protect your saves

1. Stop the game for a consistent backup. In **Backups**, create a **full** backup and verify it. Keep another copy off the host.
2. Test a restore to a separate location before relying on the backup. Stop the destination server before restoring. Keep a copy of its current saves.
3. For a complete panel recovery, stop the games and panel, then copy all of `~/bonghos` and any external storage. Keep `system/data/bonghos.db` and `system/config/secret.key` together and private. A game backup alone cannot recover your accounts.

After moving an installation, run `./setup.sh --repair --home /new/path/bonghos` from the source folder. Check paths, permissions and ports before starting any game.

## Update Bonghos

Check the target [release notes](https://github.com/Chansovisoth/Bonghos/releases) for migration steps. Back up the installation first. Test the upgrade on a copy, especially when moving from a single-server version. Stop all games and close any foreground panel before updating.

If the older panel uses a custom backup directory, use that version’s `bonghos backup storage move` command to move the archives back to `BONGHOS_HOME/backups` before upgrading. The installer checks for this setting before stopping services.

**Installed from a tag or ZIP?** Extract the new source into a fresh directory. From that directory run the following command. It installs the version in that folder.

```bash
./setup.sh --update
```

**Following a Git branch?** Run `bonghos update`. It fast-forwards the recorded checkout and runs the installer’s tests and build. It requires a clean branch with an upstream. It never switches release tags.

Older installations can keep a separate source folder. Update once with `./setup.sh --update --home /path/to/bonghos` from this checkout. If the source was deleted, clone a replacement into an empty directory and run `bonghos update --source /path/to/installer`. The installed panel keeps working without the checkout.

Only the installer uses `system/config/installer.path`. It records a relative location for a nested checkout. A custom home outside the checkout keeps an absolute reference. The installer, local pointer files, temporary upgrades and Git metadata stay out of portable exports.

For RC4, make sure both the panel and game services can find Java. Check `/usr/lib/jvm`, `/opt/java` or a custom JDK on the service path. Review custom role permissions, which survive upgrades.

Start the panel again if needed, run `~/bonghos/system/bin/bonghos doctor` and confirm the server list before starting games. Keep your backup until you’ve checked your worlds.

## Troubleshooting

| Symptom | First check |
| --- | --- |
| Setup refuses to run as root | Sign in as the account that will own the games and run `./setup.sh` there. |
| Go cannot select the toolchain | Check `go version` and `go env GOTOOLCHAIN`. Allow automatic downloads or install the version in `source/go.mod`. |
| Panel won’t load | Check the service below. For remote access, keep the [SSH connection](../../README.md#open-the-panel) open and use the local port 18080. |
| No user service | Use `~/bonghos/system/bin/bonghos serve` in the foreground. To recreate services, run `./setup.sh --repair`. |
| Login code fails | Check the clocks on the phone and host, then try a fresh code or one unused recovery code. |
| Game stops on launch | Read the first error in **Console**. Check the Java version, available memory, port and game license. |

```bash
systemctl --user status bonghos.service
journalctl --user -u bonghos.service -n 50 --no-pager
```

For startup before login, an administrator can enable lingering for the installing account with `sudo loginctl enable-linger "$USER"` while signed in as that user.

[Request help](https://github.com/Chansovisoth/Bonghos/issues/new/choose) with your version and a short, redacted error. [Report security concerns privately](../../.github/SECURITY.md).
