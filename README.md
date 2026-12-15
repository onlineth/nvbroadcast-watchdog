<img src="assets/icon/icon.svg" width="64" align="right" alt="">

# nvbroadcast-watchdog

A small Windows tray app that keeps [NVIDIA Broadcast](https://www.nvidia.com/en-us/geforce/broadcasting/broadcast-app/) running. It restarts Broadcast when it isn't running or when its log reports `Functionality failed, restart the app`.

Not affiliated with NVIDIA.

## Install

```powershell
winget install onlineth.NvBroadcastWatchdog
```

Or download from [Releases](https://github.com/onlineth/nvbroadcast-watchdog/releases): `..._setup.exe` (per-user installer with Start menu entry and uninstaller) or the standalone `.exe`.

## Usage

Run it once; it starts with Windows from then on. Click the tray icon for:

- **Restart Broadcast now**
- **Pause watching** / **Resume watching**. Watching also pauses itself after 3 restarts in 15 minutes.
- **Start with Windows**
- **Exit**

The log is at `%LOCALAPPDATA%\nvbroadcast-watchdog\watchdog.log`.

Flags: `--once` (single check), `--dry-run` (detect only), `--version`.

## Verify a download

```sh
gh attestation verify nvbroadcast-watchdog_<version>_windows_amd64.exe -R onlineth/nvbroadcast-watchdog
```

## Build

Every push and PR is tested. Pushes to `main` that change code or build files are tagged with the next patch version, built with GoReleaser, attested and released.

Local snapshot build:

```sh
docker run --rm -v "$PWD":/src -w /src golang:1.27-bookworm sh -c \
  'apt-get update -q && apt-get install -y -q nsis && git config --global --add safe.directory /src &&
   go run github.com/goreleaser/goreleaser/v2@v2.20.6 release --snapshot --clean'
```

Regenerate the icons after editing the SVGs:

```sh
docker run --rm -v "$PWD":/src -w /src ghcr.io/astral-sh/uv:0.9.30-python3.13-bookworm-slim uv run assets/icon/build.py
```

## License

[MIT](LICENSE)
