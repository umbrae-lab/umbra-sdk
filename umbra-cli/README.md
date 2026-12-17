# Umbra CLI

Publish plugin ZIPs to Umbra from a terminal, an agent or CI. Each project binds to one market through `umbra.json`.

## Install a release

```sh
npm install --global @umbrae-lab/cli
umbra --version
```

The npm launcher requires Node.js 18 or newer and optional dependencies. Standalone binaries for macOS, Linux and Windows are available under `cli-vX.Y.Z` tags in [GitHub Releases](https://github.com/umbrae-lab/umbra-sdk/releases).

## Check a plugin

Run these commands in the plugin directory with your own market, plugin key and ZIP filename.

```sh
umbra login
umbra plugin link --market lunabox --plugin example
umbra plugin publish dist/example-1.0.0.zip --dry-run --json
```

Declare supported OS and CPU pairs in `plugin.json` with `"platforms": ["darwin-arm64"]` for Apple Silicon Macs, for example. Omit the field for universal releases. Both `validate` and `publish` check these values independently of the build machine.

See the [CLI guide](https://github.com/umbrae-lab/umbra-sdk/blob/main/docs/cli.md) for project configuration, release checks, publishing and CI credentials.
