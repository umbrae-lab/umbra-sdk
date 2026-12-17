# Umbra CLI

Publish plugin ZIPs to Umbra from a terminal, an agent or CI. Each project binds to one market through `umbra.json`.

## Install a release

```sh
npm install --global @umbrae-lab/cli
umbra --version
```

The npm launcher requires Node.js 18 or newer and optional dependencies. Standalone binaries for macOS, Linux and Windows are available under `cli-vX.Y.Z` tags in [GitHub Releases](https://github.com/umbrae-lab/umbra-sdk/releases).

## Agent skill

Give your coding agent the [setup prompt](https://github.com/umbrae-lab/umbra-sdk/blob/main/docs/cli.md#让编程助手配置环境) to configure development and publishing tools. The agent can install the publishing skill once per user with [Vercel Skills](https://github.com/vercel-labs/skills). The following example targets Codex and requires Node.js 22.20.0 or later for the installer.

```sh
npx --yes skills@latest add umbrae-lab/umbra-sdk --skill umbra-cli -g -a codex -y
npx --yes skills@latest list -g -a codex
```

## Check a plugin

Run these commands in the plugin directory with your own market, plugin key and ZIP filename.

```sh
umbra login
umbra plugin link --market lunabox --plugin example
umbra plugin publish dist/example-1.0.0.zip --dry-run --json
```

Declare supported OS and CPU pairs in `plugin.json` with `"platforms": ["darwin-arm64"]` for Apple Silicon Macs, for example. Omit the field for universal releases. Both `validate` and `publish` check these values independently of the build machine.

See the [CLI guide](https://github.com/umbrae-lab/umbra-sdk/blob/main/docs/cli.md) for project configuration, release checks, publishing and CI credentials.
