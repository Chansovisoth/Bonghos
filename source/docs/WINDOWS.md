# Native Windows preview

Targets Windows 11 x64 and Windows Server 2025 x64. Native Windows Server CI covers setup, console transport, and portable storage. Real multiplayer and desktop tray testing are still pending. No WSL, Bash or separate database server is required.

## Start with the desktop

1. Extract the Windows ZIP to a private, writable NTFS folder, for example `D:\Bonghos`. Keep it out of shared and cloud-synced folders.
2. Open `bonghos.exe`. Choose a data folder in the loopback setup wizard. Accept the suggested folder to keep everything together.
3. Create the Owner, scan the authenticator code and save your recovery codes. Sign in and choose **Servers → Create Server**.

The tray menu opens the panel and data folder. **Check for Updates…** can install signed updates after confirmation. Unsigned previews use the manual download. [Restart and shutdown controls](TECHNICAL.md#panel-controls) also appear in Settings.

## Start without a desktop

From PowerShell in the extracted folder, run

```powershell
.\bonghos.exe setup
.\bonghos.exe web start
.\bonghos.exe web status
```

Use `.\bonghos.exe --home D:\GameData setup` for a separate home. Pass the same option before subsequent commands. For remote administration, tunnel to `127.0.0.1:8080` over SSH. Keep the panel off the public internet.

For automatic startup, stop the games and panel, then run `.\bonghos.exe service install` and `.\bonghos.exe web start` from an elevated terminal. The service uses the `NT SERVICE\Bonghos` account. Give it read and execute access to the program and JDK, plus write access to any external game folders. Use `service status`, `service repair` or `service uninstall` from an elevated terminal. Keep service files in a location writable only by trusted administrators.

## Games

| Profile | Windows files |
| --- | --- |
| Minecraft Java | Install the JDK required by your release, then download the server and review the EULA. |
| Modded Java | Choose a trusted Windows server pack with a `.bat` or `.cmd` launcher. Linux-only scripts need a Windows equivalent. |
| Minecraft Bedrock | Download the Windows build or import a package with `bedrock_server.exe`. Needs the Visual C++ Redistributable (x64): https://aka.ms/vs/17/release/vc_redist.x64.exe |
| Hytale | Use Java 25, `Server\HytaleServer.jar` and `Assets.zip`. Complete Hytale authorization when prompted. |
| Terraria | Use the Windows package with `TerrariaServer.exe`. Keep worlds and settings inside the server folder. The staged server is 32-bit and needs the runtimes below on a clean Windows install. |

Bonghos finds JDKs on `PATH`, in `JAVA_HOME`, in the registry entries JDK installers write, and in the usual install folders (Program Files and per-user program folders for Adoptium, Microsoft, Oracle, Zulu, Corretto and others, plus IDE-managed `.jdks`, Scoop, and the Minecraft launcher runtime). If none of those apply, extract a JDK into a `java` folder inside the Bonghos data folder or next to `bonghos.exe`, for example `D:\Bonghos\java\jdk-25\bin\java.exe` (an extra wrapper folder from "Extract All" is fine); it is discovered from there without changing `PATH` or `JAVA_HOME`. For the Windows service, grant `NT SERVICE\Bonghos` read and execute access to that folder as well.

### Terraria runtime prerequisites (clean Windows)

Verified 2026-12-24 on a clean Windows Server 2025 guest with Terraria 1.4.6.2. Without these, the server fails with missing `msvcr100.dll`, `msvcp100.dll`, `d3dx9_41.dll`, `X3DAudio1_7.dll`, then a missing `Microsoft.Xna.Framework` 4.0.0.0 assembly, and may sit behind a native error dialog while Bonghos reports it as already running. Install, in order:

1. Visual C++ 2010 SP1 Redistributable MFC Security Update, **x86** — https://www.microsoft.com/en-us/download/details.aspx?id=26999
2. DirectX End-User Runtimes (June 2010 offline package) — https://www.microsoft.com/en-us/download/details.aspx?id=8109
3. Microsoft XNA Framework Redistributable 4.0 Refresh — https://www.microsoft.com/en-us/download/details.aspx?id=27598

If a failed Terraria launch is stuck behind an error dialog, close that process before starting the server again.

`bonghos doctor` checks these runtimes and the home folder ACL; `bonghos doctor --repair` tightens a home that other local accounts can read. Importing a Linux Terraria or Bedrock package on Windows is rejected with the package to use instead.

## Move or update

- Back up `system`, `servers`, `backups` and any linked folders together. Protect `system\config\secret.key` and `system\data\bonghos.db`.
- Shut down Bonghos before moving the folder. If you chose separate storage, `bonghos.home` beside the executable points to that folder. Update the path if it changes. Review external paths and JDKs, then run `service repair` if registered.
- Run `.\bonghos.exe update` with the panel running, or use the tray. It shows the current version, target and channel and asks before installing (`--yes` skips the prompt and is required in non-interactive sessions; `--check` only reports). The updater verifies the signed checksum manifest and ZIP before stopping games. It keeps a recovery snapshot in `system\temp`. Development builds without a pinned key require manual updates.
- Updates follow a sticky channel stored as `update_channel` in `bonghos.toml`: `stable` (default) or `prerelease`. `bonghos update --prerelease` switches to release candidates; plain `bonghos update` then keeps offering prereleases and the matching stable release. Switch back with `bonghos update --stable` — updates never downgrade, so the switch takes effect once stable catches up. See `bonghos update --help`.
- To update manually, shut down Bonghos, verify the new package and replace only `bonghos.exe`. Keep a copy of the old executable and data until you have tested the new version.

## Maintainer checks

Build the embedded assets and compile with CGO enabled and a Windows x64 GCC toolchain. The CI job tests a portable home with spaces and Unicode, SQLite, setup, permissions and launch configuration.

Before publishing, test both Windows targets with each real game. Check first run, tray and headless operation, service permissions, console, graceful stop, backup and restore, moving drives, server deletion, update and rollback. Verify a changed ZIP is rejected. Test host reboot and service repair after moving the installation.

Prereleases can include an unsigned ZIP for manual installation. To publish the signed Windows update package, set `BONGHOS_WINDOWS_VERIFIED` to `true` and configure `BONGHOS_RELEASE_SIGNING_KEY` with a private Ed25519 PEM key in GitHub Actions secrets. Keep the same signing key across upgrades. The build embeds its public key and signs `SHA256SUMS.txt` to authenticate the update manifest.
