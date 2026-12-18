# 插件市场接入

每个公开市场客户端绑定一个租户键，匿名访问市场。管理器须提供 API 根地址、市场标识和应用的公开 OAuth 客户端标识。省略 CDN 地址时默认使用 API 根地址。插件作者提交版本请参阅 [CLI 指南](cli.md)。

## 客户端标识

升级 SDK 时，请在独立市场客户端的配置中补充 `ClientID`、`client_id` 或 `clientId`。例如 LunaBox 桌面应用访问 `lunabox` 市场时使用 `lunabox-desktop`。应用版本可选。Go 主客户端的公开查询自动沿用初始化时的 `Config.ClientID`。

客户端标识为 1 至 128 位，允许英文字母、数字和 `._:+-`。应用版本为 1 至 64 位，首位为英文字母或数字，其余字符还可使用 `._+-`。标识仅供统计，须使用公开值，切勿填写令牌、密钥或设备指纹。

SDK 对市场 API 请求自动添加 `X-Umbra-Client-Id`、`X-Umbra-SDK`、`X-Umbra-SDK-Version`，提供应用版本时还会添加 `X-Umbra-Client-Version`。浏览器跨域部署须允许上述请求头。索引、吊销清单和插件包请求均省略这些字段。服务端将缺失或未登记的来源归为 `unknown`，旧版 SDK 仍可匿名访问。

## 浏览市场

### Go

```go
package example

import (
	"context"
	"fmt"
	umbra "github.com/Umbrae-Labs/umbra-sdk/umbra-go"
)

func browse(ctx context.Context) error {
	market, err := umbra.NewMarketClient(umbra.MarketConfig{
		BaseURL: "https://api.umbrae.cc", CDNURL: "https://cdn.umbrae.cc",
		Market: "lunabox", ClientID: "lunabox-desktop", ClientVersion: "2.1.0",
	})
	if err != nil {
		return err
	}
	page, err := market.ListPlugins(ctx, umbra.MarketQuery{
		Category: "metadata", Sort: "updated", Page: 1, PageSize: 20,
	})
	if err != nil {
		return err
	}
	for _, p := range page.Items {
		fmt.Println(p.ID, p.Name)
	}
	return nil
}
```

### Rust

```rust
use umbra_sdk::{MarketClient, MarketConfig, MarketHost, MarketQuery, UmbraError};

pub async fn browse() -> Result<(), UmbraError> {
    let market = MarketClient::new(MarketConfig {
        base_url: "https://api.umbrae.cc".into(),
        cdn_url: Some("https://cdn.umbrae.cc".into()),
        market: "lunabox".into(),
        client_id: "lunabox-desktop".into(),
        client_version: Some("2.1.0".into()),
        ..Default::default()
    })?;
    let page = market.list_plugins(&MarketQuery {
        category: "metadata".into(), sort: "updated".into(), page: 1, page_size: 20,
        ..Default::default()
    }).await?;
    let host = MarketHost { api_version: 1, version: "2.1.0".into(), ..Default::default() };
    let installed = std::collections::BTreeMap::from([("example".into(), "1.0.0".into())]);
    let updates = market.check_updates(&installed, &host).await?;
    println!("{updates:?}");
    for plugin in page.items {
        println!("{} {:?}", plugin.id, plugin.name);
    }
    Ok(())
}
```

### TypeScript

```ts
import { MarketClient } from '@umbrae-lab/sdk'

const market = new MarketClient({
  baseUrl: 'https://api.umbrae.cc',
  cdnUrl: 'https://cdn.umbrae.cc',
  market: 'lunabox',
  clientId: 'lunabox-desktop',
  clientVersion: '2.1.0',
})
const [categories, banners, plugins] = await Promise.all([
  market.categories(),
  market.banners(),
  market.listPlugins({ category: 'metadata', sort: 'updated', page: 1, pageSize: 20 }),
])
const host = { apiVersion: 1, version: '2.1.0' }
const updates = await market.checkUpdates({ example: '1.0.0' }, host)
```

市场客户端的 API 和 CDN 配置均填写 HTTPS 根地址，省略 `/api/v1` 和市场后缀。浏览器需要支持 Web Crypto，并允许跨域访问 API 和 CDN。Electron 应用也可以在主进程发起请求。

## 接口对照

