# 桌面客户端接入

接入[文件备份](backup.md)或[结构化同步](sync.md)前，先在 Umbra 管理后台的客户端接入页面取得 OAuth 客户端标识、回调地址和设备注册令牌。应用通过 OAuth 验证用户身份，随后使用注册令牌为本机申请设备凭据。

## 安装

| 语言 | 安装命令 | 客户端实现 |
| --- | --- | --- |
| Go | `go get github.com/Umbrae-Labs/umbra-sdk/umbra-go@latest` | [client.go](../umbra-go/client.go) |
| Rust | `cargo add umbra-sdk` | [client.rs](../umbra-rust/src/client.rs) |
| TypeScript | `pnpm add @umbrae-labs/umbra-sdk` | [client.ts](../umbra-typescript/src/client.ts) |

TypeScript 主入口使用 Fetch 和 Web Crypto。Node.js 的文件传输和本地回调工具位于 `@umbrae-labs/umbra-sdk/node`。Electron 主进程使用 `@umbrae-labs/umbra-sdk/electron`，该入口还提供系统信息采集工具。

## 服务地址

同源部署只需配置服务根地址。以 `https://umbra.example.com` 为例，SDK 默认使用以下端点。

| 用途 | 默认地址 |
| --- | --- |
| 业务 API | `https://umbra.example.com/api/v1` |
| 浏览器授权 | `https://umbra.example.com/oauth2/auth` |
| 换取和刷新令牌 | `https://umbra.example.com/oauth2/token` |
| 撤销令牌 | `https://umbra.example.com/oauth2/revoke` |

账号站与业务 API 分开部署时，将根地址设为 OAuth 签发方地址，再指定包含 `/api/v1` 的业务 API 地址。配置字段见 [Go](../umbra-go/config.go)、[Rust](../umbra-rust/src/config.rs) 和 [TypeScript](../umbra-typescript/src/config.ts)。本机回调使用 `127.0.0.1`，端口 `0` 表示由系统分配端口。

## 登录与设备注册

以下示例使用文件存储演示凭据读写。正式应用应采用系统凭据存储，将注册令牌随安装程序或受管配置提供。调用根客户端的登录方法时，SDK 会根据设备注册配置登记本机。退出时，SDK 会报告设备离线并清除本地会话。

### Go

```go
package main

import (
	"context"
	"fmt"

	umbra "github.com/Umbrae-Labs/umbra-sdk/umbra-go"
)

func main() {
	ctx := context.Background()

	device, err := umbra.DetectDeviceMetadata(umbra.DeviceMetadataOptions{
		AppVersion:    "1.0.0",
		InstallIDPath: "device-install-id",
	})
	if err != nil {
		panic(err)
	}

	client, err := umbra.New(umbra.Config{
		BaseURL:     "https://umbra.example.com",
		ClientID:    "lunabox-desktop",
		RedirectURI: "http://127.0.0.1:1420/auth/callback",

		TokenStore:    umbra.NewFileTokenStore("tokens.json"),
		DeviceStore:   umbra.NewFileDeviceStore("device.json"),
		BrowserOpener: umbra.SystemBrowserOpener{},

		DeviceRegistration: &umbra.DeviceRegistrationOptions{
			RegistrationToken: "umbra_reg_v1_ucd_xxx.secret_xxx",
			Device:            device,
		},
	})
	if err != nil {
		panic(err)
	}

	if _, err := client.Login(ctx); err != nil {
		panic(err)
	}

	quota, err := client.User.Quota(ctx)
	if err != nil {
		panic(err)
	}
	fmt.Println(quota.AvailableBytes)

	if err := client.Logout(ctx); err != nil {
		panic(err)
	}
}
```

### Rust

示例使用 Tokio 运行异步代码，项目需要启用 Tokio 的 `macros` 和 `rt-multi-thread` 特性。

```rust
use umbra_sdk::{
    detect_device_metadata, DeviceMetadataOptions, DeviceRegistrationInput,
    FileDeviceCredentialStore, FileTokenStore, UmbraClient,
};

#[tokio::main]
async fn main() -> Result<(), umbra_sdk::UmbraError> {
    let device = detect_device_metadata(DeviceMetadataOptions {
        app_version: Some("1.0.0".to_string()),
        install_id_path: Some("device-install-id".into()),
        ..Default::default()
    })?;

    let config = UmbraClient::builder()
        .base_url("https://umbra.example.com")
        .client_id("lunabox-desktop")
        .redirect_uri("http://127.0.0.1:0/auth/callback")
        .token_store(FileTokenStore::new("tokens.json"))
        .device_store(FileDeviceCredentialStore::new("device.json"))
        .device_registration(DeviceRegistrationInput::with_registration_token(
            "umbra_reg_v1_ucd_xxx.secret_xxx",
            device,
        ))
        .build()?;

    let client = UmbraClient::new(config)?;

    client.login().await?;

    let quota = client.user().quota().await?;
    println!("available: {}", quota.available_bytes);

    client.logout().await?;

    Ok(())
}
```

