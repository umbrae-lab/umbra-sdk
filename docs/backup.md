# 文件备份

完成[设备注册](desktop.md)后，SDK 使用设备凭据签署备份 API 请求。备份地址包含分类与版本。`db` 和 `full` 使用空主体，`game` 和 `asset` 还需提供游戏或资源标识。结构化 JSON 记录使用[同步接口](sync.md)。

## 上传

文件上传辅助方法可以先计算 SHA-256，再向服务端查询能否复用相同内容。需要上传时，SDK 申请预签名地址，将文件发送到对象存储，最后向 Umbra 确认上传结果。

以下示例在客户端登录后、退出前执行。

### Go

```go
upload, err := client.Backup.UploadFile(
	ctx,
	umbra.GameBackup("mc", "2026-05-10T20-00-00"),
	"world.zip",
	umbra.UploadOptions{
		ComputeHash:     true,
		NegotiateByHash: true,
		Progress:        func(done, total uint64) {},
	},
)
if err != nil {
	panic(err)
}
fmt.Println(upload.BackupID)
```

### Rust

```rust
use umbra_sdk::{BackupAddress, UploadOptions};

client.backups()
    .upload_file(
        BackupAddress::game("mc", "2026-05-10T20-00-00"),
        "world.zip",
        UploadOptions {
            compute_hash: true,
            negotiate_by_hash: true,
            ..Default::default()
        },
    )
    .await?;
```

### TypeScript

```ts
import { gameBackup } from '@umbrae-labs/umbra-sdk'
import { uploadFile } from '@umbrae-labs/umbra-sdk/node'

await uploadFile(client.backups, gameBackup('mc', 'v1'), 'world.zip')
```

## 自行处理文件传输

需要控制文件传输时，先申请预签名地址。以下调用仅完成申请，应用还需上传文件并确认结果。

### Go

```go
presign, err := client.Backup.PresignUpload(ctx, umbra.PresignUploadInput{
	Address:     umbra.GameBackup("mc", "v1"),
	FileSize:    1024,
	ContentType: "application/zip",
})
if err != nil {
	panic(err)
}
fmt.Println(presign.BackupID)
```

### Rust

```rust
let presign = client
    .backups()
    .presign_upload(umbra_sdk::PresignUploadInput {
        address: BackupAddress::game("mc", "v1"),
        file_size: 1024,
        content_type: "application/zip".to_string(),
        content_hash: None,
    })
    .await?;
println!("Backup ID: {}", presign.backup_id);
```

### TypeScript

```ts
await client.backups.presignUpload({
  address: gameBackup('mc', 'v1'),
  fileSize: 1024,
  contentType: 'application/zip',
})
```

## 下载

通过备份编号或备份地址指定目标。SDK 申请预签名下载地址，再将内容保存到本地文件。Node.js 与 Electron 的文件辅助方法采用流式传输。

| 语言 | 文件上传与下载实现 |
| --- | --- |
| Go | [UploadFile 和 DownloadFile](../umbra-go/backup.go) |
| Rust | [upload_file 和 download_file](../umbra-rust/src/backup.rs) |
| TypeScript | [uploadFile 和 downloadFile](../umbra-typescript/src/node.ts) |
