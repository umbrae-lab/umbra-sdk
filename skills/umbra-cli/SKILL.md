---
name: umbra-cli
description: 配置和检查 Umbra CLI 发布环境，申请插件市场标识、绑定 umbra.json、校验 ZIP、上传版本并查询审核状态。用于准备 Umbra 插件市场发布环境、发布插件或排查发布失败。插件开发与构建遵循目标管理器的官方说明。
---

# 使用 Umbra CLI 发布插件

先区分用户要求的操作范围。仅准备发布时，完成可用的检查并报告结果。申请新标识、切换绑定、上传版本和撤回版本各自以用户授权为准。上传可能立即公开版本。

## 检查发布环境

优先使用项目指定的 `@umbrae-lab/cli` 版本，其次使用本机的 `umbra`。用 `umbra --version --json` 检查版本，用 `umbra --help` 核实包含 `plugin publish`。项目安装时将命令前缀换成 `npm exec -- umbra`。缺少 CLI 时可用 `npx --yes @umbrae-lab/cli --version --json` 验证临时调用，后续沿用该前缀。

用户仅要求配置环境时，报告 CLI 版本、调用方式与管理器工具的检查结果，到此结束。登录、申请插件、生成 `umbra.json` 和上传均留到用户要求相应操作时执行。

在目标插件目录执行发布命令。自动化调用附加 `--json --non-interactive`，检查退出码和 `success`，成功读取 `data`，失败读取 `error`。

## 准备插件包

用户提供成品 ZIP 时保留原包。从源码构建时，依据目标管理器的官方开发技能、文档和项目脚本测试及打包。记录生成的 ZIP 文件名和工具提供的 SHA-256，以便与 Umbra 预检结果核对。

检查文件清单，确认包含根目录的 `plugin.json` 和入口文件，排除凭据等私有文件。Umbra 要求清单中的 `icon` 指向包内的 SVG、PNG 或 WebP 文件，大小上限为 512 KiB。遇到 `puzzle-outline` 等宿主内置图标名时，改用 `assets/icon.svg` 等实际资源，或在无需图标时省略字段。变更后重新打包。

## 确认市场与作者

读取当前目录的 `umbra.json`，核对 `market`、`pluginKey` 和数字编号 `pluginId`。`pluginKey` 必须与 ZIP 中的 `plugin.json.id` 相同。已有正确绑定时跳过申请和绑定。即使仅运行 `validate` 也需要绑定文件，缺失时保留打包结果并说明原因，禁止猜测编号。

首次申请、绑定和查询作者记录需要平台 OAuth 会话。使用 `umbra whoami --json --non-interactive` 核对账号。缺少会话时，由用户在交互终端执行 `umbra login` 完成浏览器授权。仅持有 `UMBRA_PUBLISH_TOKEN` 且项目已有绑定时，可跳至发布预检。通过密钥管理服务提供限定到目标插件的令牌，避免在命令、日志或回复中展示令牌。

```sh
umbra market list --json --non-interactive
umbra market categories --market lunabox --json --non-interactive
umbra plugin list --json --non-interactive
```

将示例中的市场、插件和分类替换为实际值。在本人插件中按市场和标识查找。仅在首次申请时执行 `claim`，使用当前市场启用的 1 至 3 个分类，多个标识以逗号分隔。

```sh
umbra plugin claim --market lunabox --plugin example --categories metadata --json --non-interactive
```

确认作者名下有该插件后，使用 `link` 生成当前目录的 `umbra.json`。遇到绑定冲突时核实目标，只有用户明确要求切换时才使用 `--relink`。

```sh
umbra plugin link --market lunabox --plugin example --json --non-interactive
```

## 发布预检

将变量 `ZIP` 设为本次打包生成的文件名或用户指定的本地 ZIP 文件名。

```sh
umbra plugin validate "$ZIP" --json --non-interactive
umbra plugin publish "$ZIP" --dry-run --json --non-interactive
```

核对目标市场、插件、版本和 SHA-256。新版本号须高于全部保留版本，包括被拒绝、隐藏和吊销的版本。插件状态为 `pending`、`listed` 或 `unlisted` 时可以提交版本。

| 预检的 `data.checks` | 检查范围 |
| --- | --- |
| `local_and_author` | OAuth 会话同时核对作者记录、绑定、插件状态和版本顺序。 |
| `local` | 发布命令优先使用环境中的 `UMBRA_PUBLISH_TOKEN`，预检仅检查本地包。服务端在上传时验证令牌权限、目标和版本。 |

## 上传与核实

确认发布授权涵盖目标和版本，复核 ZIP 摘要与预检一致。使用本次更新说明替换 `$CHANGELOG`，没有更新说明时省略该参数。

```sh
umbra plugin publish "$ZIP" --changelog="$CHANGELOG" --json --non-interactive
```

按回执报告市场、插件、版本、摘要和审核状态。`pending` 表示等待管理员审核，`published` 表示版本发布成功。可信作者在市场开启 `auto_publish_trusted` 时可自动发布。插件上架另行审核，公开展示要求市场开放、插件为 `listed` 且有 `published` 版本。需要确认新版公开展示时，用 `umbra market search --market lunabox example --json --non-interactive` 核对 `data.items` 中的 `id` 和 `latest_version`。

有 OAuth 会话时可查询插件及版本记录。

```sh
umbra plugin status --json --non-interactive
umbra plugin versions --json --non-interactive
```

上传超时、回执异常或出现 `version_conflict` 时，先按版本号和摘要核查服务端记录。只有发布令牌时，借助作者门户核实。结果未明时暂停重试。仅在用户要求撤回指定待审版本时使用 `umbra plugin withdraw VERSION --json --non-interactive`，该命令会删除待审记录。
