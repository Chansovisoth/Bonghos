# Bonghos documentation

The complete guide includes search, section navigation and copyable commands. For offline use, open `docs/index.html` in your browser from a checkout or an extracted source release. [Read the guide online](https://chansovisoth.github.io/Bonghos/)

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

- [Game requirements and first server](../source/docs/RC4.md#add-a-game)
- [Data folders, backups and recovery](../source/docs/TECHNICAL.md#storage-and-recovery)
- [Troubleshooting](../source/docs/RC4.md#troubleshooting)
