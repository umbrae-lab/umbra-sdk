# Umbra SDK

Umbra SDK is a set of client libraries for integrating game managers with
Umbra backup, structured synchronization and plugin markets.

It provides a unified way to connect desktop game managers to Umbra account
authorization, device registration, signed backup APIs, and upload/download
workflows. Support popular desktop development frameworks such as Electron, Tauri, and Walis

## Packages

| SDK | Directory | Package |
| --- | --- | --- |
| TypeScript | `umbra-typescript` | `@umbrae-labs/umbra-sdk` |
| Rust | `umbra-rust` | `umbra-sdk` |
| Go | `umbra-go` | `github.com/Umbrae-Labs/umbra-sdk/umbra-go` |

## What It Handles

- OAuth login for desktop clients
- Device registration and device secret rotation
- Signed requests for protected backup and sync APIs
- Backup upload and download helpers
- Generic JSON exchange and snapshot clients with explicit conflict results
- Same-origin endpoint defaults for Umbra deployments

## CLI distribution

See [installation options](umbra-cli/README.md#install-a-release) for npm,
npx and GitHub Releases. The CLI has independent `cli-vX.Y.Z` tags. SDK releases
keep using `vX.Y.Z`. See [release setup](RELEASING.md) for npm trusted publishing.

## Plugin market

Game managers can browse a tenant's market without account login or device
registration. See the [Go](umbra-go/README.md#public-market-client),
[Rust](umbra-rust/README.md#public-market-client) and
[TypeScript](umbra-typescript/README.md#public-market-client) examples.

| Operation | Go | Rust | TypeScript |
| --- | --- | --- | --- |
| Homepage | `Categories`, `Banners` | `categories`, `banners` | `categories`, `banners` |
| Search and details | `ListPlugins`, `GetPlugin` | `list_plugins`, `get_plugin` | `listPlugins`, `getPlugin` |
| Collections | `ListCollections`, `GetCollection` | `list_collections`, `get_collection` | `listCollections`, `getCollection` |
| Export ZIP | `DownloadCollection` | `download_collection` | `downloadCollection` |
| CDN documents | `FetchIndex`, `FetchRevocations` | `fetch_index`, `fetch_revocations` | `fetchIndex`, `fetchRevocations` |
| Select a release | `ResolveVersion` | `resolve_version` | `resolveVersion` |
| Batch updates | `CheckUpdates` | `check_updates` | `checkUpdates` |
| Verify package | `DownloadVerified` | `download_verified` | `downloadVerified` |
| Install count | `RecordInstall` | `record_install` | `recordInstall` |

Use HTTPS base URLs without API or market suffixes. The CDN base defaults to the
API origin. Each client revalidates cached CDN documents using ETags in memory.
A batch check requires matching tenant, schema and revision. On failure retain
the last valid revocation list in the host and retry later. A single release
lookup reads the complete published history. Batch checks fall back to this
history when none of the 20 indexed versions qualify.

The default engine key is the market key. The host can override the engine key
and range matcher. The built-in matcher follows LunaBox conventions, including
space-separated constraints, `||`, comparison operators, `*`, same-major `^`
and same-minor `~`. It ignores host prerelease suffixes for engine checks.
Release ordering follows semantic version precedence.

An update check takes a map of installed plugin keys to version strings. It
reports the current revocation even when a plugin is absent from the index.
Apply `disable` to installed plugins and display the reason for `warn`. Pass
only a selected release to verified download. The client rechecks revocations
and enforces the configured CDN, size and SHA-256 before returning bytes.
The host controls confirmation, permission checks, extraction and installation.
After installation, report the plugin key, version and a persistent installation
ID. A duplicate event returns false. Statistics failures can be ignored.

The collection ZIP is an export of the latest available releases. It has no
aggregate digest and can contain incompatible versions. To install a collection,
resolve and verify each available member independently.

The [Umbra CLI](umbra-cli/README.md) uses the Go SDK for market searches,
author login, project binding and version uploads. The CLI keeps its keyring
and semantic version dependencies in a separate Go module.
