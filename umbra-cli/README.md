# Umbra CLI

Umbra CLI manages one platform account and publishes existing ZIPs to Umbra.
Each plugin directory binds to one market. The CLI never executes plugin code.

## Install a release

Use Node.js 18 or newer with the npm launcher. After publication, install it
globally or run it once with npx.

```sh
npm install --global @umbrae-labs/umbra-cli
umbra --version
npx --yes @umbrae-labs/umbra-cli --help
```

For repeatable agent and CI runs, pin a version in the project and commit the
lockfile. Use the local executable with `npm exec`.

```sh
npm install --save-dev --save-exact @umbrae-labs/umbra-cli
npm exec -- umbra plugin validate dist/example-1.0.0.zip --json
```

The launcher runs the matching native binary. Keep optional dependencies
enabled. If the platform package is missing, reinstall with
`npm install --include=optional`. Installation uses no postinstall scripts.

For a standalone executable, find a `cli-vX.Y.Z` tag in
[GitHub Releases](https://github.com/Umbrae-Labs/umbra-sdk/releases).
Choose your OS and architecture, compare the archive's SHA-256 with
`SHA256SUMS`, and extract `umbra` or `umbra.exe` to a directory on PATH.
The standalone executable runs without Node.js or Go.

| OS | npm platform | Release archive prefix |
| --- | --- | --- |
| macOS | darwin-x64, darwin-arm64 | umbra-cli-VERSION-darwin |
| Linux | linux-x64, linux-arm64 | umbra-cli-VERSION-linux |
| Windows | win32-x64, win32-arm64 | umbra-cli-VERSION-windows |

Archive names use `amd64` for x64 and `arm64` for ARM64.

## Install from a checkout

From the SDK repository root, use Go 1.25.7 or newer.

```sh
cd umbra-cli
GOWORK=off go install ./cmd/umbra
```

The module uses the adjacent `../umbra-go` checkout. Add the Go binary directory
to PATH. To build locally, use `GOWORK=off go build -o umbra ./cmd/umbra`.
In PowerShell set `$env:GOWORK = "off"` before running Go in a nested checkout.

## Login and bind a project

```sh
umbra login
umbra whoami
umbra market list
umbra market categories --market lunabox
umbra market search --market lunabox metadata
umbra plugin list
```

Login uses the system browser, OAuth authorization code with PKCE, and the
`umbra-cli` client. The callback listens on `127.0.0.1:43827` during login.
The OS credential store holds one session bound to both server origins.
Use macOS Keychain, Windows Credential Manager or Linux Secret Service.
Run `umbra logout` to revoke tokens and clear the local session.

To register a **new** plugin, choose an open market and one to three category
keys from that market. A successful claim can list the plugin immediately.

```sh
umbra plugin claim --market lunabox --plugin example --categories metadata --reason "Metadata importer"
```

For a registered plugin, run this command in its project directory.

```sh
umbra plugin link --market lunabox --plugin example
```

The CLI matches the exact market and key in the author's plugin list and saves
the server's numeric ID in `./umbra.json`. Commit this file with the plugin.

```json
{
  "market": "lunabox",
  "pluginKey": "example",
  "pluginId": 42
}
```

Commands read only the current directory. Each plugin in a monorepo gets its
own file. Changing the binding requires `plugin link --relink`. There is no
default market or publication override. Keep credentials outside the project.

## Check and publish

```sh
umbra plugin info --json
umbra plugin validate dist/example-1.0.0.zip --json
umbra plugin publish dist/example-1.0.0.zip --dry-run --json
```

Validation checks ZIP layout, sizes, manifest ID, version, API version, name,
entry point and icon. An OAuth dry run also compares the server's market, key
and ID, checks plugin status and compares the new version against all retained
versions including rejected and hidden versions. The preview includes SHA-256.

After authorizing publication, upload the same ZIP.

```sh
umbra plugin publish dist/example-1.0.0.zip --changelog "First release" --json
umbra plugin status --json
umbra plugin versions --json
```

Uploads return `pending` for review or `published` for immediate publication.
Plugin listing and version approval are separate. The CLI verifies the returned
plugin ID, version, status and SHA-256. After a timeout or receipt mismatch,
check the author portal or `plugin versions` before retrying.
`umbra plugin withdraw 1.0.0` removes a pending version and its package.

## Agents and CI

Use `--json --non-interactive` for automation. Commands return one JSON object
on stdout with `success` and either `data` or `error`. Exit status 0 indicates
success and 1 indicates failure. Errors include a code and message, plus HTTP
status and Umbra API code when available. Login requires an interactive browser.

For upload-only jobs, inject a per-plugin `UMBRA_PUBLISH_TOKEN` through the CI
secret store. When set, publication always uses it, even if an OAuth session
exists. A token dry run is local only (`checks: "local"`). With OAuth the dry
run reports `checks: "local_and_author"`. The server checks token scope, market,
manifest ID and version during upload. Other author operations require OAuth.

Deploy the matching Umbra Core version first. Older servers may ignore the
multipart `market` field. Use a token scoped to one plugin, particularly when
two markets share the same plugin key.

## Self-hosting

The default API origin is `https://api.umbrae.cc` and the issuer is
`https://accounts.umbrae.cc`. Override these in `~/.config/umbra/config.json`
or `$XDG_CONFIG_HOME/umbra/config.json` if XDG_CONFIG_HOME is absolute.

```json
{
  "endpoint": "https://api.example.org",
  "issuer": "https://accounts.example.org"
}
```

Use HTTPS origins without URL prefixes. Loopback development servers also
accept HTTP. For custom endpoints the issuer defaults to the endpoint.
