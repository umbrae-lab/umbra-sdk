# umbra-go

Go SDK for Umbra desktop clients.

## Install

```bash
go get github.com/Umbrae-Labs/umbra-sdk/umbra-go@latest
```

## Recommended Desktop Usage

The desktop client receives a setup package from Umbra admin/client-access. Keep
its `registration_token` with the app installer or managed configuration, then
let the SDK register the local device after OAuth login.

```go
package main

import (
	"context"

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

	// OAuth login. When DeviceRegistration is configured, this also reports the
	// device online, reusing the stable server record when possible.
	if _, err := client.Login(ctx); err != nil {
		panic(err)
	}

	quota, err := client.User.Quota(ctx)
	if err != nil {
		panic(err)
	}
	_ = quota

	// Reports this device offline, then clears local device and OAuth sessions.
	if err := client.Logout(ctx); err != nil {
		panic(err)
	}
}
```

`DetectDeviceMetadata` selects the Windows, Linux, or macOS collector at build
time for the target operating system. It includes host name, runtime
architecture, a stable random `install_id`, and operating-system details.

Windows produces a versioned `windows:v1:*` fingerprint from `MachineGuid`.
Linux produces a versioned `linux:v1:*` fingerprint from `/etc/machine-id`,
falling back to `/var/lib/dbus/machine-id`, and reads distribution details from
`/etc/os-release`. macOS produces a versioned `darwin:v1:*` fingerprint from
`IOPlatformUUID` and reads version, build, and model details with standard
system utilities. Only the SHA-256-derived fingerprint is included; the raw
machine identifier remains local. The fingerprint is independent of install
ID, host name, and app version. Reinstalling the operating system or replacing
the main logic board may change the source identifier. The fingerprint is a
risk-control correlation key, not hardware attestation; request trust still
comes from the server-issued `device_id + device_secret`.

Device registration only accepts metadata returned by SDK detection helpers.
Manually constructed `DeviceMetadata` values are rejected by `Register` and
`EnsureRegistered`.

## Manual Device Registration

If you do not want root `client.Login` to auto-register the device, keep using
`client.Auth.Login` and call device registration explicitly.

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

_, err := client.Devices.EnsureRegistered(ctx, umbra.DeviceRegistrationOptions{
	RegistrationToken: "umbra_reg_v1_ucd_xxx.secret_xxx",
	Device:            device,
})
```

You can also register with separate credential fields:

```go
_, err := client.Devices.Register(ctx, umbra.DeviceRegistrationOptions{
	CredentialID:     "ucd_xxx",
	CredentialSecret: "credential-secret",
	Device:           device,
})
```

## Backup Upload

Backup APIs under `/client/backup/*` are device-signature protected. Once
`DeviceStore` has credentials, the SDK signs these requests automatically.

```go
result, err := client.Backup.UploadFile(
	ctx,
	umbra.GameBackup("mc", "2026-05-10T20-00-00"),
	"world.zip",
	umbra.UploadOptions{
		ComputeHash:     true,
		NegotiateByHash: true,
		Progress: func(done, total uint64) {},
	},
)
_ = result
```

`UploadFile` performs:

1. optional SHA-256 calculation
2. optional negotiate-by-hash
3. signed Umbra presign request
4. object storage PUT
5. signed Umbra confirm request

## Structured Sync

Structured JSON data uses the independent, device-signed sync client. The SDK
serializes the protocol and returns conflicts as normal result data; the
application remains responsible for its local database transaction and merge
policy.

```go
key := umbra.SyncRecordKey{
	Namespace: "lunabox.library",
	Collection: "games",
	RecordID: "game-1",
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
```

Read pending mutations from the local outbox and place multiple items in
`Mutations` for one `Exchange` call instead of calling the SDK once per record.
One request accepts at most 500 mutations and 4 MiB of JSON. The Go SDK does not
split oversized input automatically, so a client-side target of about 3.5 MiB
leaves room for the request envelope.

Persist `result.NextCursor` only after applying `result.Changes` in a successful
local transaction together with mutation outcomes. Reuse the original mutation
ID when retrying. For an initial upload into an empty space, create mutations use
base version `0`; if the remote space may contain data, call
`client.Sync.Snapshot` before uploading. While `result.HasMore` is true, continue
pulling with an empty `Mutations` slice. The legacy object-backup `sync` category
has been removed; object backups support only `db`, `full`, `game`, and `asset`.

## Device Secret Rotation

```go
rotated, err := client.Devices.RotateSecret(ctx, "")
```

Passing an empty device ID uses the locally stored device. On success, the SDK
stores the new `device_secret` in `DeviceStore`.

## Same-Origin Defaults

Given:

```text
BaseURL = https://umbra.example.com
```

The SDK derives:

```text
APIBaseURL            = https://umbra.example.com/api/v1
AuthorizationEndpoint = https://umbra.example.com/oauth2/auth
TokenEndpoint         = https://umbra.example.com/oauth2/token
RevocationEndpoint    = https://umbra.example.com/oauth2/revoke
```

Advanced deployments can override any endpoint in `Config`.

## Notes

- `FileTokenStore` and `FileDeviceStore` are for development and examples. Production desktop apps should use OS keychain storage.
- `registration_token` and `device_secret` are sensitive. Do not store them in ordinary user-editable config.
- Loopback redirects should use `127.0.0.1`, not `localhost`, when using random ports.
- Public releases are fetched from `github.com/Umbrae-Labs/umbra-sdk/umbra-go`.

## Plugin market

`client.Market` exposes anonymous `Categories` and `Search` queries.
`Author`, `Markets`, `Plugins`, `Plugin`, `Claim` and `Withdraw` use a platform
OAuth session. The desktop tenant session is scoped to its tenant services.

`Upload` takes an `UploadPluginInput` with the market key, numeric plugin ID,
version, ZIP bytes and optional changelog. A nonempty `PublishToken` selects
upload-only authentication. The SDK rejects redirects and verifies the receipt
against the submitted bytes. See the [CLI](../umbra-cli/README.md) for project
binding and preflight checks.

## Public market client

Use one anonymous client per tenant. Existing author operations on
`client.Market` remain separate.

```go
func browse(ctx context.Context) error {
    market, err := umbra.NewMarketClient(umbra.MarketConfig{
        BaseURL: "https://api.umbrae.cc", CDNURL: "https://cdn.umbrae.cc",
        Market: "lunabox",
    })
    if err != nil { return err }
    page, err := market.ListPlugins(ctx, umbra.MarketQuery{
        Category: "metadata", Sort: "updated", Page: 1, PageSize: 20,
    })
    if err != nil { return err }
    for _, p := range page.Items { fmt.Println(p.ID, p.Name) }
    return nil
}
```

Use `market.ResolveVersion(ctx, id, umbra.MarketHost{APIVersion: 1, Version: "2.1.0"})`
for the selected plugin. A nil result without an error means no compatible
release. Display any `selected.Warning` before calling
`market.DownloadVerified(ctx, *selected)`. After installation call
`market.RecordInstall(ctx, id, selected.Version.Version, installationID)`.

`market.CheckUpdates(ctx, installed, host)` accepts a `map[string]string`.
For local ZIPs, use `market.FetchRevocations(ctx)` and
`revocations.Match(id, version)`. Keep the last valid list when offline.
