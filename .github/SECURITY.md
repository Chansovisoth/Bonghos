# Security policy

## Report a concern privately

Use the contact options on [the maintainer’s profile](https://github.com/Chansovisoth) to request a private channel. Keep security details out of public issues, discussions and pull requests.

Include the Bonghos version, Linux distribution, affected feature, expected behavior, observed impact and a minimal example using test data. Remove passwords, keys, enrollment links, QR codes, session cookies, tokens and recovery codes from every attachment.

Expect an acknowledgement within a few days and an assessment shortly afterward. Reporters receive credit in the advisory unless they request anonymity.

## Versions and scope

Security fixes land on the latest release. Check the [release list](https://github.com/Chansovisoth/Bonghos/releases) and specify the exact tag or commit, especially when testing a prerelease.

[Supported versions on the default branch](https://github.com/Chansovisoth/Bonghos/security/policy)

Reports about sign-in, role enforcement, file access, archives, server downloads, game controls and the supervisor are welcome. Issues in game software, Java or mods belong with their respective maintainers. Existing root or service-account access, resource exhaustion from operator settings and deliberate public exposure without firewall protection fall outside the panel’s security boundary.

## Protect an installation

- Run Bonghos under a dedicated, unprivileged Linux account. Treat games, mods, startup scripts and restored files as executable software.
- Keep the panel on loopback and use [SSH for administration](../README.md#open-the-panel). Publish only the intended game ports.
- Grant the minimum permissions needed. Review customized roles after updates and check `system/logs/audit.log` periodically.
- Protect `system/config/secret.key` with the database and test recovery from a private backup.
