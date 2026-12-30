[English](./README.md) | [简体中文](./README.zh-Hans.md)

# MiniMax M Plan Provider

[GitHub Releases](https://github.com/yanranxiaoxi/cpa-plugin-provider-minimax-m-plan/releases) · [GitLab Releases](https://gitlab.soraharu.com/XiaoXi/cpa-plugin-provider-minimax-m-plan/-/releases)

A native [CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI) (CPA) v8 plugin that connects the
[MiniMax M Plan](https://platform.minimax.io/), China and global editions. It uses the same OAuth device
flow as the official MiniMax CLI, and reads models and quota from MiniMax itself.

This is an unofficial plugin, not affiliated with MiniMax.

## Features

| Feature | Details |
|---|---|
| **Two editions** | Separate sign-in entries, account types and endpoints for China and global accounts |
| **Live model catalogue** | Chat models are read from `/v1/models` for each account |
| **Quota by model group** | 5-hour and weekly windows with the reset times MiniMax returns |
| **Automatic renewal** | Access tokens are renewed before they expire |

## Quick start

You need CPA v8 with plugin support and its management panel, CPAMC.

### 1. Install

Merge the following settings into your existing CPA configuration. The example uses GitLab Stable. For GitHub Releases or Nightly, replace the URL with the corresponding one below. Restart CPA, then install and enable `provider-minimax-m-plan` in the CPAMC plugin store.

```yaml
plugins:
  enabled: true
  store-sources:
    - https://cpa.registry.soraharu.com/registry.json
```

<details>
<summary>Install manually</summary>

Use either release link above to download the ZIP for the **OS and architecture of the CPA process**. Verify its SHA-256 against `checksums.txt` (GitHub) or `SHA256SUMS` (GitLab) for the same release. Extract only the top-level library, keeping its filename. Example:
`plugins/linux/amd64/provider-minimax-m-plan.so` (`.dylib` on macOS,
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
| GitLab Stable | Linux, macOS 12+, Windows; amd64 and arm64 | `https://cpa.registry.soraharu.com/registry.json` |
| GitHub Releases | Linux, macOS 12+, Windows; amd64 and arm64 | `https://cpa.registry.soraharu.com/github/registry.json` |
| Nightly | Linux amd64 | `https://cpa.registry.soraharu.com/nightly/registry.json` |

Use one channel at a time. Linux builds need glibc 2.17 or later, so Alpine and other musl systems are not supported.

### 2. Connect an account

In CPAMC, choose **OAuth Login** and select the edition with your M Plan subscription. Check the one-time code on the MiniMax authorisation page before approving it. Keep CPAMC open until the credential is saved. MiniMax sets the expiry; start a new login if the code expires.

| Entry | Account type | Browser authorisation | Default API |
|---|---|---|---|
| MiniMax M Plan (CN) | `minimax-m-plan-cn` | `platform.minimaxi.com` | `api.minimax.cn` |
| MiniMax M Plan (Global) | `minimax-m-plan-global` | `platform.minimax.io` | `api.minimax.io` |

Accounts and quota are not shared between editions. CPA also needs access to the token service: `account.minimaxi.com` (CN) or `account.minimax.io` (Global).

### 3. Check the result

In **Auth Files**, confirm the account was saved and inspect its model list. Refresh **Quota Management** for usage. To test inference, send a short message to a model listed for this account. Requests may consume credits.

If a code is rejected, check the selected region and the CPA host clock before requesting another one.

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
| `vX.Y.Z` tag | GitLab Release for 6 platforms; a separate job mirrors the same ZIPs to GitHub Releases |

Both refresh the [plugin registry](https://gitlab.soraharu.com/XiaoXi/cpa-plugins-registry), which also documents how
long older packages are kept.

## Licence

[MIT](LICENSE). Redistributions must keep [NOTICE](NOTICE). The provider's name and icon are used for identification only.

The OAuth client identifier is the public one used by the official MiniMax CLI.
