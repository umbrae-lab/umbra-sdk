# 插件作者命令行

Umbra CLI 使用一个平台账号管理多个市场中的插件。插件项目通过当前目录的 `umbra.json` 指定发布目标。宿主工具负责构建与测试插件，CLI 接收打包完成的 ZIP。如果要在管理器中展示商店，请参阅[插件市场接入](market.md)。

## 让编程助手配置环境

把这段话交给编程助手即可。使用其他管理器时，将 LunaBox 换成相应名称。

> 请帮我配置 LunaBox 插件开发和 Umbra 市场发布环境。先检查现有工具，再用 Vercel Skills 为当前编程助手按用户安装缺少的技能。从 GitHub 的 `umbrae-lab/umbra-sdk` 安装 `umbra-cli` 技能，按 LunaBox 官方文档配置开发技能和工具。优先复用现有 Umbra CLI，缺少时通过 `npx --yes @umbrae-lab/cli` 调用。请验证两边的工具并报告结果。保持项目文件原样，登录和发布等我另行授权。

### 助手如何安装技能

[Vercel Skills](https://github.com/vercel-labs/skills/blob/main/docs/commands.md) 从 SDK 仓库的 [skills 目录](../skills/umbra-cli/SKILL.md) 读取技能。使用 Node.js 22.20.0 或更高版本运行安装器。以 Codex 为例，`-g` 让同一用户的所有项目共享技能，`-a` 指定当前助手。安装前先查看列表，复用来源一致的技能。

```sh
npx --yes skills@latest list -g -a codex
npx --yes skills@latest add umbrae-lab/umbra-sdk --skill umbra-cli -g -a codex -y
npx --yes skills@latest list -g -a codex
```

使用其他助手时，将 `codex` 替换为[对应标识](https://github.com/vercel-labs/skills/blob/main/docs/agents.md)。在本地测试尚未合并到默认分支的技能时，将 `umbrae-lab/umbra-sdk` 换成 SDK 仓库的本地目录。团队希望随项目管理技能版本时，可省略 `-g`。

技能提供操作说明，Umbra CLI 负责执行命令。通过 `npx --yes @umbrae-lab/cli --version --json` 验证临时调用。管理器的开发工具由各自的维护者提供，例如 LunaBox 的 [lunabox-plugin 技能和模板](https://github.com/Saramanda9988/LunaBox-plugins)。实际编译和测试应在目标插件项目中进行。

## 安装

npm 启动器要求 Node.js 18 或更高版本。全局安装后使用 `umbra`，临时调用可执行 `npx --yes @umbrae-lab/cli --help`。

```sh
npm install --global @umbrae-lab/cli
umbra --version
```

npm 根据系统和架构安装对应的可选依赖。缺少平台包时，使用 `--include=optional` 重新安装。项目内使用 `npm install --save-dev --save-exact @umbrae-lab/cli` 固定版本，提交锁文件，通过 `npm exec -- umbra` 调用。

独立程序可从 [GitHub Releases](https://github.com/umbrae-lab/umbra-sdk/releases) 的 `cli-vX.Y.Z` 版本下载。根据操作系统选择 `darwin`、`linux` 或 `windows`，架构选择 `amd64` 或 `arm64`。使用 `SHA256SUMS` 核对压缩包摘要，将解压得到的 `umbra` 或 `umbra.exe` 放入 PATH 中的目录。

从源码安装时，在 SDK 仓库根目录执行以下命令。[CLI 模块](../umbra-cli/go.mod) 使用相邻的 Go SDK 源码，要求 Go 1.25.7 或更高版本。

```sh
cd umbra-cli
GOWORK=off go install ./cmd/umbra
```

在 PowerShell 中可先执行 `$env:GOWORK = "off"`，再运行 `go install ./cmd/umbra`。将 Go 安装可执行文件的目录加入 PATH。

## 登录与市场查询

```sh
umbra login
umbra whoami
umbra market list
umbra market categories --market lunabox
umbra market search --market lunabox metadata
umbra plugin list
```

`login` 打开系统浏览器，使用 OAuth 授权码和 PKCE 完成登录。回调地址为 `http://127.0.0.1:43827/auth/callback`。系统凭据存储保存一份与 API 地址和签发方绑定的会话，支持 macOS 钥匙串、Windows 凭据管理器和 Linux Secret Service。执行 `umbra logout` 可撤销令牌并清除本地会话。

## 申请和绑定插件

首次申请插件时，选择目标市场启用的 1 至 3 个分类。插件标识须与 ZIP 内 `plugin.json` 的 `id` 一致。可信作者的申请可能自动通过。

```sh
umbra plugin claim --market lunabox --plugin example --categories metadata --reason "Metadata importer"
```

对于名下的插件，在对应项目目录执行绑定命令。

```sh
umbra plugin link --market lunabox --plugin example
```

CLI 按市场与插件标识查询作者记录，将服务端分配的编号保存到 `umbra.json`。以下编号仅作示例。

```json
{
  "market": "lunabox",
  "pluginKey": "example",
  "pluginId": 42
}
```

将该文件随项目提交。一个仓库包含多个插件时，每个插件目录各自绑定。发布命令仅读取当前目录的配置，切换目标须使用 `plugin link --relink` 并重新指定市场和插件标识。

## 声明运行平台

插件分类用于描述功能。每次发布时，CLI 从 ZIP 根目录的 `plugin.json` 读取可选字段 `platforms`。例如，Hitode 仅支持 Apple Silicon Mac。

```json
{
  "id": "hitode",
  "version": "0.1.1",
  "apiVersion": 1,
  "name": { "en-US": "Hitode Runtime" },
  "platforms": ["darwin-arm64"]
}
```

通用插件省略该字段。声明时至少填写一个值，每个值只能出现一次。系统限 `darwin`、`linux`、`windows`，架构限 `amd64`、`arm64`。两者以连字符连接，例如 `["windows-amd64", "linux-arm64"]`。

`validate` 和 `publish --dry-run` 会检查枚举值并显示声明的平台。CLI 允许跨平台构建。旧版如果缺少声明，客户端仍会将其视为通用版本。发布新版后，请隐藏实际仅支持特定平台且缺少声明的旧版。

## 检查与发布

```sh
umbra plugin info --json
umbra plugin validate dist/example-1.0.0.zip --json
umbra plugin publish dist/example-1.0.0.zip --dry-run --json
```

`validate` 在本地检查 ZIP 结构、体积、插件标识、版本、API 版本、名称、入口和图标。使用 OAuth 会话时，`publish --dry-run` 还会核对服务端的插件编号、市场、标识与状态，并比较全部保留版本。新版本号须高于这些版本，包括审核拒绝和隐藏的版本。预览结果包含 ZIP 的 SHA-256。

取得发布授权后，上传经过检查的同一份 ZIP。

```sh
umbra plugin publish dist/example-1.0.0.zip --changelog "First release" --json
umbra plugin status --json
umbra plugin versions --json
```

上传结果中的 `pending` 表示等待审核，`published` 表示版本发布成功。插件上架与版本审核分别处理。CLI 核对响应中的插件编号、版本、状态与摘要。如果请求超时或响应与提交内容有差异，先查询版本记录再决定是否重试。执行 `umbra plugin withdraw 1.0.0` 会撤回对应的待审版本，删除记录并尝试清理插件包。

## Agent 与持续集成

将管理器打包工具生成的 ZIP 交给 Umbra，并核对双方输出的 SHA-256。向市场提交时，`plugin.json` 的 `icon` 应指向包内的 SVG、PNG 或 WebP 文件，大小上限为 512 KiB。管理器内置的图标名称仅适用于宿主，无需图标时可省略该字段。

自动化命令使用 `--json --non-interactive`。标准输出为一个 JSON 对象，`success` 表示执行结果，成功时返回 `data`，失败时返回 `error`。退出码分别为 0 和 1。浏览器登录需要交互环境。

仅上传版本的任务应通过密钥管理服务注入限定到单个插件的 `UMBRA_PUBLISH_TOKEN`。设置该变量后，发布命令优先使用发布令牌。其他作者操作需要 OAuth 会话。

| 发布预检返回值 | 检查范围 |
| --- | --- |
| `local` | 发布令牌仅允许上传，市场归属、令牌范围与版本顺序由服务端在上传时检查 |
| `local_and_author` | OAuth 会话允许同时检查本地 ZIP 与服务端作者记录 |

使用支持 `market` 上传字段的 Umbra Core 版本。旧服务端可能忽略此字段，多个市场存在同名插件时尤其需要限定令牌范围。

## Go SDK 作者接口

CLI 使用 [Go SDK 的市场模块](../umbra-go/market.go)。`client.Market.Categories` 和 `Search` 支持匿名查询。`Author`、`Markets`、`Plugins`、`Plugin`、`Claim` 和 `Withdraw` 需要平台 OAuth 会话。游戏管理器的租户会话仅用于租户服务。

`Upload` 接受 `UploadPluginInput`，其中包含市场标识、插件数字编号、版本、ZIP 字节以及可选的更新说明。`PublishToken` 有值时使用发布令牌。SDK 拒绝上传重定向，并核对服务端返回的摘要和版本信息。

## 自托管服务

默认 API 地址为 `https://api.umbrae.cc`，签发方为 `https://accounts.umbrae.cc`。在 `~/.config/umbra/config.json` 配置自托管服务。如果 `XDG_CONFIG_HOME` 为绝对目录，配置文件位于 `$XDG_CONFIG_HOME/umbra/config.json`。

```json
{
  "endpoint": "https://api.example.org",
  "issuer": "https://accounts.example.org"
}
```

填写 HTTPS 来源地址，省略 `/api/v1` 等后缀。本机回环地址也支持 HTTP。自定义 API 地址时，签发方默认与 API 同源。配置解析见 [config.go](../umbra-cli/cmd/umbra/config.go)。
