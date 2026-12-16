// Run only in an OIDC-enabled publish job. All inputs are pre-built tarballs.
import { execFileSync, spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { setTimeout as delay } from 'node:timers/promises'
import { resolve } from 'node:path'
import { pathToFileURL } from 'node:url'
import { releaseTag } from './prepare-release.mjs'

const registry = 'https://registry.npmjs.org'
const cli = '@umbrae-lab/cli'
const sdk = '@umbrae-lab/sdk'
const visibilityTimeout = 15 * 60_000
const pollInterval = 15_000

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

async function lookup(pkg, waiting = false) {
  const url = registry + '/' + pkg.name.replace('/', '%2f')
  let response
  try {
    response = await fetch(url, { cache: 'no-store', signal: AbortSignal.timeout(20000) })
    if (response.ok) return (await response.json()).versions[pkg.version]
  } catch (error) {
    if (!waiting || !['TimeoutError', 'TypeError'].includes(error.name)) throw error
    console.warn('Retrying npm lookup for', pkg.name, error.message)
    return
  }
  if (waiting && ([404, 408, 429].includes(response.status) || response.status >= 500)) {
    console.warn('Retrying npm lookup for', pkg.name, 'HTTP', response.status)
    return
  }
  if (response.status === 404) throw new Error('Register ' + pkg.name + ' and configure npm trusted publishing first')
  throw new Error('npm registry returned HTTP ' + response.status + ' for ' + pkg.name)
}

function matches(pkg, remote) {
  if (!remote) return false
  if (remote.dist?.integrity !== pkg.integrity) {
    throw new Error(pkg.name + '@' + pkg.version + ' exists with different contents. Check the tag and build inputs.')
  }
  return true
}

function publish(pkg) {
  const args = ['publish', pkg.file, '--access=public', '--ignore-scripts', '--registry=' + registry]
  const result = spawnSync('npm', args, { encoding: 'utf8' })
  if (result.stderr) process.stderr.write(result.stderr)
  if (result.stdout) process.stdout.write(result.stdout)
  if (result.error) throw result.error
  if (result.status !== 0) {
    throw Object.assign(new Error('npm publish failed for ' + pkg.name), { stderr: result.stderr })
  }
}

async function publishBatch(batch, get, send, sleep) {
  if (!batch.length) return
  for (const pkg of batch) {
    try {
      await send(pkg)
    } catch (error) {
      // A previous run may have submitted this version before it became public.
      if (!/^npm (?:error|ERR!) code (?:E409|EPUBLISHCONFLICT)\b/m.test(error.stderr)) throw error
      console.warn('npm reported a conflict, checking the public digest for', pkg.name, pkg.version)
    }
  }

  const deadline = Date.now() + visibilityTimeout
  const pending = new Set(batch)
  while (pending.size) {
    await Promise.all([...pending].map(async pkg => {
      if (matches(pkg, await get(pkg, true))) {
        console.log('Verified', pkg.name, pkg.version)
        pending.delete(pkg)
      }
    }))
    if (!pending.size) return
    const names = [...pending].map(pkg => pkg.name + '@' + pkg.version).join(', ')
    const remaining = deadline - Date.now()
    if (remaining <= 0) {
      throw new Error('npm visibility timed out after 15 minutes for ' + names +
        '. Check npm processing or staged versions before rerunning failed jobs.')
    }
    console.log('Waiting for npm (' + Math.ceil(remaining / 1000) + 's remaining):', names)
    await sleep(Math.min(pollInterval, remaining))
  }
}

export async function publishAll(plan, get = lookup, send = publish, sleep = delay) {
  // Check every package before the first write. A rerun may reuse identical tarballs.
  const published = await Promise.all(plan.map(async pkg => matches(pkg, await get(pkg))))
  for (const [i, pkg] of plan.entries()) {
    if (published[i]) console.log('Verified existing', pkg.name, pkg.version)
  }
  // Submit all platforms before polling. The launcher must wait for every digest.
  const platforms = plan.slice(0, -1).filter((pkg, i) => !published[i])
  await publishBatch(platforms, get, send, sleep)
  if (!published.at(-1)) await publishBatch(plan.slice(-1), get, send, sleep)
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
