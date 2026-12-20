# Bonghos

Bonghos is a self-hosted control panel for game servers. Manage players, follow the live console, schedule restarts and restore backups from your browser.

**[RC4](https://github.com/Chansovisoth/Bonghos/releases/tag/v0.3.0-rc.4)** runs Minecraft Java, Minecraft Bedrock, Hytale and Terraria side by side. It’s a prerelease. For the stable build, see [v0.2.0](https://github.com/Chansovisoth/Bonghos/releases/tag/v0.2.0).

[Game setup](source/docs/RC4.md#add-a-game) · [Backups](source/docs/RC4.md#protect-your-saves) · [Updates](source/docs/RC4.md#update-bonghos) · [Troubleshooting](source/docs/RC4.md#troubleshooting)

## Install Bonghos

Use a **regular Linux account** on x86-64 or ARM64. You’ll need Git, internet access and an authenticator app. [Check build tools and game requirements](source/docs/RC4.md#before-you-install) before you begin.

For a **new installation**, run these commands on the server. [Already installed?](source/docs/RC4.md#update-bonghos)

```bash
git clone --depth 1 --branch main https://github.com/Chansovisoth/Bonghos.git ~/bonghos-source
cd ~/bonghos-source
./setup.sh
```

1. Review the dependency prompts. Press **Enter** to keep your games and backups in `~/bonghos`, separate from the source code.
2. Create the **Owner** account. Scan the QR code, enter the six-digit code and save your recovery codes somewhere private.
3. Accept the systemd user services. Start the panel and enable it for future logins.

```bash
systemctl --user enable --now bonghos.service
```

If you skipped the services, run `~/bonghos/system/bin/bonghos serve` and keep that terminal open.

For the original RC4 release, use the tag `v0.3.0-rc.4` in the clone command.

## Open the panel

**On the server**, open <http://127.0.0.1:8080>.

**From another computer**, replace `user@your-server` with your SSH login and run the command below. Leave the connection open and visit <http://127.0.0.1:18080>.

```bash
ssh -N -L 18080:127.0.0.1:8080 user@your-server
```

Sign in and choose **Servers → Create Server**. [Pick a game](source/docs/RC4.md#add-a-game), finish its setup and press **Start**. Share only the game address with players. Keep the panel port private.

## About this checkout

**Status: v0.3.0-rc.4** · [Offline guide](Tutorial.txt)

The `main` branch includes the latest CLI and sign-in copy updates on top of RC4. The [terminal reference](source/docs/TECHNICAL.md#terminal-reference) covers background startup, service logs and per-game commands.

[Technical reference](source/docs/TECHNICAL.md) · [Changes](source/docs/CHANGELOG.md) · [Contribute](.github/CONTRIBUTING.md) · [Report a security issue](.github/SECURITY.md)

Bonghos (បង្ហោះ) means *hosting* in Khmer. It’s free software under [AGPL-3.0-only](LICENSE) and runs without Docker, a subscription or a cloud account.