### TypeScript

```ts
import { UmbraClient } from '@umbrae-labs/umbra-sdk'
import {
  detectDeviceMetadata,
  FileDeviceCredentialStore,
  FileTokenStore,
  LoopbackCallbackReceiver,
  SystemBrowserOpener,
} from '@umbrae-labs/umbra-sdk/electron'

const device = await detectDeviceMetadata({
  appVersion: '1.0.0',
  installIdPath: 'device-install-id',
})

const client = new UmbraClient({
  baseUrl: 'https://umbra.example.com',
  clientId: 'lunabox-desktop',
  redirectUri: 'http://127.0.0.1:0/auth/callback',

  tokenStore: new FileTokenStore('tokens.json'),
  deviceStore: new FileDeviceCredentialStore('device.json'),
  browserOpener: new SystemBrowserOpener(),
  callbackReceiver: new LoopbackCallbackReceiver(),

  deviceRegistration: {
    registrationToken: 'umbra_reg_v1_ucd_xxx.secret_xxx',
    device,
  },
})

await client.login()

const quota = await client.user.quota()
console.log(quota)
await client.logout()
```

TypeScript 登录需要提供 `callbackReceiver`。应用自行管理凭据时，可以替换示例中的 `tokenStore` 和 `deviceStore`。测试时可使用主入口导出的 `MemoryTokenStore` 与 `MemoryDeviceCredentialStore`，凭据仅在当前进程中保留。

## 设备信息与密钥

设备注册要求 SDK 采集的元数据。采集函数见 [Go](../umbra-go/device_metadata.go)、[Rust](../umbra-rust/src/device_metadata/mod.rs) 和 [TypeScript](../umbra-typescript/src/electron.ts)。采集器读取主机名、运行架构和操作系统信息，并为本次安装保存随机生成的 `install_id`。设备指纹与安装标识相互独立。

| 系统 | 指纹来源 |
| --- | --- |
| Windows | `MachineGuid` |
| Linux | `/etc/machine-id`，缺失时读取 `/var/lib/dbus/machine-id` |
| macOS | `IOPlatformUUID` |

SDK 将机器标识转换为带版本的 SHA-256 指纹，原始值保留在本机。重装系统或更换主板可能改变指纹。服务端使用指纹关联设备记录，签名验证使用服务端分配的 `device_id` 与 `device_secret`。

### 分开登录和注册

需要自行控制注册时机时，调用认证客户端登录，再调用设备客户端。每种语言的第二段示例展示使用独立凭据字段代替注册令牌的方式。

#### Go 手动注册

```go
if _, err := client.Auth.Login(ctx); err != nil {
	panic(err)
}

device, err := umbra.DetectDeviceMetadata(umbra.DeviceMetadataOptions{
	AppVersion: "1.0.0",
})
if err != nil {
	panic(err)
}

_, err = client.Devices.EnsureRegistered(ctx, umbra.DeviceRegistrationOptions{
	RegistrationToken: "umbra_reg_v1_ucd_xxx.secret_xxx",
	Device:            device,
})
```

```go
_, err := client.Devices.Register(ctx, umbra.DeviceRegistrationOptions{
	CredentialID:     "ucd_xxx",
	CredentialSecret: "credential-secret",
	Device:           device,
})
```

#### Rust 手动注册

```rust
client.auth().login().await?;

client
    .devices()
    .ensure_registered(DeviceRegistrationInput::with_registration_token(
        "umbra_reg_v1_ucd_xxx.secret_xxx",
        device,
    ))
    .await?;
```

```rust
client
    .devices()
    .register(DeviceRegistrationInput::with_credential(
        "ucd_xxx",
        "credential-secret",
        device,
    ))
    .await?;
```

#### TypeScript 手动注册

```ts
await client.auth.login()

const device = await detectDeviceMetadata({ appVersion: '1.0.0' })

await client.devices.ensureRegistered({
  registrationToken: 'umbra_reg_v1_ucd_xxx.secret_xxx',
  device,
})
```

```ts
await client.devices.register({
  credentialId: 'ucd_xxx',
  credentialSecret: 'credential-secret',
  device,
})
```

### 轮换当前设备密钥

| 语言 | 调用方式 |
| --- | --- |
| Go | `rotated, err := client.Devices.RotateSecret(ctx, "")` |
| Rust | `client.devices().rotate_secret(None).await?` |
| TypeScript | `await client.devices.rotateSecret()` |

轮换成功后，SDK 会更新本地设备凭据存储。
