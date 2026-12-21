<div align="center">

<p><img src="internal/web/static/favicon.webp" width="96" alt="PeraPera" /></p>

<h3>PeraPera · ぺらぺら</h3>

<p><img src="https://raw.githubusercontent.com/27Aaron/27Aaron/main/assets/dividers/laser.svg" width="520" alt="" /></p>

**取自日语翻书拟声词「ぺらぺら」的自托管自动化阅读控制台**

多账号阅读挑战 · 周奖励自动领取 · 多渠道推送 · 单二进制 / Docker

<p>
  <a href="https://github.com/27Aaron/PeraPera/releases"><picture><source media="(prefers-color-scheme: dark)" srcset="https://img.shields.io/github/v/release/27Aaron/PeraPera?style=for-the-badge&logo=github&logoColor=F2F2F4&label=release&labelColor=1B1B1D&color=F29A94" /><source media="(prefers-color-scheme: light)" srcset="https://img.shields.io/github/v/release/27Aaron/PeraPera?style=for-the-badge&logo=github&logoColor=2B2A2C&label=release&labelColor=F7F2EE&color=CE514F" /><img alt="Release" src="https://img.shields.io/github/v/release/27Aaron/PeraPera?style=for-the-badge&logo=github&logoColor=F2F2F4&label=release&labelColor=1B1B1D&color=F29A94" /></picture></a>
  <a href="https://github.com/27Aaron/PeraPera/actions/workflows/release.yml"><picture><source media="(prefers-color-scheme: dark)" srcset="https://img.shields.io/github/actions/workflow/status/27Aaron/PeraPera/release.yml?style=for-the-badge&logo=githubactions&logoColor=8BC799&label=CI&labelColor=1B1B1D&color=F29A94" /><source media="(prefers-color-scheme: light)" srcset="https://img.shields.io/github/actions/workflow/status/27Aaron/PeraPera/release.yml?style=for-the-badge&logo=githubactions&logoColor=3D8051&label=CI&labelColor=F7F2EE&color=CE514F" /><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/27Aaron/PeraPera/release.yml?style=for-the-badge&logo=githubactions&logoColor=8BC799&label=CI&labelColor=1B1B1D&color=F29A94" /></picture></a>
  <a href="https://github.com/27Aaron/PeraPera/pkgs/container/perapera"><picture><source media="(prefers-color-scheme: dark)" srcset="https://img.shields.io/badge/docker-ghcr.io-F29A94?style=for-the-badge&logo=docker&logoColor=7FB8DF&labelColor=1B1B1D" /><source media="(prefers-color-scheme: light)" srcset="https://img.shields.io/badge/docker-ghcr.io-CE514F?style=for-the-badge&logo=docker&logoColor=3D7AA3&labelColor=F7F2EE" /><img alt="Docker" src="https://img.shields.io/badge/docker-ghcr.io-F29A94?style=for-the-badge&logo=docker&logoColor=7FB8DF&labelColor=1B1B1D" /></picture></a>
  <a href="https://go.dev/"><picture><source media="(prefers-color-scheme: dark)" srcset="https://img.shields.io/github/go-mod/go-version/27Aaron/PeraPera?style=for-the-badge&logo=go&logoColor=84CCCA&label=go&labelColor=1B1B1D&color=F29A94" /><source media="(prefers-color-scheme: light)" srcset="https://img.shields.io/github/go-mod/go-version/27Aaron/PeraPera?style=for-the-badge&logo=go&logoColor=2E8088&label=go&labelColor=F7F2EE&color=CE514F" /><img alt="Go" src="https://img.shields.io/github/go-mod/go-version/27Aaron/PeraPera?style=for-the-badge&logo=go&logoColor=84CCCA&label=go&labelColor=1B1B1D&color=F29A94" /></picture></a>
  <a href="LICENSE"><picture><source media="(prefers-color-scheme: dark)" srcset="https://img.shields.io/badge/license-GPL--3.0-F29A94?style=for-the-badge&logo=opensourceinitiative&logoColor=C2A2E8&labelColor=1B1B1D" /><source media="(prefers-color-scheme: light)" srcset="https://img.shields.io/badge/license-GPL--3.0-CE514F?style=for-the-badge&logo=opensourceinitiative&logoColor=7D5EA0&labelColor=F7F2EE" /><img alt="GPL-3.0" src="https://img.shields.io/badge/license-GPL--3.0-F29A94?style=for-the-badge&logo=opensourceinitiative&logoColor=C2A2E8&labelColor=1B1B1D" /></picture></a>
</p>

