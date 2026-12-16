# 结构化同步

[桌面客户端](desktop.md)通过设备签名交换 JSON 记录。同步空间中的记录由命名空间、集合与记录标识共同确定。SDK 返回服务端接受、拒绝或判定为冲突的变更，应用负责本地事务和合并策略。

## 首次同步

远端空间可能包含数据时，先调用快照接口读取远端记录和版本。向空空间新增记录时，基础版本使用 `0`。每条变更分配独立的 `mutation_id`，重试时沿用原值。

## 提交变更

以下示例向 `library` 空间提交一条游戏记录。批量提交时，从本地待发送队列中取出多条变更，放入同一次交换请求。单次请求最多包含 500 条变更，JSON 总量上限为 4 MiB。应用负责分批，建议将变更内容控制在约 3.5 MiB 以内，为其他字段保留空间。

### Go

```go
key := umbra.SyncRecordKey{
	Namespace:  "lunabox.library",
	Collection: "games",
	RecordID:   "game-1",
}
mutation, err := umbra.NewUpsertMutation("mutation-1", key, 1, 0, map[string]any{
	"name": "Example Game",
})
if err != nil {
	panic(err)
}
result, err := client.Sync.Exchange(ctx, umbra.SyncExchangeInput{
	Space:     umbra.SyncSpace{Name: "library"},
	Mutations: []umbra.SyncMutation{mutation},
})
if err != nil {
	panic(err)
}
fmt.Println(len(result.Conflicts))
```

### Rust

```rust
use serde_json::json;
use umbra_sdk::{SyncExchangeInput, SyncMutation, SyncRecordKey};

let key = SyncRecordKey {
    namespace: "lunabox.library".to_string(),
    collection: "games".to_string(),
    record_id: "game-1".to_string(),
};
let mut input = SyncExchangeInput::new("library");
input.mutations.push(SyncMutation::upsert(
    "mutation-1",
    key,
    1,
    0,
    json!({"name": "Example Game"}),
)?);
let result = client.sync().exchange(input).await?;
println!("Conflicts: {}", result.conflicts.len());
```

### TypeScript

```ts
import { newUpsertMutation } from '@umbrae-labs/umbra-sdk'

const mutation = newUpsertMutation(
  'mutation-1',
  { namespace: 'lunabox.library', collection: 'games', record_id: 'game-1' },
  1,
  0,
  { name: 'Example Game' },
)

const result = await client.sync.exchange({
  space: { name: 'library' },
  mutations: [mutation],
})
```

## 应用结果

把远端变更、每条本地变更的处理结果和下一页游标放在同一笔本地事务中保存。事务失败时保留原游标。服务端仍有后续数据时，使用新游标和空变更数组继续请求。

| 语言 | 快照方法 | 下一页游标 | 后续数据标记 |
| --- | --- | --- | --- |
| [Go](../umbra-go/sync.go) | `client.Sync.Snapshot` | `NextCursor` | `HasMore` |
| [Rust](../umbra-rust/src/sync.rs) | `client.sync().snapshot` | `next_cursor` | `has_more` |
| [TypeScript](../umbra-typescript/src/sync.ts) | `client.sync.snapshot` | `next_cursor` | `has_more` |
