# PeraPera

English | [简体中文](README.zh-CN.md)

[![CI](https://github.com/27Aaron/PeraPera/actions/workflows/release.yml/badge.svg)](https://github.com/27Aaron/PeraPera/actions/workflows/release.yml) [![Release](https://img.shields.io/github/v/release/27Aaron/PeraPera)](https://github.com/27Aaron/PeraPera/releases) [![Docker Image](https://img.shields.io/badge/docker-ghcr.io%2F27Aaron%2FPeraPera-2496ED?logo=docker&logoColor=white)](https://github.com/27Aaron/PeraPera/pkgs/container/perapera) [![Go Version](https://img.shields.io/github/go-mod/go-version/27Aaron/PeraPera?logo=go)](https://go.dev/)

A self-hosted console for daily reading challenges and weekly reward claims. Account data stays in a local SQLite database, and notifications go through Bark, Telegram, ServerChan or PushPlus.

The console UI is Chinese-only; menu names below include the Chinese labels.

## Features

- **Daily reading challenge**: runs at a set time for a set number of minutes each day. It checks first: if you already read at least 1 minute that day, the run is skipped (can be turned off). Leave the book list empty to read a random shelf book, or pick a few. Runs can also be started manually; an interrupted run resumes on the next start.
- **Automatic reward claims**: pick a reward tier and prize once; the same prize is claimed every week as soon as it is unlocked.
- **Notifications**: Bark, Telegram, ServerChan (Server酱) and PushPlus, sent when a run completes, is interrupted or fails.
- **Local account storage**: log in by scanning a QR code. Credentials and settings stay in a local SQLite database.
- **Multiple accounts**: manage several accounts; each has its own reading challenge and reward settings.
- **Optional password protection**: set a console username and password to require login. Sessions last 7 days; changing them and restarting signs out existing sessions. Cookies are SameSite, and cross-origin requests are rejected. Without a password, only loopback names, IP-literal `Host` values, and names listed in `PERAPERA_ALLOWED_HOSTS` are accepted, so a hostile page cannot reach the console through DNS rebinding.
- **Run log**: filter by account and level to see scheduling, credential renewal, reading reports and notification results.
- **Web console**: light and dark themes, responsive on phones.

## Quick start

Open <http://127.0.0.1:8080> after starting. Account data defaults to `data/perapera.db` in the current directory.

### Docker

```bash
docker run -d --name perapera \
  -p 8080:8080 \
  --stop-signal SIGINT \
  -e PERAPERA_HOST=0.0.0.0 \
  -v perapera-data:/data \
  ghcr.io/27aaron/perapera:latest
```

> `--stop-signal SIGINT` lets the app shut down cleanly when the container stops instead of being killed after the timeout.

The container listens on `0.0.0.0`, so anyone who can reach port 8080 can manage accounts and read credentials. If the port is open to your LAN or the internet, add `-e PERAPERA_USERNAME=... -e PERAPERA_PASSWORD=...` to require login. Without a password, the app prints a warning at startup.

The repository also ships a `compose.yaml`; clone it and run `docker compose up -d`.

### Prebuilt binaries

Download a build from [Releases](https://github.com/27Aaron/PeraPera/releases). Builds are published for Linux, macOS and Windows on amd64 and arm64.

```bash
chmod +x perapera-<platform>
./perapera-<platform>
```

### Nix

Run or install the program from the flake:

```bash
# Run without installing
nix run github:27Aaron/PeraPera

# Install into the current profile
nix profile install github:27Aaron/PeraPera
```

Or add it as an input to your own flake:

```nix
{
  inputs.perapera.url = "github:27Aaron/PeraPera";
}
```

### From source

```bash
go run ./cmd/perapera
# or
go build -o perapera ./cmd/perapera && ./perapera
```

Requires Go 1.27 or later. `nix develop` provides a ready development shell.

## Getting started

1. **Add an account**: go to My Accounts (我的账号), click Add Account (添加账户), and scan the QR code.
2. **Set up the reading challenge**: open Reading Challenge (阅读挑战), optionally pick books, set the daily start time and duration, and save.
3. **Turn on the schedule**: enable the daily reading switch (每天自动参与阅读挑战).
4. **Choose rewards**: on My Reading (我的阅读), pick a prize for a reward tier.
5. **Set up notifications**: fill in a channel under Notifications (推送设置) and send a test message.
6. **Check the log**: when something goes wrong, filter Run Log (运行日志) by account and level first.

## How it behaves

- A run reports progress every 30 seconds; the page shows the current progress.
- Stopping a run yourself prevents an automatic retry that day. A crash, restart or abnormal exit resumes it on the next start.
- When a session expires, the app renews it and saves the new credentials immediately. If renewal keeps failing, refresh the account on My Accounts and scan the QR code again if needed.
- The daily start time uses the process time zone. The Docker image defaults to `Asia/Shanghai`; a binary uses the system zone, so set `TZ=Asia/Shanghai` on a UTC server.
- Deleting an account removes only local data (credentials, reading settings, run log entries and reward choices). The upstream account is not affected.
- Data lives in `data/perapera.db`. Back up the whole `data/` directory, preferably with the service stopped.

## Configuration

Copy `.env.example` to `.env`, or set environment variables:

| Variable | Default | Purpose |
| --- | --- | --- |
| `PERAPERA_HOST` | `127.0.0.1` | Listen address; use `0.0.0.0` in a container |
| `PERAPERA_PORT` | `8080` | Web port |
| `PERAPERA_DB` | `data/perapera.db` | SQLite database path |
| `PERAPERA_USERNAME` | empty | Console login username; set together with the password |
| `PERAPERA_PASSWORD` | empty | Console login password |
| `PERAPERA_ALLOWED_HOSTS` | empty | Extra DNS `Host` names (comma-separated) accepted while no password is set; loopback names and IP addresses are always accepted, other DNS names are rejected |
| `TZ` | system time zone (`Asia/Shanghai` in the image) | Time zone used for the daily schedule |

## Development

```bash
nix develop
go test ./...
go build ./...
gofmt -l .
```

## Changelog

- [Release notes](CHANGELOG.md) (in Chinese)

## Disclaimer

This project is for personal learning and research only. Follow the upstream service's user agreement and keep usage at a reasonable rate. You are responsible for any account, data or other issues that arise from using this project.
