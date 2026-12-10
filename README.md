# PeraPera

English | [简体中文](README.zh-CN.md)

[![CI](https://github.com/27Aaron/PeraPera/actions/workflows/release.yml/badge.svg)](https://github.com/27Aaron/PeraPera/actions/workflows/release.yml) [![Release](https://img.shields.io/github/v/release/27Aaron/PeraPera)](https://github.com/27Aaron/PeraPera/releases) [![Docker Image](https://img.shields.io/badge/docker-ghcr.io%2F27Aaron%2FPeraPera-2496ED?logo=docker&logoColor=white)](https://github.com/27Aaron/PeraPera/pkgs/container/perapera) [![Go Version](https://img.shields.io/github/go-mod/go-version/27Aaron/PeraPera?logo=go)](https://go.dev/)

A self-hosted console that automates reading challenges and weekly reward claims, and sends a notification when a run completes or fails. Account data stays in a local SQLite database.

## Features

- **Daily reading challenge**: runs every day at the configured time and duration; skips when at least 1 minute was already read that day; pick books or leave the list empty to choose a random shelf book; manual runs and resume are supported.
- **Automatic reward claims**: pick a tier and prize once; it is claimed every week as soon as it unlocks.
- **Notifications**: Bark, Telegram, ServerChan and PushPlus, sent when a run completes, is interrupted or fails.
- **Multiple accounts**: sign in with a QR code; each account keeps its own settings; optional console password.
- **Run log**: filter by account and level to see scheduling, renewal, reading reports and notification results.
- **Web console**: light and dark themes, phone-friendly.

## Quick start

Open <http://127.0.0.1:8080> after starting; data defaults to `data/perapera.db`.

### Docker

```bash
docker run -d --name perapera \
  -p 8080:8080 \
  --stop-signal SIGINT \
  -e PERAPERA_HOST=0.0.0.0 \
  -v perapera-data:/data \
  ghcr.io/27aaron/perapera:latest
```

If the port is reachable from your LAN or the internet, set `PERAPERA_USERNAME` and `PERAPERA_PASSWORD`; without a password, anyone who can reach the port can manage accounts. The repository also ships `compose.yaml`; run `docker compose up -d`.

### Prebuilt binaries

Download the build for your platform from [Releases](https://github.com/27Aaron/PeraPera/releases).

### Nix

```bash
nix run github:27Aaron/PeraPera
nix profile install github:27Aaron/PeraPera
```

### From source

```bash
go run ./cmd/perapera
# or
go build -o perapera ./cmd/perapera && ./perapera
```

Requires Go 1.27 or later.

## Usage

1. Add an account in My Accounts (我的账号) by scanning the QR code.
2. In Reading Challenge (阅读挑战), set the books, start time and duration, then enable automatic participation.
3. In My Reading (我的阅读), choose a reward tier.
4. In Notifications (推送设置), fill in the channel parameters and send a test message.
5. When something goes wrong, filter Run Log (运行日志) by account and level.

## Behavior

- Stopping a run manually prevents an automatic retry that day; a crash, restart or abnormal exit resumes it on the next start.
- An expired session is renewed and the new credentials are saved; if renewal keeps failing, refresh the account on the accounts page or scan the QR code again.
- Daily times use the process time zone. Docker defaults to `Asia/Taipei`; a binary uses the system zone, so set `TZ` if you need another zone.
- Deleting an account removes only local data; the upstream account is not affected.
- Back up the whole `data/` directory, preferably with the service stopped.

## Configuration

Copy `.env.example` to `.env`, or set environment variables:

| Variable | Default | Purpose |
| --- | --- | --- |
| `PERAPERA_HOST` | `127.0.0.1` | Listen address; use `0.0.0.0` in a container |
| `PERAPERA_PORT` | `8080` | Web port |
| `PERAPERA_DB` | `data/perapera.db` | SQLite database path |
| `PERAPERA_USERNAME` | empty | Console login username; set together with the password |
| `PERAPERA_PASSWORD` | empty | Console login password |
| `PERAPERA_ALLOWED_HOSTS` | empty | Extra DNS `Host` names (comma-separated) accepted while no password is set; loopback names and IP addresses are always accepted |
| `TZ` | system time zone (`Asia/Taipei` in the image) | Time zone used for the daily schedule |

## Development

```bash
nix develop
go test ./...
go build ./...
gofmt -l .
```

## Changelog

See [CHANGELOG.md](CHANGELOG.md) (in Chinese).
