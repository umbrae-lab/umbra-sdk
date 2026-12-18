# @umbrae-lab/sdk

TypeScript SDK for game managers using Umbra accounts, backups, structured sync and plugin markets.

```sh
pnpm add @umbrae-lab/sdk
```

The main entry exports `UmbraClient` and the anonymous `MarketClient`. Use `@umbrae-lab/sdk/node` for file transfers and `@umbrae-lab/sdk/electron` for device detection in the Electron main process.

The standalone market client requires the app’s public OAuth `clientId` for usage statistics. User sign-in is optional.

[Desktop setup](https://github.com/umbrae-lab/umbra-sdk/blob/main/docs/desktop.md#typescript) · [Backups](https://github.com/umbrae-lab/umbra-sdk/blob/main/docs/backup.md#typescript) · [Sync](https://github.com/umbrae-lab/umbra-sdk/blob/main/docs/sync.md#typescript) · [Plugin market](https://github.com/umbrae-lab/umbra-sdk/blob/main/docs/market.md#typescript)
