[English](#) | [简体中文](./README.zh-Hans.md)

# MiniMax M Plan Provider

A native [CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI) (CPA) v8 plugin that connects the
[MiniMax M Plan](https://platform.minimax.io/), China and global editions. It uses the same OAuth device
flow as the official MiniMax CLI, and reads models and quota from MiniMax itself.

This is an unofficial plugin, not affiliated with MiniMax.

## Features

| | |
|---|---|
| **Two editions** | Separate sign-in entries, account types and endpoints for China and global accounts |
| **Live model catalogue** | Chat models are read from `/v1/models` for each account |
| **Quota by model group** | 5-hour and weekly windows with the reset times MiniMax returns |
| **Automatic renewal** | Access tokens are renewed before they expire |

## Quick start

You need CPA v8 with plugin support and its management panel, CPAMC.

### 1. Install

Add the plugin registry to your CPA config, then install and enable `provider-minimax-m-plan` from the plugin store:

```yaml
plugins:
  enabled: true
  store-sources:
    - https://cpa.registry.soraharu.com/registry.json
```

<details>
<summary>Install manually</summary>

Download the package for your platform from [Releases](https://gitlab.soraharu.com/XiaoXi/cpa-plugin-provider-minimax-m-plan/-/releases) and put the library in the
matching plugin directory, for example `plugins/linux/amd64/provider-minimax-m-plan.so` (`.dylib` on macOS,
`.dll` on Windows). Merge this into your config and restart CPA:

```yaml
plugins:
  enabled: true
  configs:
    provider-minimax-m-plan:
      enabled: true
```

</details>

| Channel | Platforms | Registry |
|---|---|---|
| Stable | Linux, macOS 12+, Windows; amd64 and arm64 | `https://cpa.registry.soraharu.com/registry.json` |
| Nightly | Linux amd64 | `https://cpa.registry.soraharu.com/nightly/registry.json` |

Use one channel at a time. Linux builds need glibc 2.17 or later, so Alpine and other musl systems are not supported.

### 2. Connect an account

In CPAMC open **OAuth Login**, pick the entry that matches your account, open the link and confirm the
one-time code on the official MiniMax page within about 5 minutes.

| Entry | Account type | Authorisation | Default API |
|---|---|---|---|
| MiniMax M Plan (CN) | `minimax-m-plan-cn` | `account.minimaxi.com` | `api.minimax.cn` |
| MiniMax M Plan (Global) | `minimax-m-plan-global` | `account.minimax.io` | `api.minimax.io` |

Accounts and quota are not shared between editions.

### 3. Check the result

The account appears under **Auth Files**, where you can view its models and set aliases or exclusions.
Refresh **Quota Management** to see the balance.

## Models

- Inference uses `/v1/chat/completions` with streaming and tool calls; CPA converts other protocols.
- MiniMax guarantees only basic fields in its catalogue. Missing capabilities of known chat models are filled in from the [official comparison](https://platform.minimaxi.com/docs/guides/text-models-matrix). Unknown models stay available as text chat, with no guessed parameters or token limits.
- M2-series models are registered only while the account catalogue still lists them. `reasoning_split` separates the reasoning text; it is not a reasoning level.
- Video, speech and music models are excluded. A quota group on the quota page does not mean the matching generation API is available.

## Quota

- Quota comes from `/v1/token_plan/remains`. A plan name appears only when MiniMax returns `plan_name`; the China or Global label is the edition, not a plan tier.
- A window reset time is not a reset card, and [credit packs](https://platform.minimax.cn/docs/m-plan/faq) are extra usage, not a reset.

## Security

- Restart CPA after upgrading to reschedule existing device logins. CPA renews both regions automatically and supports individual and bulk refresh. If authorization has been revoked, sign in again.
- Credential files grant access to your account. Restrict who can read them and the management panel, and never commit, share or log them.
- Do not share sign-in links. Use HTTPS when CPA is reachable from a public network.
- The refresh token may rotate on renewal. Let CPA manage the file, and do not use copies of it elsewhere.
- `resource_url` accepts only HTTPS addresses on MiniMax domains, so tokens cannot be sent to other hosts.
- Your MiniMax password is never requested or stored.
- Upstream APIs and terms may change. Make sure your use is permitted.

## Development

Requires Go 1.26.12, CGO and a C compiler. On Linux:

```sh
go test -mod=readonly ./...
mkdir -p dist
CGO_ENABLED=1 go build -mod=readonly -trimpath -buildmode=c-shared \
  -ldflags '-s -w -X main.version=0.1.0-dev' \
  -o dist/provider-minimax-m-plan.so .
```

| Trigger | Published |
|---|---|
| Push to `main` | Nightly for Linux amd64; only the latest is kept |
| `vX.Y.Z` tag | Stable packages for 6 platforms and a GitLab Release |

Both refresh the [plugin registry](https://gitlab.soraharu.com/XiaoXi/cpa-plugins-registry), which also documents how
long older packages are kept.

## Licence

[MIT](LICENSE). Redistributions must keep [NOTICE](NOTICE). The provider's name and icon are used for identification only.

The OAuth client identifier is the public one used by the official MiniMax CLI.
