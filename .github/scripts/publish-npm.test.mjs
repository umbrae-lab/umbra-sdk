import assert from 'node:assert/strict'
import test from 'node:test'
import { publishAll } from './publish-npm.mjs'

const pkg = name => ({ name: '@umbrae-lab/' + name, version: '0.1.0', integrity: 'sha512-' + name })
const remote = p => ({ dist: { integrity: p.integrity } })
const sdk = pkg('sdk')
const cli = pkg('cli')
const platforms = ['darwin', 'linux', 'win32'].flatMap(os =>
  ['x64', 'arm64'].map(cpu => pkg('cli-' + os + '-' + cpu)))
const conflict = () => Object.assign(new Error('npm publish failed'), {
  stderr: 'npm error code E409\nnpm error 409 Conflict - Cannot publish over previously staged version "0.1.0".',
})

function clock(t) {
  let elapsed = 0
  t.mock.method(Date, 'now', () => elapsed)
  t.mock.method(console, 'log', () => {})
  return ms => { elapsed += ms }
}

test('SDK waits through delayed publication and temporary registry failures without resending', async t => {
  const sleep = clock(t)
  let sent = 0
  t.mock.method(globalThis, 'fetch', async () => {
    if (sent && Date.now() === 0) throw new TypeError('fetch failed')
    if (Date.now() === 15_000) return new Response(null, { status: 429 })
    if (Date.now() === 30_000) return new Response(null, { status: 503 })
    return Response.json({ versions: Date.now() < 158_000 ? {} : { [sdk.version]: remote(sdk) } })
  })
  await publishAll([sdk], undefined, () => { sent++ }, sleep)
  assert.equal(sent, 1)
  assert.equal(Date.now(), 165_000)
})

test('CLI skips matching packages and waits for all platform digests including a staged conflict', async t => {
  const sleep = clock(t)
  const sent = []
  const get = (p, waiting) => {
    if (p === platforms[0]) return remote(p)
    if (!waiting) return
    if (p === cli) return Date.now() >= 1_000_000 ? remote(p) : undefined
    assert.deepEqual(sent, platforms.slice(1))
    if (p === platforms[1] && Date.now() < 308_000) return
    return remote(p)
  }
  await publishAll([...platforms, cli], get, p => {
    sent.push(p)
    if (p === platforms[1]) throw conflict()
    if (p === cli) assert.equal(Date.now(), 315_000)
  }, sleep)
  assert.deepEqual(sent, [...platforms.slice(1), cli])
})

test('a conflict with different contents blocks the launcher', async () => {
  const get = (p, waiting) => waiting ? remote(cli) : undefined
  const sent = []
  await assert.rejects(publishAll([platforms[0], cli], get, p => {
    sent.push(p)
    throw conflict()
  }), /different contents/)
  assert.deepEqual(sent, [platforms[0]])
})

test('timeout names only missing versions and leaves the launcher unpublished', async t => {
  const sleep = clock(t)
  const sent = []
  const get = (p, waiting) => waiting && p === platforms[0] ? remote(p) : undefined
  await assert.rejects(publishAll([...platforms.slice(0, 2), cli], get, p => sent.push(p), sleep),
    /timed out after 15 minutes for @umbrae-lab\/cli-darwin-arm64@0\.1\.0\./)
  assert.equal(Date.now(), 900_000)
  assert.deepEqual(sent, platforms.slice(0, 2))
})

test('unregistered names and authentication errors fail immediately', async t => {
  t.mock.method(globalThis, 'fetch', async () => new Response(null, { status: 404 }))
  await assert.rejects(publishAll([sdk], undefined, assert.fail), /Register/)
  const denied = Object.assign(new Error('denied'), { stderr: 'npm error code E403' })
  await assert.rejects(publishAll([sdk], () => undefined, () => { throw denied }, assert.fail), denied)
})
