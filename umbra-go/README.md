# umbra-go

Go SDK for game managers using Umbra accounts, backups, structured sync and plugin markets.

```sh
go get github.com/Umbrae-Labs/umbra-sdk/umbra-go@latest
```

Use `umbra.New` for account and device services. For a public plugin catalog, create an anonymous client with `umbra.NewMarketClient`.

The standalone market client requires the app’s public OAuth `ClientID` for usage statistics. User sign-in is optional.

[Desktop setup](https://github.com/umbrae-lab/umbra-sdk/blob/main/docs/desktop.md#go) · [Backups](https://github.com/umbrae-lab/umbra-sdk/blob/main/docs/backup.md#go) · [Sync](https://github.com/umbrae-lab/umbra-sdk/blob/main/docs/sync.md#go) · [Plugin market](https://github.com/umbrae-lab/umbra-sdk/blob/main/docs/market.md#go)
