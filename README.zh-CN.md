# PeraPera

[English](README.md) | 简体中文

[![CI](https://github.com/27Aaron/PeraPera/actions/workflows/release.yml/badge.svg)](https://github.com/27Aaron/PeraPera/actions/workflows/release.yml) [![Release](https://img.shields.io/github/v/release/27Aaron/PeraPera)](https://github.com/27Aaron/PeraPera/releases) [![Docker Image](https://img.shields.io/badge/docker-ghcr.io%2F27Aaron%2FPeraPera-2496ED?logo=docker&logoColor=white)](https://github.com/27Aaron/PeraPera/pkgs/container/perapera) [![Go Version](https://img.shields.io/github/go-mod/go-version/27Aaron/PeraPera?logo=go)](https://go.dev/)

自托管控制台：自动完成阅读挑战、领取周奖励，并在完成或失败时推送通知。账号数据保存在本机 SQLite 数据库。

## 功能

- **自动完成阅读挑战**：每天按指定时间和时长执行。到点先检查，当天已读满 1 分钟就跳过（可关闭）；书单可留空从书架随机选，也可限定在所选书里；支持手动执行和断点续跑。
- **自动领取阅读奖励**：选好奖励档位和奖品后，每周达成即自动领取同款奖励。
- **多渠道推送**：支持 Bark、Telegram、Server酱和 PushPlus，在阅读完成、中断或失败时通知。
- **本地账号管理**：扫码登录，账号状态和配置保存在本机 SQLite 数据库中。
- **多账号**：同时管理多个账号，各账号的挑战和奖励设置独立。
- **登录密码保护**：设置控制台账号密码后，Web 控制台需登录；会话 7 天有效，改账号或密码并重启后失效；Cookie 使用 SameSite，跨源请求会被拒绝。未设置密码时只接受回环名称、IP 形式的 `Host` 以及 `PERAPERA_ALLOWED_HOSTS` 中列出的名称，避免恶意网页通过 DNS 重绑定访问控制台。
- **运行日志**：按账号和级别查看调度、登录续期、阅读上报和推送结果。
- **Web 控制台**：支持浅色/深色主题和响应式布局。

## 快速开始

启动后打开 <http://127.0.0.1:8080>，账号数据默认写入当前目录的 `data/perapera.db`。

### Docker

```bash
docker run -d --name perapera \
  -p 8080:8080 \
  --stop-signal SIGINT \
  -e PERAPERA_HOST=0.0.0.0 \
  -v perapera-data:/data \
  ghcr.io/27aaron/perapera:latest
```

> `--stop-signal SIGINT` 让容器停止时走应用的优雅退出路径，避免超时后被强杀。

容器内监听 `0.0.0.0`，能访问 8080 端口的人都可以管理账号、读取凭据。端口对局域网或公网开放时，请加上 `-e PERAPERA_USERNAME=... -e PERAPERA_PASSWORD=...` 启用登录；未设置密码时，程序启动会输出警告。

仓库也自带 `compose.yaml`，克隆后直接 `docker compose up -d` 即可。

### 下载二进制

从 [Releases](https://github.com/27Aaron/PeraPera/releases) 下载对应平台版本：

```bash
chmod +x perapera-<平台>
./perapera-<平台>
```

### Nix

可直接运行或安装 flake 提供的程序：

```bash
# Run without installing
nix run github:27Aaron/PeraPera

# Install into the current profile
nix profile install github:27Aaron/PeraPera
```

也可以将项目作为 flake input 引入你自己的 flake：

```nix
{
  inputs.perapera.url = "github:27Aaron/PeraPera";
}
```

### 从源码运行

```bash
go run ./cmd/perapera
# or
go build -o perapera ./cmd/perapera && ./perapera
```

需要 Go 1.27+；也可以使用仓库提供的 `nix develop` 环境进行开发。

## 推荐使用流程

1. **添加账号**：进入“我的账号”，点“添加账户”，扫码确认。
2. **设置阅读挑战**：进入“阅读挑战”，选择书籍（可选）、每天开始时间和阅读时长，然后保存。
3. **打开自动执行**：开启“每天自动参与阅读挑战”。
4. **预约奖励**：进入“我的阅读”，选择达成奖励即可。
5. **配置通知**：在“推送设置”填写渠道参数并发送测试消息。
6. **检查日志**：遇到异常时先按账号和级别筛选“运行日志”。

## 重要行为说明

- 阅读任务每 30 秒上报一次，页面会显示当前进度。
- 用户主动停止任务后，当天不会自动续跑；程序崩溃、重启或异常退出则会在下次启动时恢复。
- 会话过期时程序会自动尝试续期，续期得到的新凭据会立即写入数据库。持续失败时，在账号页刷新数据，必要时重新扫码。
- 每天的开始时间按进程所在时区计算。Docker 镜像默认 `Asia/Shanghai`；直接运行二进制时使用系统时区，服务器为 UTC 时请设置 `TZ=Asia/Shanghai`。
- 删除账号只删除本地数据（凭据、阅读配置、运行日志和奖励预约），不影响上游账号本身。
- 数据默认保存在 `data/perapera.db`；备份时请同时备份整个 `data/` 目录，并建议先停止服务。

## 配置

复制 `.env.example` 为 `.env`，或直接设置环境变量：

| 变量 | 默认值 | 用途 |
| --- | --- | --- |
| `PERAPERA_HOST` | `127.0.0.1` | 监听地址；容器中使用 `0.0.0.0` |
| `PERAPERA_PORT` | `8080` | Web 端口 |
| `PERAPERA_DB` | `data/perapera.db` | SQLite 数据库路径 |
| `PERAPERA_USERNAME` | 空 | Web 登录账号；需与密码同时设置 |
| `PERAPERA_PASSWORD` | 空 | Web 登录密码 |
| `PERAPERA_ALLOWED_HOSTS` | 空 | 未设置密码时额外接受的 DNS `Host` 名称（逗号分隔）；回环名称与 IP 地址始终接受，其他 DNS 名称默认拒绝 |
| `TZ` | 系统时区（镜像内为 `Asia/Shanghai`） | 决定每日阅读按哪个时区的时间执行 |

## 开发

```bash
nix develop
go test ./...
go build ./...
gofmt -l .
```

## 更新记录

- [查看版本更新记录](CHANGELOG.md)

## 免责声明

本项目仅供个人学习和研究。请遵守上游服务的使用条款，合理控制使用频率。因使用本项目产生的账号、数据或其他问题由使用者自行承担。
