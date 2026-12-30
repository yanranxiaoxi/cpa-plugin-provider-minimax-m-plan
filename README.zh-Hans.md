[English](./README.md) | [简体中文](./README.zh-Hans.md)

# MiniMax M Plan Provider

[GitHub Releases](https://github.com/yanranxiaoxi/cpa-plugin-provider-minimax-m-plan/releases) · [GitLab Releases](https://gitlab.soraharu.com/XiaoXi/cpa-plugin-provider-minimax-m-plan/-/releases)

[CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI)（CPA）v8 原生插件，用于接入
[MiniMax M Plan](https://platform.minimaxi.com/) 中国版与国际版。使用与 MiniMax 官方 CLI 相同的 OAuth 设备码授权，
模型和额度均来自 MiniMax 官方接口。

本项目为非官方插件，与 MiniMax 无隶属关系。

## 特性

| 功能 | 说明 |
|---|---|
| **双版本** | 中国版与国际版各有独立的登录入口、账号类型和接口地址 |
| **动态模型目录** | 按账号从 `/v1/models` 读取对话模型 |
| **按模型组查询额度** | 显示 5 小时和每周窗口，重置时间以 MiniMax 返回为准 |
| **自动续期** | 访问令牌到期前自动续期 |

## 快速开始

需要支持插件的 CPA v8 及其管理面板 CPAMC。

### 1. 安装

将以下设置合并到 CPA 的现有配置中。示例使用 GitLab 正式源；如需 GitHub Releases 或 Nightly，请用下表中的对应地址替换示例地址。重启 CPA，在 CPAMC 插件商店安装并启用 `provider-minimax-m-plan`。

```yaml
plugins:
  enabled: true
  store-sources:
    - https://cpa.registry.soraharu.com/registry.json
```

<details>
<summary>手动安装</summary>

从上方任一发布页下载适用于 CPA 所在系统和处理器架构的 ZIP。对照同一版本的 `checksums.txt`（GitHub）或 `SHA256SUMS`（GitLab）校验 ZIP 的 SHA-256。只解压根目录下的动态库，保留原文件名，例如
`plugins/linux/amd64/provider-minimax-m-plan.so`（macOS 为 `.dylib`，Windows 为 `.dll`）。合并以下配置并重启 CPA：

```yaml
plugins:
  enabled: true
  configs:
    provider-minimax-m-plan:
      enabled: true
```

</details>

| 通道 | 平台 | 插件源 |
|---|---|---|
| GitLab Stable | Linux、macOS 12+、Windows，amd64 与 arm64 | `https://cpa.registry.soraharu.com/registry.json` |
| GitHub Releases | Linux、macOS 12+、Windows，amd64 与 arm64 | `https://cpa.registry.soraharu.com/github/registry.json` |
| Nightly | Linux amd64 | `https://cpa.registry.soraharu.com/nightly/registry.json` |

同一插件只选一个源。Linux 包需要 glibc 2.17 及以上，不支持 Alpine 等 musl 系统。

### 2. 接入账号

在 CPAMC 中打开 **OAuth 登录**，选择已订阅 M Plan 的站点。在 MiniMax 授权页核对一次性代码，确认是本人发起的请求后再批准。请保持管理页打开，等待凭据保存。有效期由 MiniMax 返回，代码过期后请重新发起登录。

| 入口 | 账号类型 | 浏览器授权页面 | 默认 API |
|---|---|---|---|
| MiniMax M Plan (CN) | `minimax-m-plan-cn` | `platform.minimaxi.com` | `api.minimax.cn` |
| MiniMax M Plan (Global) | `minimax-m-plan-global` | `platform.minimax.io` | `api.minimax.io` |

两个站点的账号和额度互不相通。CPA 还需能访问对应的令牌服务：中国版为 `account.minimaxi.com`，国际版为 `account.minimax.io`。

### 3. 确认结果

在 **认证文件** 中确认账号已保存并查看模型列表，再到 **额度管理** 刷新用量。首次测试请选择该账号实际列出的模型，发送一条简短消息；请求可能消耗额度。

若设备码校验失败，请先核对所选区域和 CPA 主机时间，再申请新设备码。

## 模型

- 推理使用 `/v1/chat/completions`，支持流式输出与工具调用，其他协议由 CPA 转换。
- MiniMax 的目录只保证基本字段。已知对话模型缺少的能力信息，按[官方模型对比](https://platform.minimaxi.com/docs/guides/text-models-matrix)补充；未知模型保留文本对话，不猜测参数或 token 上限。
- M2 系列仅在账号目录仍然返回时注册。`reasoning_split` 只用于分离思考内容，不是推理档位。
- 不接入视频、语音和音乐模型。额度页出现某个模型组，不代表插件提供对应的生成接口。

## 额度

- 额度来自 `/v1/token_plan/remains`。仅在 MiniMax 返回 `plan_name` 时显示套餐名；「中国版」或「Global」是账号版本，不是套餐档位。
- 窗口重置时间不等于重置卡；[积分包](https://platform.minimax.cn/docs/m-plan/faq)是额外用量，也不是重置。

## 安全

- 升级后请重启 CPA，以便为已有设备授权重新安排续期。两个区域均支持后台自动续期、单独续期和批量续期。授权已被撤销时须重新登录。
- 认证文件等同于账号访问权限。请限制认证文件和管理面板的访问，切勿提交、分享或写入日志。
- 不要分享登录链接。CPA 可从公网访问时，请使用 HTTPS。
- 刷新令牌可能随续期轮换，请让 CPA 管理认证文件，不要在别处使用其副本。
- `resource_url` 仅接受 MiniMax 域名下的 HTTPS 地址，避免令牌发送到其他主机。
- 插件不会索取或保存 MiniMax 密码。
- 上游接口与条款可能变化，请确认你的使用方式符合平台规定。

## 开发

需要 Go 1.26.12、CGO 和 C 编译器。以 Linux 为例：

```sh
go test -mod=readonly ./...
mkdir -p dist
CGO_ENABLED=1 go build -mod=readonly -trimpath -buildmode=c-shared \
  -ldflags '-s -w -X main.version=0.1.0-dev' \
  -o dist/provider-minimax-m-plan.so .
```

| 触发 | 发布内容 |
|---|---|
| 推送 `main` | Linux amd64 Nightly，只保留最新一个 |
| `vX.Y.Z` 标签 | GitLab 发布 6 个平台的正式包，独立作业将相同 ZIP 同步到 GitHub Releases |

两者都会刷新[插件注册表](https://gitlab.soraharu.com/XiaoXi/cpa-plugins-registry)，旧包的保留规则也见该仓库。

## 许可证

[MIT](LICENSE)。再分发时请保留 [NOTICE](NOTICE)。服务商名称与图标仅用于标识。

OAuth 客户端标识来自 MiniMax 官方 CLI 的公开设备码流程。
