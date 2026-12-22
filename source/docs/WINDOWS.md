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
| Minecraft Bedrock | Download the Windows build or import a package with `bedrock_server.exe`. |
| Hytale | Use Java 25, `Server\HytaleServer.jar` and `Assets.zip`. Complete Hytale authorization when prompted. |
| Terraria | Use the Windows package with `TerrariaServer.exe`. Keep worlds and settings inside the server folder. |

## Move or update

- Back up `system`, `servers`, `backups` and any linked folders together. Protect `system\config\secret.key` and `system\data\bonghos.db`.
- Shut down Bonghos before moving the folder. If you chose separate storage, `bonghos.home` beside the executable points to that folder. Update the path if it changes. Review external paths and JDKs, then run `service repair` if registered.
- Run `.\bonghos.exe update` with the panel running, or use the tray. The updater verifies the signed checksum manifest and ZIP before stopping games. It keeps a recovery snapshot in `system\temp`. Development builds without a pinned key require manual updates.
- To update manually, shut down Bonghos, verify the new package and replace only `bonghos.exe`. Keep a copy of the old executable and data until you have tested the new version.

## Maintainer checks

Build the embedded assets and compile with CGO enabled and a Windows x64 GCC toolchain. The CI job tests a portable home with spaces and Unicode, SQLite, setup, permissions and launch configuration.

Before publishing, test both Windows targets with each real game. Check first run, tray and headless operation, service permissions, console, graceful stop, backup and restore, moving drives, server deletion, update and rollback. Verify a changed ZIP is rejected. Test host reboot and service repair after moving the installation.

Prereleases can include an unsigned ZIP for manual installation. To publish the signed Windows update package, set `BONGHOS_WINDOWS_VERIFIED` to `true` and configure `BONGHOS_RELEASE_SIGNING_KEY` with a private Ed25519 PEM key in GitHub Actions secrets. Keep the same signing key across upgrades. The build embeds its public key and signs `SHA256SUMS.txt` to authenticate the update manifest.
