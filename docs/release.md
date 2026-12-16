# SDK 与 CLI 发布

本页供仓库维护者发布软件包。向插件市场上传插件版本请参阅[插件作者命令行](cli.md)。

## 手动发布

在 [GitHub Actions](https://github.com/umbrae-lab/umbra-sdk/actions) 中选择发布任务，点击 **Run workflow**，选择包含待发布代码的分支，在 **version** 中填写三段数字，例如 `0.1.0`。输入时省略 `v` 和 `cli-v` 前缀。仅支持正式版本号。

| 发布任务 | 输入示例 | 自动创建的标签 |
| --- | --- | --- |
| [Umbra CLI Release](../.github/workflows/cli-release.yml) | `0.1.0` | `cli-v0.1.0` |
| [SDK Release](../.github/workflows/sdk-release.yml) | `0.4.0` | `v0.4.0` 和 `umbra-go/v0.4.0` |

两项任务独立发布。推送标签或创建拉取请求均不会触发发布。首次使用前，先将两份配置合并到默认分支。发布新版本时，CLI 的 **resume_run_id** 留空。GitHub Actions 使用所选分支在启动时的提交，标签指向该提交。

[版本准备脚本](../.github/scripts/prepare-release.mjs) 仅在构建环境中设置版本。分支中保留的版本号供本地构建使用，正式发布版本以输入值为准。CLI 更新主包模板，SDK 同时更新 TypeScript 包版本、Rust 清单和锁文件中的本包版本。依赖版本保持原值。

## npm 可信发布

两个发布任务使用 GitHub 托管的 Ubuntu 运行器和 `npm` 环境。构建任务先生成压缩包，只有 npm 发布任务需要 `id-token: write` 权限。npm 通过 GitHub OIDC 完成认证。

在 npm 为每个包设置 GitHub Actions 可信发布者。组织填写 `umbrae-lab`，仓库填写 `umbra-sdk`，环境填写 `npm`，允许执行 `npm publish`。文件名仅填写下表中的名称。如果 GitHub 的 `npm` 环境限制部署来源，允许所选发布分支。

| npm 包 | 发布配置文件 |
| --- | --- |
| `@umbrae-lab/sdk` | `sdk-release.yml` |
| `@umbrae-lab/cli` | `cli-release.yml` |
| `@umbrae-lab/cli-darwin-x64`、`@umbrae-lab/cli-darwin-arm64` | `cli-release.yml` |
| `@umbrae-lab/cli-linux-x64`、`@umbrae-lab/cli-linux-arm64` | `cli-release.yml` |
| `@umbrae-lab/cli-win32-x64`、`@umbrae-lab/cli-win32-arm64` | `cli-release.yml` |

首次发布前，先将对应的发布配置合并到仓库，再确认各包名存在于 npm。新包可参照 [npm 分阶段发布指南](https://docs.npmjs.com/staged-publishing/) 登记包名，为正式发布保留目标版本号。配置完成后，按 [npm 可信发布指南](https://docs.npmjs.com/trusted-publishers/) 的时限完成首次发布。

## SDK 检查与发布

从 SDK 仓库根目录执行检查。嵌套在 Umbra Core 仓库内开发时，Go 命令使用 `GOWORK=off` 运行独立模块。

```sh
(cd umbra-go && GOWORK=off go test ./...)
(cd umbra-rust && cargo test --locked)
(cd umbra-typescript && pnpm install --frozen-lockfile && pnpm typecheck && pnpm test && pnpm build)
```

三套 SDK 共用[市场测试数据](../testdata/market.json)。测试和打包通过后，发布任务创建 `vX.Y.Z` 标签。发布任务将 TypeScript 包发布到 npm，使用 `CARGO_REGISTRY_TOKEN` 将 Rust 包发布到 crates.io，随后创建 `umbra-go/vX.Y.Z` 模块标签和 GitHub Release。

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

CLI 先发布六个平台包，再发布主包。公开安装验证通过后，GitHub Release 提供两个 Windows ZIP、四个 Unix 压缩包和 `SHA256SUMS`。CLI 版本独立于 SDK 版本。

## 发布重试

[发布脚本](../.github/scripts/publish-npm.mjs) 在上传前检查所有包名和版本。缺少包名时停止发布。同名同版本的包仅在 SHA-512 摘要相同时跳过，摘要有差异时停止发布。

npm 接收上传后，公开版本可能需要几分钟。脚本每隔 15 秒查询一次，每批最多等待 15 分钟。CLI 先提交缺少的平台包，等所有平台包的摘要通过校验后再提交主包。遇到 `E409` 版本冲突时，脚本等待目标版本公开并校验摘要。超时后，先查看日志中的包名和版本，在 npm 确认处理状态。

通常在原运行记录中选择 **Re-run failed jobs**，复用原始提交和构建产物。该操作会继续使用原提交中的发布脚本。发布新代码时应填写新的版本号。

### 使用新版发布脚本恢复 CLI 发布

如果原脚本存在故障，且原运行记录仍保留 `cli-release` 构建产物，在 **Umbra CLI Release** 中选择 **Run workflow**。选择包含修复的分支，**version** 填写原版本号，**resume_run_id** 填写原运行记录网址中 `/actions/runs/` 后的数字，省略 `/job/` 及后续内容。

恢复任务会核对原运行记录所属的仓库、发布配置和提交。原提交必须与 `cli-vX.Y.Z` 标签一致。任务下载原始压缩包，重新验证校验和与本地安装结果，再继续发布。原标签保持原值，npm 的发布证明关联本次恢复任务。
