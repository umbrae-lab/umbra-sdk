// Exercise npm's real platform filtering against only the tarballs in dist/npm.
import assert from 'node:assert/strict'
import { execFile, execFileSync } from 'node:child_process'
import { createReadStream, existsSync, mkdirSync, mkdtempSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { createServer } from 'node:http'
import { tmpdir } from 'node:os'
import { basename, join } from 'node:path'
import { promisify } from 'node:util'
import { publishAll, releasePlan } from '../../.github/scripts/publish-npm.mjs'
import { digest, dist, name, packages, tag, tarball, targets, version } from './release.mjs'

const run = promisify(execFile)
const temp = mkdtempSync(join(tmpdir(), 'umbra-cli-test-'))
const spec = name + '@' + version
const scopeName = name.split('/')[0]
const metadata = new Map()
const server = createServer((req, res) => {
  const key = decodeURIComponent(req.url.slice(1))
  if (metadata.has(key)) {
    res.setHeader('Content-Type', 'application/json')
    res.end(JSON.stringify(metadata.get(key)))
  } else if (key.startsWith('file/') && metadata.has(key.slice(5))) {
    createReadStream(tarball(key.slice(5))).pipe(res)
  } else {
    res.writeHead(404).end()
  }
})

async function testPublishing() {
  const files = packages.map(tarball).reverse()
  const plan = releasePlan(files, tag)
  assert.deepEqual(plan.map(p => p.name), packages)
  assert.throws(() => releasePlan(files, 'cli-v99.99.99-invalid'))
  assert.throws(() => releasePlan(files.slice(0, -1), tag))

  // Simulate a partially completed release using only local tarball digests.
  const existing = new Map()
  const get = p => existing.get(p.name)
  const send = p => {
    assert.ok(!existing.has(p.name))
    existing.set(p.name, { dist: { integrity: p.integrity } })
  }
  existing.set(name, { dist: { integrity: 'mismatch' } })
  await assert.rejects(publishAll(plan, get, send), /different contents/)
  assert.equal(existing.size, 1)
  existing.clear()
  send(plan[0])
  await publishAll(plan, get, send)
  assert.deepEqual([...existing.keys()], packages)
}

async function test() {
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
  const registry = 'http://127.0.0.1:' + server.address().port + '/'
  const config = join(temp, 'npmrc')
  writeFileSync(config, 'registry=' + registry + '\n' + scopeName + ':registry=' + registry + '\n')
  const env = {
    ...process.env, npm_config_userconfig: config, npm_config_cache: join(temp, 'cache'),
    npm_config_audit: 'false', npm_config_ignore_scripts: 'true', npm_config_fetch_retries: '0',
  }
  for (const pkg of packages) {
    const file = tarball(pkg)
    const info = JSON.parse(execFileSync('tar', ['-xOzf', file, 'package/package.json']))
    assert.equal(info.name, pkg)
    assert.equal(info.version, version)
    assert.ok(!info.private && !info.scripts)
    info.dist = { tarball: registry + 'file/' + encodeURIComponent(pkg), integrity: 'sha512-' + digest(file, 'sha512', 'base64') }
    metadata.set(pkg, { name: pkg, 'dist-tags': { latest: version }, versions: { [version]: info } })
  }
  const assets = join(dist, 'release')
  for (const target of targets) {
    const { os, cpu, goos, goarch, packageName, binary } = target
    const cwd = join(temp, os + '-' + cpu)
    mkdirSync(cwd)
    writeFileSync(join(cwd, 'package.json'), '{}')
    await run('npm', ['install', '--include=optional', '--os=' + os, '--cpu=' + cpu, spec], { cwd, env })
    const scope = join(cwd, 'node_modules', scopeName)
    assert.deepEqual(readdirSync(scope).sort(), [basename(name), basename(packageName)])
    const installed = join(cwd, 'node_modules', packageName, 'bin', binary)
    const asset = 'umbra-cli-' + version + '-' + goos + '-' + goarch + (os === 'win32' ? '.zip' : '.tar.gz')
    const file = join(assets, asset)
    if (os === 'win32') await run('unzip', ['-q', file], { cwd })
    else await run('tar', ['-xzf', file], { cwd })
    assert.equal(digest(installed, 'sha256', 'hex'), digest(join(cwd, binary), 'sha256', 'hex'))
    if (os === process.platform && cpu === process.arch) {
      const command = join(cwd, 'node_modules/.bin/umbra')
      const { stdout } = await run(command, ['--version', '--json'], { cwd, env })
      assert.deepEqual(JSON.parse(stdout), { success: true, data: { version } })
      await assert.rejects(run(command, ['unsupported', '--json'], { cwd, env }),
        err => err.code === 1 && JSON.parse(err.stdout).success === false)
    }
    console.log('Verified', packageName)
  }

  const cwd = join(temp, 'standalone')
  mkdirSync(cwd)
  const prefix = join(temp, 'global')
  await run('npm', ['install', '--global', '--prefix', prefix, spec], { cwd, env })
  assert.equal((await run(join(prefix, 'bin/umbra'), ['--version'], { cwd, env })).stdout.trim(), version)
  assert.equal((await run('npx', ['--yes', spec, '--version'], { cwd, env })).stdout.trim(), version)
  writeFileSync(join(cwd, 'package.json'), '{}')
  await run('npm', ['install', '--omit=optional', spec], { cwd, env })
  const launcher = join(cwd, 'node_modules/.bin/umbra')
  assert.ok(existsSync(launcher))
  await assert.rejects(run(launcher, ['--version', '--json'], { cwd, env }),
    err => err.code === 1 && JSON.parse(err.stdout).error.code === 'cli_launch_failed')
  console.log('Verified global installation, npx and missing-platform errors')
}

try {
  await testPublishing()
  await test()
} finally {
  server.close()
  rmSync(temp, { recursive: true, force: true })
}