| 功能 | Go | Rust | TypeScript |
| --- | --- | --- | --- |
| 分类与轮播图 | `Categories`, `Banners` | `categories`, `banners` | `categories`, `banners` |
| 插件列表与详情 | `ListPlugins`, `GetPlugin` | `list_plugins`, `get_plugin` | `listPlugins`, `getPlugin` |
| 合集 | `ListCollections`, `GetCollection` | `list_collections`, `get_collection` | `listCollections`, `getCollection` |
| 导出合集 | `DownloadCollection` | `download_collection` | `downloadCollection` |
| 索引与吊销清单 | `FetchIndex`, `FetchRevocations` | `fetch_index`, `fetch_revocations` | `fetchIndex`, `fetchRevocations` |
| 选择版本 | `ResolveVersion` | `resolve_version` | `resolveVersion` |
| 批量检查更新 | `CheckUpdates` | `check_updates` | `checkUpdates` |
| 下载并校验 | `DownloadVerified` | `download_verified` | `downloadVerified` |
| 上报安装 | `RecordInstall` | `record_install` | `recordInstall` |

## 平台兼容性

[平台声明](cli.md#声明运行平台)属于单个版本。插件列表与合集成员的 `platforms` 表示最新版支持的平台。详情与索引中的 `versions` 各自携带该字段。省略时按通用版本处理。SDK 在选择版本、检查更新和下载时核对平台，缺少平台信息的宿主只匹配通用版本。

Go 通过 `CurrentMarketPlatform` 读取宿主编译目标，Rust 使用 `MarketPlatform::current()`。TypeScript 在 Node.js 和 Electron 主进程中读取 `process.platform` 和 `process.arch`。其他环境应向 `MarketHost.platform` 提供宿主平台，例如 `{ apiVersion: 1, version: '2.1.0', platform: 'darwin-arm64' }`。在浏览器中导出合集时，第二个参数可指定同一平台，例如 `market.downloadCollection('starter', 'darwin-arm64')`。

## 版本选择与下载

单个插件的版本选择会读取完整发布历史。以 Go 为例，宿主配置为 `host := umbra.MarketHost{APIVersion: 1, Version: "2.1.0"}`。指定宿主支持的 API 版本和当前宿主版本后，SDK 按语义化版本顺序选择最高兼容版本。Go 返回空指针、Rust 返回 `None`、TypeScript 返回 `null` 时，表示当前没有兼容版本。

默认使用租户键查找 `engines` 约束。宿主可以另设引擎名称或提供匹配函数。默认匹配器支持比较符、通配符 `*`、空格分隔的联合约束和逻辑或 `||`。`^` 限制在相同主版本，`~` 限制在相同主次版本。比较宿主版本时忽略预发布后缀。

SDK 排除标记为 `disable` 的版本。选中带 `warn` 的版本时，管理器应先展示原因。下载前 SDK 再次检查吊销清单，核对 CDN 地址、文件大小和 SHA-256 后返回 ZIP 字节。管理器负责权限确认、解压和安装。

| 语言 | 选择版本 | 下载选中的版本 |
| --- | --- | --- |
| Go | `market.ResolveVersion(ctx, id, host)` | `market.DownloadVerified(ctx, *selected)` |
| Rust | `market.resolve_version(id, &host).await?` | `market.download_verified(&selected).await?` |
| TypeScript | `await market.resolveVersion(id, host)` | `await market.downloadVerified(selected)` |

安装成功后，上报插件标识、实际安装版本和持久保存的安装标识。同一安装标识对同一插件仅首次上报计入安装量，重复上报返回 `false`，原有来源保持不变。统计失败时保留安装结果。

合集 ZIP 仅收录最新版支持目标平台的成员，省略目标平台时仅收录通用版本。整包缺少独立摘要。应用内批量安装时，应逐个选择兼容版本并验证成员插件。

## 更新和吊销

批量检查接受插件标识到本地版本号的映射。SDK 会核对索引与吊销清单的租户、协议版本和修订号，并使用 ETag 在内存中缓存两份文档。索引每个插件最多包含 20 个版本。当这 20 个版本都无法使用时，SDK 会查询完整历史。

检查结果包含当前版本的吊销信息和可用更新。即使插件来自本地 ZIP 或从商店下架，也应检查吊销清单。命中 `disable` 时停用插件，命中 `warn` 时展示原因。获取失败时，宿主可保留最近一次有效清单，稍后重新请求。

| 语言 | 本地版本映射 | 匹配吊销记录 |
| --- | --- | --- |
| [Go](../umbra-go/market_resolve.go) | `map[string]string` | `revocations.Match(id, version)` |
| [Rust](../umbra-rust/src/market/resolve.rs) | `BTreeMap<String, String>` | `revocations.match_version(id, version)` |
| [TypeScript](../umbra-typescript/src/market-resolve.ts) | `Record<string, string>` | `matchRevocation(revocations, id, version)` |
