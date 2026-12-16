import assert from 'node:assert/strict'
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import test from 'node:test'
import { prepare, releaseTag } from './prepare-release.mjs'

test('release versions must be three decimal components without a tag prefix', () => {
  for (const v of [undefined, '', 'v1.2.3', 'cli-v1.2.3', '1.2', '1.02.3', '1.2.3-rc', '1.2.3\n', '1.2.3; echo hi']) {
    assert.throws(() => releaseTag('cli', v))
  }
  assert.throws(() => releaseTag('other', '1.2.3'))
})

test('manual versions update only the selected packages and preserve pinned dependencies', t => {
  const root = mkdtempSync(join(tmpdir(), 'umbra-release-'))
  t.after(() => rmSync(root, { recursive: true, force: true }))
  const cli = 'umbra-cli/npm/package.json'
  const sdk = 'umbra-typescript/package.json'
  const cargo = 'umbra-rust/Cargo.toml'
  const lock = 'umbra-rust/Cargo.lock'
  const read = file => readFileSync(join(root, file), 'utf8')
  for (const file of [cli, sdk, cargo, lock]) {
    mkdirSync(dirname(join(root, file)), { recursive: true })
    copyFileSync(new URL('../../' + file, import.meta.url), join(root, file))
  }
  const original = read(lock)
  const ts = read(sdk)
  assert.equal(prepare(root, 'cli', '1.2.3'), 'cli-v1.2.3')
  assert.equal(read(sdk), ts)
  assert.equal(read(lock), original)
  assert.equal(prepare(root, 'sdk', '3.2.1'), 'v3.2.1')
  assert.equal(JSON.parse(read(cli)).version, '1.2.3')
  assert.equal(JSON.parse(read(sdk)).version, '3.2.1')
  assert.match(read(cargo), /name = "umbra-sdk"\nversion = "3\.2\.1"/)
  assert.equal(read(lock), original.replace(/name = "umbra-sdk"\nversion = "[^"]+"/, 'name = "umbra-sdk"\nversion = "3.2.1"'))
})
