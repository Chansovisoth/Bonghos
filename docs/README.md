# Bonghos documentation

The complete guide includes search, section navigation and copyable commands. For offline use, open `docs/index.html` in your browser from a checkout or an extracted source release. [Read the guide online](https://chansovisoth.github.io/Bonghos/)

Expand **Quickstart** in the sidebar for requirements, installation, sign-in and your first game server. [Linux](https://chansovisoth.github.io/Bonghos/#install-linux) · [Windows](https://chansovisoth.github.io/Bonghos/#install-windows)

[Stable Linux release v0.3.0](https://github.com/Chansovisoth/Bonghos/releases/tag/v0.3.0) · [Windows 0.3.1-rc.10](https://github.com/Chansovisoth/Bonghos/releases/tag/v0.3.1-rc.10)

## Panel guide

- Choose a server and check its status, console and players. [Manage a game](https://chansovisoth.github.io/Bonghos/#panel-guide)
- Open **System → Performance** for host metrics and per-game resource usage. [Performance](https://chansovisoth.github.io/Bonghos/#performance)
- Edit files or change startup settings. Browse backups and schedules without selecting a server. [Configuration](https://chansovisoth.github.io/Bonghos/#configuration) · [Backups](https://chansovisoth.github.io/Bonghos/#backups) · [Schedules](https://chansovisoth.github.io/Bonghos/#schedules)
- Invite people, revoke pending invitations, review permissions and configure Playit.gg or notification bots. [Users](https://chansovisoth.github.io/Bonghos/#users) · [Settings](https://chansovisoth.github.io/Bonghos/#settings)
- Set up mandatory TOTP, add a passkey or FIDO2 security key, manage active sessions and recover a locked account. [Security](https://chansovisoth.github.io/Bonghos/#security)

## Linux

- [Quick installation](../README.md#linux) covers the guided installer and starting the panel.
- To use another drive, clone into a folder such as `/mnt/HDD1/bonghos/installer` and run `setup.sh --home /mnt/HDD1/bonghos` from that checkout.
- Run `bonghos update` to update from a clean tracking branch. If you use a pinned release or an older installation, run `./setup.sh --update --home /path/to/bonghos` from the new release’s source folder. Back up first and plan for downtime.
- [Terminal commands and service logs](../source/docs/TECHNICAL.md#terminal-reference)

## Windows

- [Desktop, headless and Windows service setup](../source/docs/WINDOWS.md)
- [Manual updates and moving a portable install](../source/docs/WINDOWS.md#move-or-update)

## Remote access

Open <http://127.0.0.1:8080> on the Bonghos host. To administer it over SSH, run this on your own computer with the host’s SSH login.

```bash
ssh -N -L 18080:127.0.0.1:8080 user@your-server
```

Keep the tunnel open and visit <http://127.0.0.1:18080>. [HTTPS and proxy settings](../source/docs/TECHNICAL.md#https-proxy-and-session-settings)

## Games, backups and recovery

- [Game requirements and first server](https://chansovisoth.github.io/Bonghos/#create-a-server)
- [Data folders, backups and recovery](../source/docs/TECHNICAL.md#storage-and-recovery)
- [Troubleshooting](https://chansovisoth.github.io/Bonghos/#troubleshooting)
