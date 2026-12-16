// Only change the runner's checkout. Tags point to the selected source commit.
import { readFileSync, writeFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { pathToFileURL } from 'node:url'

export function releaseTag(product, version) {
  const numbers = typeof version === 'string' ? version.split('.') : []
  if (numbers.length !== 3 || !numbers.every(n => /^(0|[1-9][0-9]*)$/.test(n) && Number.isSafeInteger(Number(n)))) {
    throw new Error('Enter a version in X.Y.Z format, e.g. 0.1.0')
  }
  if (product === 'cli') return 'cli-v' + version
  if (product === 'sdk') return 'v' + version
  throw new Error('Unknown release type')
}

export function prepare(root, product, version) {
  const tag = releaseTag(product, version)
  const file = join(root, product === 'cli' ? 'umbra-cli/npm/package.json' : 'umbra-typescript/package.json')
  const pkg = JSON.parse(readFileSync(file, 'utf8'))
  if (pkg.name !== '@umbrae-lab/' + product) throw new Error('Unexpected package name: ' + pkg.name)

  if (product === 'sdk') {
    // Update only the root crate in the lockfile, preserving dependency pins.
    for (const [filename, prefix] of [['Cargo.toml', '[package]'], ['Cargo.lock', '[[package]]']]) {
      const path = join(root, 'umbra-rust', filename)
      const text = readFileSync(path, 'utf8')
      const marker = prefix + '\nname = "umbra-sdk"\nversion = "'
      const index = text.indexOf(marker)
      if (index === -1 || index !== text.lastIndexOf(marker)) {
        throw new Error('Expected one umbra-sdk package in ' + filename)
      }
      const start = index + marker.length
      const end = text.indexOf('"', start)
      if (end < start) throw new Error('Invalid version in ' + filename)
      writeFileSync(path, text.slice(0, start) + version + text.slice(end))
    }
  }
  pkg.version = version
  writeFileSync(file, JSON.stringify(pkg, null, 2) + '\n')
  return tag
}

if (process.argv[1] && import.meta.url === pathToFileURL(resolve(process.argv[1])).href) {
  if (process.env.GITHUB_REF_TYPE !== 'branch' || process.env.GITHUB_EVENT_NAME !== 'workflow_dispatch') {
    throw new Error('Select a branch in Run workflow')
  }
  console.log('Preparing', prepare(process.cwd(), process.argv[2], process.env.RELEASE_VERSION))
}
