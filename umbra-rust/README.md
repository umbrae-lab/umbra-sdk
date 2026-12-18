# umbra-sdk

Rust SDK for game managers using Umbra accounts, backups, structured sync and plugin markets.

```sh
cargo add umbra-sdk
```

Use `UmbraClient::builder()` for account and device services. For a public plugin catalog, use `MarketClient::new`.

The standalone market client requires the app’s public OAuth `client_id` for usage statistics. User sign-in is optional.

[Desktop setup](https://github.com/umbrae-lab/umbra-sdk/blob/main/docs/desktop.md#rust) · [Backups](https://github.com/umbrae-lab/umbra-sdk/blob/main/docs/backup.md#rust) · [Sync](https://github.com/umbrae-lab/umbra-sdk/blob/main/docs/sync.md#rust) · [Plugin market](https://github.com/umbrae-lab/umbra-sdk/blob/main/docs/market.md#rust)
