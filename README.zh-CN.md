# PeraPera

[English](README.md) | 简体中文

[![CI](https://github.com/27Aaron/PeraPera/actions/workflows/release.yml/badge.svg)](https://github.com/27Aaron/PeraPera/actions/workflows/release.yml) [![Release](https://img.shields.io/github/v/release/27Aaron/PeraPera)](https://github.com/27Aaron/PeraPera/releases) [![Docker Image](https://img.shields.io/badge/docker-ghcr.io%2F27Aaron%2FPeraPera-2496ED?logo=docker&logoColor=white)](https://github.com/27Aaron/PeraPera/pkgs/container/perapera) [![Go Version](https://img.shields.io/github/go-mod/go-version/27Aaron/PeraPera?logo=go)](https://go.dev/)

自托管控制台：自动完成阅读挑战、领取周奖励，并在完成或失败时推送通知；账号数据保存在本机 SQLite。

## 功能

- **自动阅读挑战**：每天按设定的时间和时长执行；当天已读满 1 分钟可跳过；书单可指定，也可留空从书架随机选；支持手动执行与断点续跑。
- **自动领取奖励**：选择档位和奖品后，每周达成即自动领取。
- **推送通知**：支持 Bark、Telegram、Server酱和 PushPlus，在阅读完成、中断或失败时通知。
- **多账号管理**：扫码登录，各账号配置独立；可选登录密码保护。
- **运行日志**：按账号和级别查看调度、续期、上报和推送结果。
- **Web 控制台**：浅色/深色主题，适配手机。

## 快速开始

启动后打开 <http://127.0.0.1:8080>，数据默认写入 `data/perapera.db`。

### Docker

```bash
docker run -d --name perapera \
  -p 8080:8080 \
  --stop-signal SIGINT \
  -e PERAPERA_HOST=0.0.0.0 \
  -v perapera-data:/data \
  ghcr.io/27aaron/perapera:latest
```

端口对局域网或公网开放时，请设置 `PERAPERA_USERNAME` 和 `PERAPERA_PASSWORD`；未设密码时，任何能访问端口的人都能管理账号。仓库自带 `compose.yaml`，可直接 `docker compose up -d`。

### 下载二进制

从 [Releases](https://github.com/27Aaron/PeraPera/releases) 下载对应平台版本：

### Nix

```bash
nix run github:27Aaron/PeraPera
nix profile install github:27Aaron/PeraPera
```

### 从源码运行

```bash
go run ./cmd/perapera
# 或
go build -o perapera ./cmd/perapera && ./perapera
```

需要 Go 1.27+。

## 使用流程

1. 在「我的账号」扫码添加账号。
2. 在「阅读挑战」设置书籍、开始时间和时长，开启自动参与。
3. 在「我的阅读」选择奖励档位。
4. 在「推送设置」填写渠道参数并发送测试消息。
5. 异常时在「运行日志」按账号和级别筛选。

## 行为说明

- 主动停止后，当天不会自动续跑；崩溃、重启或异常退出会在下次启动时恢复。
- 会话过期会自动续期并写回数据库；持续失败时在账号页刷新数据或重新扫码。
- 每日时间按进程时区计算。Docker 默认 `Asia/Taipei`；直接运行二进制时使用系统时区，可按需设置 `TZ`。
- 删除账号只清理本地数据，不影响上游账号。
- 备份时同时备份整个 `data/` 目录，建议先停止服务。

## 配置

复制 `.env.example` 为 `.env`，或直接设置环境变量：

| 变量 | 默认值 | 用途 |
| --- | --- | --- |
| `PERAPERA_HOST` | `127.0.0.1` | 监听地址；容器中使用 `0.0.0.0` |
| `PERAPERA_PORT` | `8080` | Web 端口 |
| `PERAPERA_DB` | `data/perapera.db` | SQLite 数据库路径 |
| `PERAPERA_USERNAME` | 空 | Web 登录账号；需与密码同时设置 |
| `PERAPERA_PASSWORD` | 空 | Web 登录密码 |
| `PERAPERA_ALLOWED_HOSTS` | 空 | 未设置密码时额外接受的 DNS `Host` 名称（逗号分隔）；回环名称与 IP 地址始终接受 |
| `TZ` | 系统时区（镜像内为 `Asia/Taipei`） | 每日阅读按哪个时区执行 |

## 开发

```bash
nix develop
go test ./...
go build ./...
gofmt -l .
```

## 更新记录

见 [CHANGELOG.md](CHANGELOG.md)。