[功能特性](#功能特性) &nbsp;·&nbsp; [快速开始](#快速开始) &nbsp;·&nbsp; [使用流程](#使用流程) &nbsp;·&nbsp; [配置说明](#配置) &nbsp;·&nbsp; [更新记录](CHANGELOG.md)

</div>

## 功能特性

- **自动阅读挑战**：每日按设定时间和时长执行，当天已读满 1 分钟自动跳过；可指定书单或留空从书架随机选书，支持手动执行与断点续跑。
- **自动领取周奖励**：选定档位和奖品后，每周达成条件即自动领取。
- **多渠道推送通知**：支持 Bark、Telegram、Server酱和 PushPlus，在阅读完成、中断或失败时即时推送。
- **多账号管理**：扫码登录，各账号配置互相独立，支持开启 Web 控制台登录密码保护。
- **结构化运行日志**：按账号和级别筛选，清晰追踪任务调度、会话续期、阅读上报与推送结果。
- **响应式 Web 控制台**：内置浅色 / 深色主题，兼顾桌面与手机浏览器，账号数据保存在本地 SQLite。

## 快速开始

启动后访问 <http://127.0.0.1:8080>，数据默认写入 `data/perapera.db`。

### Docker

GHCR 提供多架构镜像（`linux/amd64`、`linux/arm64`）：

```bash
docker run -d --name perapera \
  -p 8080:8080 \
  --stop-signal SIGINT \
  -e PERAPERA_HOST=0.0.0.0 \
  -v perapera-data:/data \
  ghcr.io/27aaron/perapera:latest
```

仓库内置 [`compose.yaml`](compose.yaml)（含 `/readyz` 健康检查），可直接运行 `docker compose up -d`。

> [!IMPORTANT]
> 端口对局域网或公网开放时，请务必同时设置 `PERAPERA_USERNAME` 和 `PERAPERA_PASSWORD`。未设密码时，任何能访问端口的人都可以管理账号。

### 下载二进制

前往 [GitHub Releases](https://github.com/27Aaron/PeraPera/releases) 下载对应平台的单文件静态二进制（支持 `linux` / `darwin` / `windows` 的 `amd64` 与 `arm64`）。

### Nix

```bash
nix run github:27Aaron/PeraPera
# 或安装到 profile
nix profile install github:27Aaron/PeraPera
```

### 从源码运行

需要 **Go 1.27+**：

```bash
go run ./cmd/perapera
# 或编译为二进制
go build -o perapera ./cmd/perapera && ./perapera
```

## 使用流程

1. 在「我的账号」扫码添加账号。
2. 在「阅读挑战」设置书籍、开始时间和时长，开启自动参与。
3. 在「我的阅读」选择奖励档位与奖品。
4. 在「推送设置」填写渠道参数并发送测试消息。
5. 遇到异常时，在「运行日志」按账号和级别筛选排查。

## 行为说明

- **停止与续跑**：主动停止后当天不会自动重试；崩溃、重启或异常退出会在下次启动时自动续跑。
- **会话续期**：会话过期自动续期并写回数据库；若持续失败，可在账号页刷新数据或重新扫码。
- **时区规则**：每日时间按进程时区计算。Docker 镜像默认 `Asia/Taipei`；直接运行二进制使用系统时区，可按需设置 `TZ`。
- **删除账号**：仅清理本地数据，不影响上游账号。
- **数据备份**：请备份整个 `data/` 目录，建议先停止服务。

## 配置

复制 [`.env.example`](.env.example) 为 `.env`，或直接通过环境变量传入：

| 变量 | 默认值 | 用途 |
| --- | --- | --- |
| `PERAPERA_HOST` | `127.0.0.1` | 监听地址（容器内使用 `0.0.0.0`） |
| `PERAPERA_PORT` | `8080` | Web 控制台端口 |
| `PERAPERA_DB` | `data/perapera.db` | SQLite 数据库路径 |
| `PERAPERA_USERNAME` | 空 | Web 登录账号（需与密码同时设置） |
| `PERAPERA_PASSWORD` | 空 | Web 登录密码 |
| `PERAPERA_ALLOWED_HOSTS` | 空 | 未设密码时额外接受的 DNS `Host` 名称（逗号分隔）；回环名称与 IP 地址始终接受 |
| `TZ` | 系统时区（镜像内为 `Asia/Taipei`） | 每日阅读任务使用的时区 |

## 开发

<details>
<summary>展开开发环境与常用命令</summary>

```bash
nix develop
go test ./...
go build ./...
gofmt -l .
```

</details>

## 开源协议

本项目基于 [GNU General Public License v3.0](LICENSE) 开源。完整更新历史见 [CHANGELOG.md](CHANGELOG.md)。
