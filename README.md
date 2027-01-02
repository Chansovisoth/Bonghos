<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/bonghos-wordmark-dark.png">
    <img src="docs/bonghos-wordmark-light.png" width="209" height="34" alt="Bonghos">
  </picture>
</p>
<p align="center">A self-hosted control panel for game servers on Linux, with a Windows preview.</p>
<p align="center">
  <a href="https://github.com/Chansovisoth/Bonghos#linux"><img src="docs/readme-linux-v2.png" width="150" height="42" alt="Install on Linux"></a>
  <a href="https://github.com/Chansovisoth/Bonghos/releases/download/v0.3.1-rc.10/Bonghos-v0.3.1-rc.10-windows-amd64.zip"><img src="docs/readme-windows-v2.png" width="150" height="42" alt="Install the Windows preview"></a><br>
  <a href="https://chansovisoth.github.io/Bonghos/"><img src="docs/readme-docs-v3.png" width="304" height="42" alt="Docs"></a>
</p>

Run **Minecraft Java, modded Java, Bedrock, Hytale and Terraria** side by side. Manage the live console, players, scheduled tasks and backups from your browser.

**Status: v0.3.1-rc.10** · [Stable Linux downloads](https://github.com/Chansovisoth/Bonghos/releases/tag/v0.3.0) · [Windows 0.3.1-rc.10](https://github.com/Chansovisoth/Bonghos/releases/tag/v0.3.1-rc.10)

Open Schedules and Backups without selecting a server. See CPU and memory usage for running games under **System → Performance**, and manage pending invites and active sessions under **Users**.

## Install

### Linux

Install the stable release on the host as a regular user with Git installed.

```bash
git clone --depth 1 --branch v0.3.0 https://github.com/Chansovisoth/Bonghos.git ~/bonghos/installer
~/bonghos/installer/setup.sh
```

Choose a data folder and create the Owner account. If you accepted the systemd user service, start it with `systemctl --user enable --now bonghos.service`. Omit `--branch v0.3.0` if you want a checkout that tracks `main` for `bonghos update`. [Custom storage, updates and troubleshooting](https://chansovisoth.github.io/Bonghos/#install-linux)

### Windows

On Windows 11 x64 or Windows Server 2025 x64, download the [Windows ZIP](https://github.com/Chansovisoth/Bonghos/releases/download/v0.3.1-rc.10/Bonghos-v0.3.1-rc.10-windows-amd64.zip), extract `bonghos.exe` into a private, writable folder and open it to start the setup wizard. [Windows setup and updates](https://chansovisoth.github.io/Bonghos/#install-windows)

## Open the panel

Save your recovery codes during setup. On the host, open <http://127.0.0.1:8080> and choose **Servers → Create Server**. Share the game address with players and keep the panel private. [Remote access](docs/README.md#remote-access)

[Changelog](source/docs/CHANGELOG.md) · [Contribute](.github/CONTRIBUTING.md) · [Security](.github/SECURITY.md) · [AGPL-3.0-only](LICENSE)
