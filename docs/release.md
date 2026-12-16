# SDK 与 CLI 发布

本页供仓库维护者发布软件包。向插件市场上传插件版本请参阅[插件作者命令行](cli.md)。

| 发布对象 | 触发标签 | 版本来源 |
| --- | --- | --- |
| [Go、Rust 和 TypeScript SDK](../.github/workflows/sdk-release.yml) | `vX.Y.Z` | [TypeScript 包](../umbra-typescript/package.json)和 [Rust crate](../umbra-rust/Cargo.toml) 的版本须与标签一致 |
| [Umbra CLI](../.github/workflows/cli-release.yml) | `cli-vX.Y.Z` | [npm 主包模板](../umbra-cli/npm/package.json) |

## npm 可信发布

两个发布任务使用 GitHub 托管的 Ubuntu 运行器和 `npm` 环境。构建任务先生成压缩包，只有 npm 发布任务需要 `id-token: write` 权限。npm 通过 GitHub OIDC 完成认证。

在 npm 为每个包设置 GitHub Actions 可信发布者。组织填写 `Umbrae-Labs`，仓库填写 `umbra-sdk`，环境填写 `npm`，允许执行 `npm publish`。文件名仅填写下表中的名称。

| npm 包 | 发布配置文件 |
| --- | --- |
| `@umbrae-labs/umbra-sdk` | `sdk-release.yml` |
| `@umbrae-labs/umbra-cli` | `cli-release.yml` |
| `@umbrae-labs/umbra-cli-darwin-x64`、`@umbrae-labs/umbra-cli-darwin-arm64` | `cli-release.yml` |
| `@umbrae-labs/umbra-cli-linux-x64`、`@umbrae-labs/umbra-cli-linux-arm64` | `cli-release.yml` |
| `@umbrae-labs/umbra-cli-win32-x64`、`@umbrae-labs/umbra-cli-win32-arm64` | `cli-release.yml` |

首次发布前，先将对应的发布配置合并到仓库，再确认各包名存在于 npm。新包可参照 [npm 分阶段发布指南](https://docs.npmjs.com/staged-publishing/) 登记包名，为正式发布保留目标版本号。配置完成后，按 [npm 可信发布指南](https://docs.npmjs.com/trusted-publishers/) 的时限完成首次发布。

## SDK 检查与发布

从 SDK 仓库根目录执行检查。嵌套在 Umbra Core 仓库内开发时，Go 命令使用 `GOWORK=off` 运行独立模块。

```sh
(cd umbra-go && GOWORK=off go test ./...)
(cd umbra-rust && cargo test --locked)
(cd umbra-typescript && pnpm install --frozen-lockfile && pnpm typecheck && pnpm test && pnpm build)
```

三套 SDK 共用[市场测试数据](../testdata/market.json)。提交版本变更后，推送对应的 `vX.Y.Z` 标签。发布任务将 TypeScript 包发布到 npm，使用 `CARGO_REGISTRY_TOKEN` 将 Rust 包发布到 crates.io，随后创建 `umbra-go/vX.Y.Z` 模块标签和 GitHub Release。

## CLI 检查与发布

在 macOS 或 Linux 上准备 Go、Node.js、npm、tar、zip 和 unzip。下列命令从 SDK 仓库根目录开始执行。

```sh
cd umbra-cli
GOWORK=off go test ./...
node scripts/build.mjs
node scripts/verify.mjs
(cd dist/release && shasum -a 256 -c SHA256SUMS)
```

[构建脚本](../umbra-cli/scripts/build.mjs) 重新生成 `dist/stage`、`dist/npm` 和 `dist/release`。主包与六个平台包使用同一版本。[验证脚本](../umbra-cli/scripts/verify.mjs) 使用本地 npm 仓库和独立缓存测试平台选择、安装与命令执行，并核对独立程序和 npm 包中的二进制文件。

提交版本变更后，在 SDK 仓库根目录创建并推送 CLI 标签。

```sh
version=$(node -p "require('./umbra-cli/npm/package.json').version")
git tag "cli-v$version"
git push origin "refs/tags/cli-v$version"
```

CLI 先发布六个平台包，再发布主包。公开安装验证通过后，GitHub Release 提供两个 Windows ZIP、四个 Unix 压缩包和 `SHA256SUMS`。CLI 版本独立于 SDK 版本。

## 发布重试

[发布脚本](../.github/scripts/publish-npm.mjs) 会先检查所有 npm 包的登记信息。缺少包名时停止发布。对于同名同版本的软件包，仅在 SHA-512 摘要相同时跳过。部分发布成功后，使用同一批构建产物重试失败的任务。如果摘要存在差异，先核对标签对应的提交和构建环境。
