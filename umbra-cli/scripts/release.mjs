import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

export const root = fileURLToPath(new URL('../', import.meta.url))
export const dist = join(root, 'dist')
export const manifest = JSON.parse(readFileSync(join(root, 'npm/package.json'), 'utf8'))
export const { name, version } = manifest
export const tag = 'cli-v' + version
if (!/^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/.test(version)) {
  throw new Error('CLI version must be a stable X.Y.Z release')
}

export const targets = ['darwin', 'linux', 'win32'].flatMap(os =>
  ['x64', 'arm64'].map(cpu => ({
    os, cpu,
    goos: os === 'win32' ? 'windows' : os,
    goarch: cpu === 'x64' ? 'amd64' : cpu,
    packageName: name + '-' + os + '-' + cpu,
    binary: os === 'win32' ? 'umbra.exe' : 'umbra',
  })),
)

// Publish the launcher last so every optional package exists when users install it.
export const packages = [...targets.map(t => t.packageName), name]
export const tarball = pkg => join(dist, 'npm', pkg.slice(1).replace('/', '-') + '-' + version + '.tgz')
export const digest = (file, algorithm, encoding) =>
  createHash(algorithm).update(readFileSync(file)).digest(encoding)
