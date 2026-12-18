import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'
import { MarketClient, compareMarketVersions } from '../src'
import type { MarketIndex, MarketRevocations, PublicPlugin, PublicCollection, CollectionPluginItem } from '../src'

const raw = readFileSync(new URL('../../testdata/market.json', import.meta.url), 'utf8')
const host = { apiVersion: 1, version: '2.1.5-beta' }

function setup() {
  const data = JSON.parse(raw.replaceAll('CDN_ROOT', 'https://cdn.test')) as {
    plugin: PublicPlugin
    member: CollectionPluginItem
    collection: PublicCollection
    index: MarketIndex
    revocations: MarketRevocations
    payload: string
  }
  const api = 'https://api.test/api/v1/market/lunabox'
  let revCalls = 0
  const fetch: typeof globalThis.fetch = async (input, options) => {
    expect(options?.credentials).toBe('omit')
    expect(options?.redirect).toBe('error')
    const headers = new Headers(options?.headers)
    expect(headers.has('Authorization')).toBe(false)
    const send = (data: unknown) => Response.json({ code: 0, msg: 'ok', data })
    const page = (item: unknown) => send({ items: [item], total: 1, page: 1, page_size: 20 })
    const url = new URL(String(input))
    if (url.origin === 'https://api.test') {
      expect(headers.get('X-Umbra-Client-Id')).toBe('lunabox-desktop')
      expect(headers.get('X-Umbra-Client-Version')).toBe('2.1.0')
      expect(headers.get('X-Umbra-SDK')).toBe('umbra-typescript')
      expect(headers.get('X-Umbra-SDK-Version')).toBeTruthy()
    } else {
      expect([...headers.keys()].some(key => key.startsWith('x-umbra-'))).toBe(false)
    }
    switch (url.origin + url.pathname) {
      case api + '/categories': return page({ key: 'metadata', enabled: true, label: 'Metadata', icon: '' })
      case api + '/banners': return page({ image_url: 'image', link_url: '/starter' })
      case api + '/plugins':
        expect(Object.fromEntries(url.searchParams)).toEqual({ q: 'a+b', page: '2', page_size: '7', category: 'metadata', sort: 'updated' })
        return page(data.plugin)
      case api + '/plugins/example':
        return send({ ...data.plugin, versions: [...data.index.plugins[0]!.versions,
          { version: '0.9.0', api_version: 1, engines: {}, changelog: 'notes' }] })
      case api + '/collections': return page(data.collection)
      case api + '/collections/starter': return send({ ...data.collection, plugins: [data.member] })
      case api + '/plugins/example/installs':
        expect(options?.method).toBe('POST')
        expect(JSON.parse(String(options?.body))).toEqual({ installation_id: 'installation', version: '1.0.0' })
        return send({ counted: false })
      case api + '/collections/starter/download':
        expect(url.searchParams.get('platform')).toBe('windows-amd64')
        return new Response(data.payload)
      case 'https://cdn.test/example.zip': return new Response(data.payload)
      case 'https://cdn.test/market/lunabox/v1/index.json': return Response.json(data.index)
      case 'https://cdn.test/market/lunabox/v1/revocations.json':
        if (revCalls++ === 0) return Response.json(data.revocations, { headers: { ETag: '"r8"' } })
        expect(headers.get('if-none-match')).toBe('"r8"')
        return new Response(null, { status: 304 })
      default: throw new Error('unexpected URL ' + input)
    }
  }
  const market = new MarketClient({ clientId: 'lunabox-desktop', clientVersion: '2.1.0', market: 'lunabox', baseUrl: 'https://api.test', cdnUrl: 'https://cdn.test', fetch })
  return { market, data }
}

describe('public marketplace', () => {
  it('requires a valid public client ID', () => {
    for (const clientId of ['', 'bad id', 'a'.repeat(129)]) {
      expect(() => new MarketClient({ clientId, market: 'lunabox', baseUrl: 'https://api.test' })).toThrow('client ID')
    }
  })

  it('browses anonymous routes and reports successful installations', async () => {
    const { market } = setup()
    expect((await market.categories())[0]?.key).toBe('metadata')
    expect((await market.banners())[0]?.link_url).toBe('/starter')
    const page = await market.listPlugins({ q: 'a+b', category: 'metadata', sort: 'updated', page: 2, pageSize: 7 })
    expect(page.items[0]?.installs).toBe(7)
    expect((await market.getPlugin('example')).versions.at(-1)?.changelog).toBe('notes')
    expect((await market.listCollections()).items[0]?.plugin_count).toBe(1)
    expect((await market.getCollection('starter')).plugins[0]?.available).toBe(true)
    expect(await market.downloadCollection('starter', 'windows-amd64')).toHaveLength(8)
    expect(await market.recordInstall('example', '1.0.0', 'installation')).toBe(false)
  })

  it('filters releases, updates and verified downloads by platform', async () => {
    const { market, data } = setup()
    for (const v of data.index.plugins[0]!.versions) v.platforms = ['darwin-arm64']
    const win = { ...host, platform: 'windows-amd64' as const }
    expect((await market.resolveVersion('example', win))?.version.version).toBe('0.9.0')
    expect((await market.checkUpdates({ example: '1.0.0' }, win)).example?.update).toBeNull()
    const mac = (await market.resolveVersion('example', { ...host, platform: 'darwin-arm64' }))!
    expect(mac.version.version).toBe('1.10.0-rc.10')
    await expect(market.downloadVerified({ ...mac, platform: 'linux-arm64' })).rejects.toThrow('platform')
    expect(await market.downloadVerified(mac)).toHaveLength(8)
  })

  it('selects compatible updates, checks revocations and verifies bytes', async () => {
    const { market } = setup()
    const selected = (await market.resolveVersion('example', host))!
    expect(selected.version.version).toBe('1.10.0-rc.10')
    expect(selected.warning?.action).toBe('warn')
    expect(await market.downloadVerified(selected)).toHaveLength(8)
    const updates = await market.checkUpdates({ example: '1.9.9', local: '1.0.0' }, host)
    expect(updates.example?.update).toEqual(selected)
    expect(updates.local?.revocation?.action).toBe('disable')
    for (const change of [{ sha256: '0'.repeat(64) }, { size: 7 }, { version: '1.10.0' }, { url: 'https://cdn.test.invalid/x' }]) {
      await expect(market.downloadVerified({ ...selected, version: { ...selected.version, ...change } })).rejects.toThrow()
    }
    expect(compareMarketVersions('1.0.0', 'v1.0.0+build')).toBe(0)
    expect(compareMarketVersions('1.0.0-01', '1.0.0')).toBeNull()
  })

  it('uses the complete history when 20 indexed releases are incompatible', async () => {
    const { market, data } = setup()
    const plugin = data.index.plugins[0]!
    plugin.versions = Array.from({ length: 20 }, (_, n) => ({ ...plugin.versions[0]!, api_version: 2, version: '3.0.' + n }))
    expect((await market.checkUpdates({ example: '0.1.0' }, host)).example?.update?.version.version).toBe('0.9.0')
  })

  it('rejects conflicting metadata and invalid identifiers', async () => {
    const { market, data } = setup()
    await expect(market.getPlugin('../author')).rejects.toThrow('key')
    data.index.tenant = 'other'
    await expect(market.fetchIndex()).rejects.toThrow('index')
    data.index.tenant = 'lunabox'
    data.index.revision++
    await expect(market.checkUpdates({}, host)).rejects.toThrow('revisions')
  })
})
