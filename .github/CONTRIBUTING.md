# Contributing to Bonghos

[Search existing issues](https://github.com/Chansovisoth/Bonghos/issues) before opening a new one. Discuss larger changes first. For security concerns, [contact the maintainer privately](SECURITY.md).

## Set up a development checkout

Fork the repository and branch from `main` for normal contributions. For a change specific to a prerelease, check the target branch first. From the root of your checkout, run the following as a regular Linux user.

```bash
./setup.sh --dev
cd source
make web
make fmt-check
make vet
make test
make build
```

Use Go with automatic toolchain selection, GCC and Make. SQLite requires cgo. Keep module checksums enabled. For ARM64 cross-builds install `gcc-aarch64-linux-gnu` and run `make cross` and `make verify-binaries`.

For a local test install, use `make setup-dev` once in `source/` and then `make run`. Use a separate account or host if you already operate Bonghos. Skip service installation for a temporary test. [Preview the UI with sample data](../source/web/README.md#preview-with-sample-data).

## Keep changes focused

- Keep deployment native, unprivileged and free of required telemetry. Use systemd and the supervisor for process lifecycle. Use tmux only as a console client.
- Keep game files on disk and archives portable. Store managed paths relative to `BONGHOS_HOME` and check canonical path containment.
- Enforce permissions in the backend. Pass executable arguments separately. Keep shell access out of the panel, schedules and console. Exclude secrets from logs and test fixtures.
- Format Go with `gofmt`. Bound operations with timeouts, wrap errors with context, use structured logs and replace files atomically. Preserve user data and local Git changes.
- Keep the frontend in plain HTML, CSS and JavaScript. Test keyboard navigation, visible focus, contrast and reduced motion on desktop and mobile.

## Send a pull request

Cover the change with tests, including failure cases for permissions, files, archives, downloads and lifecycle actions. Update the relevant guides, `Tutorial.txt` and [changelog](../source/docs/CHANGELOG.md) when behavior changes.

Use an imperative commit subject, describe the user impact and list the checks you ran. Redact logs and screenshots. Contributions follow the [code of conduct](CODE_OF_CONDUCT.md) and [AGPL-3.0-only license](../LICENSE).
