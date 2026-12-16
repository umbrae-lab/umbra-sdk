// Run only in an OIDC-enabled publish job. All inputs are pre-built tarballs.
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { setTimeout as delay } from 'node:timers/promises'
import { resolve } from 'node:path'
import { pathToFileURL } from 'node:url'
import { releaseTag } from './prepare-release.mjs'

const registry = 'https://registry.npmjs.org'
const cli = '@umbrae-lab/cli'
const sdk = '@umbrae-lab/sdk'

export function releasePlan(files, tag) {
  const entries = files.map(file => {
    const pkg = JSON.parse(execFileSync('tar', ['-xOzf', file, 'package/package.json']))
    const integrity = 'sha512-' + createHash('sha512').update(readFileSync(file)).digest('base64')
    return { ...pkg, file, integrity }
  })
  const main = entries.find(p => p.name === cli || p.name === sdk)
  if (!main || tag !== (main.name === cli ? 'cli-v' : 'v') + main.version) {
    throw new Error('Unexpected release tag or main package')
  }
  const deps = main.name === cli ? main.optionalDependencies : {}
  const byName = new Map(entries.map(p => [p.name, p]))
  if (entries.length !== (main.name === cli ? 7 : 1) || Object.keys(deps).length !== entries.length - 1) {
    throw new Error('Incomplete npm release')
  }
  const platforms = Object.entries(deps).map(([name, version]) => {
    const p = byName.get(name)
    if (!p || name !== cli + '-' + p.os?.[0] + '-' + p.cpu?.[0] ||
        p.version !== main.version || version !== main.version) {
      throw new Error('Unexpected platform package ' + name)
    }
    return p
  })
  return [...platforms, main]
}

async function lookup(pkg) {
  const url = registry + '/' + pkg.name.replace('/', '%2f')
  const response = await fetch(url, { signal: AbortSignal.timeout(20000) })
  if (response.status === 404) throw new Error('Register ' + pkg.name + ' and configure npm trusted publishing first')
  if (!response.ok) throw new Error('npm registry returned HTTP ' + response.status + ' for ' + pkg.name)
  return (await response.json()).versions[pkg.version]
}

function matches(pkg, remote) {
  if (!remote) return false
  if (remote.dist?.integrity !== pkg.integrity) {
    throw new Error(pkg.name + '@' + pkg.version + ' exists with different contents. Check the tag and build inputs.')
  }
  return true
}

function publish(pkg) {
  execFileSync('npm', ['publish', pkg.file, '--access=public', '--ignore-scripts', '--registry=' + registry], { stdio: 'inherit' })
}

export async function publishAll(plan, get = lookup, send = publish) {
  // Check every package before the first write. A rerun may reuse identical tarballs.
  const published = await Promise.all(plan.map(async pkg => matches(pkg, await get(pkg))))
  for (const [i, pkg] of plan.entries()) {
    if (published[i]) {
      console.log('Verified existing', pkg.name, pkg.version)
      continue
    }
    await send(pkg)
    for (let attempt = 0; ; attempt++) {
      if (matches(pkg, await get(pkg))) break
      if (attempt >= 12) throw new Error('Waiting for npm registry visibility timed out for ' + pkg.name)
      await delay(5000)
    }
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  if (!process.env.ACTIONS_ID_TOKEN_REQUEST_URL || !process.env.ACTIONS_ID_TOKEN_REQUEST_TOKEN ||
      process.env.GITHUB_EVENT_NAME !== 'workflow_dispatch' || process.env.GITHUB_REF_TYPE !== 'branch') {
    throw new Error('Publishing requires a manual GitHub Actions run on a branch with OIDC')
  }
  const tag = releaseTag(process.argv[2], process.env.RELEASE_VERSION)
  const plan = releasePlan(process.argv.slice(3).map(file => resolve(file)), tag)
  await publishAll(plan)
}
