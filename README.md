# MiniMax Token Plan Provider

适用于 [MiniMax Token Plan](https://platform.minimax.io/token-plan) 的 CPA v8 原生插件，支持中国版与国际版。使用 MiniMax 官方 CLI 使用的 OAuth 设备码授权；模型和额度均来自 MiniMax 官方接口，不读取本机 CLI、浏览器或桌面客户端登录态。非 MiniMax 官方产品。

## 接入

1. 将 `provider-minimax-token-plan.so`（macOS 为 `.dylib`，Windows 为 `.dll`）放入 CPA 插件目录对应平台的子目录，例如 `plugins/linux/amd64/`，并在 CPA 中启用插件。正式版提供 Linux、macOS（12 及以上）和 Windows 的 amd64 与 arm64 包，Nightly 只提供 Linux amd64。Linux 包需要 glibc 2.17 及以上，不支持 Alpine 等 musl 系统。

   ```yaml
   plugins:
     enabled: true
     configs:
       provider-minimax-token-plan:
         enabled: true
   ```

2. 打开 CPAMC 的 **OAuth 登录**，按账号所属版本选择 **MiniMax Token Plan（中国版）**（`minimax-token-plan-cn`）或 **MiniMax Token Plan (Global)**（`minimax-token-plan-global`），打开验证链接并在 MiniMax 官方页面确认一次性代码。链接有效期约 5 分钟，超时请重新发起。两个版本账号、额度和登录入口互相独立，不能混用。

3. 登录完成后，认证文件中会出现对应地区的账号记录。插件使用 OAuth 访问令牌从 `/v1/models` 动态读取当前账号可用的对话模型，并注册到 CPA；模型别名、排除规则由 CPA 管理。判断模型归属以 CPA 中的认证文件为准。

4. 在 **额度管理** 刷新额度，插件调用 `/v1/token_plan/remains` 并显示每个模型组的 **5 小时** 与 **每周** 窗口。已用尽、无限额度和不在当前套餐中的模型按接口状态处理；重置时间直接使用接口返回的时间。MiniMax 的 `current_interval_usage_count` 在不同时期可能表示剩余量或已用量，插件在返回 `remaining_percent` 时按其消歧，其余情况按官方 CLI 的兼容逻辑处理。

## 续期与安全

- 认证文件仅保存 OAuth 访问令牌、刷新令牌、过期时间和可选 `resource_url`，不保存 MiniMax 账号密码。访问令牌到期前会通过刷新令牌自动续期；续期失败时 CPA 会按状态处理，额度或模型规则不受影响。
- 认证文件包含等同于账号访问权限的令牌，请限制文件和管理端访问，不要提交、分享或写入日志。MiniMax OAuth 刷新令牌可能随刷新轮换，务必让 CPA 管理认证文件。
- `resource_url` 仅接受 MiniMax 域名下的 HTTPS 地址，避免访问令牌发送到任意主机。
- 国内版使用 `account.minimaxi.com` 授权、`api.minimax.cn` 作为默认 API；国际版使用 `account.minimax.io` 授权、`api.minimax.io` 作为默认 API。接口和授权策略可能变化，请以官方为准。
- 推理走 `/v1/chat/completions`，支持流式输出与工具调用；其他协议由 CPA 转换。额度或模型接口失败时请检查网络、认证是否过期及平台公告。

## 构建与发布

需要 Go 1.26.12 与 Zig 工具链；`ci/build.sh` 在标签构建时交叉编译 6 个平台。本地单平台示例：

```sh
go test -mod=readonly ./...
CGO_ENABLED=1 go build -mod=readonly -trimpath -buildmode=c-shared \
  -ldflags '-s -w -X main.version=0.1.0-dev' -o dist/provider-minimax-token-plan.so .
```

GitLab CI 在 `main` 推送时构建只保留最新成功版本的 Nightly（Linux amd64），标签构建 6 个平台的正式包并创建 Release，随后触发统一插件注册表。MIT 许可；保留 `LICENSE` 与 `NOTICE`。OAuth 客户端标识来自 MiniMax 官方 CLI 的公开设备码流程，仅用于登录该服务；图标来自 MiniMax 公开品牌素材。
