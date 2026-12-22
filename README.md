# Bonghos

Bonghos is a self-hosted control panel for game servers. Manage players, follow the live console, schedule restarts and restore backups from your browser.

**[RC6](https://github.com/Chansovisoth/Bonghos/releases/tag/v0.3.0-rc.6)** runs Minecraft Java, Minecraft Bedrock, Hytale and Terraria side by side. It’s a prerelease. For the stable build, see [v0.2.0](https://github.com/Chansovisoth/Bonghos/releases/tag/v0.2.0).

[Game setup](source/docs/RC4.md#add-a-game) · [Backups](source/docs/RC4.md#protect-your-saves) · [Updates](source/docs/RC4.md#update-bonghos) · [Troubleshooting](source/docs/RC4.md#troubleshooting)

## Install Bonghos

### Linux

Use a **regular Linux account** on x86-64 or ARM64. You’ll need Git, internet access and an authenticator app. [Check build tools and game requirements](source/docs/RC4.md#before-you-install) before you begin.

For a **new installation**, run these commands on the server. [Already installed?](source/docs/RC4.md#update-bonghos)

```bash
git clone --depth 1 https://github.com/Chansovisoth/Bonghos.git ~/bonghos/installer
~/bonghos/installer/setup.sh
```

1. Review the dependency prompts. Press **Enter** to keep your games and backups in `~/bonghos`, or enter a custom folder such as `/mnt/HDD1/bonghos`.
2. Create the **Owner** account. Scan the QR code, enter the six-digit code and save your recovery codes somewhere private.
3. Accept the systemd user services. Start the panel and enable it for future logins.

```bash
systemctl --user enable --now bonghos.service
```

If you skipped the services, run `~/bonghos/system/bin/bonghos serve` and keep that terminal open.

For a single folder on another drive, clone into `/mnt/HDD1/bonghos/installer` and select `/mnt/HDD1/bonghos` during setup. The installer keeps source separate from `servers`, `backups` and `system`. Keep the checkout for `bonghos update`. Existing installations can keep their current directories.

### Windows preview

The native build targets **Windows 11 x64** and **Windows Server 2025 x64**. Native Windows Server CI covers the portable setup and console. The unsigned Windows preview is available for manual installation.

Extract the preview ZIP into a private, writable folder such as `D:\Bonghos`. Double-click `bonghos.exe` and follow the local browser wizard. Save the recovery codes. The tray menu opens the panel, checks for updates and controls Bonghos. [Headless setup and moving your data](source/docs/WINDOWS.md)

## Open the panel

**On the server**, open <http://127.0.0.1:8080>.

**From another computer**, replace `user@your-server` with your SSH login and run the command below. Leave the connection open and visit <http://127.0.0.1:18080>.

```bash
ssh -N -L 18080:127.0.0.1:8080 user@your-server
```

Sign in and choose **Servers → Create Server**. [Pick a game](source/docs/RC4.md#add-a-game), finish its setup and press **Start**. Share only the game address with players. Keep the panel port private.

## About this checkout

**Status: v0.3.0-rc.6** · [Offline guide](Tutorial.txt)

In **System → Settings**, the Owner can restart the Web UI while games stay online, restart Bonghos and the running games, or shut them down. The [terminal reference](source/docs/TECHNICAL.md#terminal-reference) covers background startup, service logs and per-game commands.

[Technical reference](source/docs/TECHNICAL.md) · [Changes](source/docs/CHANGELOG.md) · [Contribute](.github/CONTRIBUTING.md) · [Report a security issue](.github/SECURITY.md)

Bonghos (បង្ហោះ) means *hosting* in Khmer. It’s free software under [AGPL-3.0-only](LICENSE) and runs without Docker, a subscription or a cloud account.
