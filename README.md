# MiniMax M Plan Provider

适用于 [MiniMax M Plan](https://platform.minimax.io/) 的 CPA v8 原生插件，支持中国版与国际版。使用 MiniMax 官方 CLI 使用的 OAuth 设备码授权；模型和额度均来自 MiniMax 官方接口，不读取本机 CLI、浏览器或桌面客户端登录态。非 MiniMax 官方产品。

## 接入

1. 将 `provider-minimax-m-plan.so`（macOS 为 `.dylib`，Windows 为 `.dll`）放入 CPA 插件目录对应平台的子目录，例如 `plugins/linux/amd64/`，并在 CPA 中启用插件。正式版提供 Linux、macOS（12 及以上）和 Windows 的 amd64 与 arm64 包，Nightly 只提供 Linux amd64。Linux 包需要 glibc 2.17 及以上，不支持 Alpine 等 musl 系统。

   ```yaml
   plugins:
     enabled: true
     configs:
       provider-minimax-m-plan:
         enabled: true
   ```

2. 打开 CPAMC 的 **OAuth 登录**，按账号所属版本选择 **MiniMax M Plan (CN)**（`minimax-m-plan-cn`）或 **MiniMax M Plan (Global)**（`minimax-m-plan-global`），打开验证链接并在 MiniMax 官方页面确认一次性代码。链接有效期约 5 分钟，超时请重新发起。两个版本账号、额度和登录入口互相独立，不能混用。

3. 登录完成后，认证文件中会出现对应地区的账号记录。插件使用 OAuth 访问令牌从 `/v1/models` 动态读取当前账号可用的对话模型，并注册到 CPA；模型别名、排除规则由 CPA 管理。判断模型归属以 CPA 中的认证文件为准。

4. 在 **额度管理** 刷新额度，插件调用 `/v1/token_plan/remains` 并显示每个模型组的 **5 小时** 与 **每周** 窗口。已用尽、无限额度和不在当前套餐中的模型按接口状态处理；重置时间直接使用接口返回的时间。MiniMax 的 `current_interval_usage_count` 在不同时期可能表示剩余量或已用量，插件在返回 `remaining_percent` 时按其消歧，其余情况按官方 CLI 的兼容逻辑处理。

「MiniMax（中国版）」与「MiniMax (Global)」是账号站点标识，不是套餐档位。只在额度响应明确提供 `plan_name` 时显示套餐名。窗口重置时间不等于可用重置卡；[积分包](https://platform.minimax.cn/docs/m-plan/faq)是额外用量，不是重置按钮。

## 模型能力

- [中国版](https://platform.minimaxi.com/docs/api-reference/models/openai/list-models)与[国际版](https://platform.minimax.io/docs/api-reference/models/openai/list-models)的 `/v1/models` 均只保证 `id`、`object`、`created` 和 `owned_by`。若额外返回输入/输出模态、支持参数或上下文与输出上限，插件优先使用这些数据。只注册对话能力，不把图片、音频、视频等专用输出当成文本。
- 目录缺少能力时，按[官方模型对比](https://platform.minimaxi.com/docs/guides/text-models-matrix)补充已知对话模型的输入模态和参数：M4、M4-Highspeed、M3.1-Flash 和 M3 支持图文、视频输入，DeepSeek-Flash 支持图文输入。未知 ID 保留文本对话入口，不猜测额外参数或 token 上限。没有能力字段时无法自动识别所有未来的专用模型。
- 仅当账号目录仍返回 `MiniMax-M2`、`MiniMax-M2.1`、`MiniMax-M2.5`、`MiniMax-M2.7` 或后三者的 `-highspeed` 版本时，按[官方历史 OpenAI 适配器](https://github.com/MiniMax-AI/vercel-minimax-ai-provider/blob/7279aa29193b5afd8d5b93c6794f1d9161203f72/src/minimax-openai-language-model.ts)和 [Mini-Agent](https://github.com/MiniMax-AI/Mini-Agent/blob/main/mini_agent/llm/openai_client.py) 补充文本输入与输出，以及 `tools`、`stream`、`max_tokens`、`temperature`、`top_p`、`reasoning_split`。`reasoning_split` 只分离思考内容，不代表可调推理档位。[官方下线公告](https://platform.minimax.io/docs/faq/models)说明部分套餐会把 M2.5、M2.7 请求转到 M3.1 Flash；插件不据此推断多模态或 token 上限。M2 系列上下文和输出上限只取目录明示值。
- 排除[已知专用模型](https://platform.minimaxi.com/docs/faq/models)（如 H3、海螺、语音、音乐）及不支持 Chat Completions 的 MiniMax-Internal-Model。额度页出现某类模型组不代表本插件提供对应生成接口。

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
  -ldflags '-s -w -X main.version=0.1.0-dev' -o dist/provider-minimax-m-plan.so .
```

GitLab CI 在 `main` 推送时构建只保留最新成功版本的 Nightly（Linux amd64），标签构建 6 个平台的正式包并创建 Release，随后触发统一插件注册表。MIT 许可；保留 `LICENSE` 与 `NOTICE`。OAuth 客户端标识来自 MiniMax 官方 CLI 的公开设备码流程，仅用于登录该服务；图标来自 MiniMax 公开品牌素材。
