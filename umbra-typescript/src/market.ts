import { version as sdkVersion } from '../package.json'
import { decodeEnvelope } from './api'
import { UmbraError } from './errors'
import { compareMarketVersions, currentMarketPlatform, matchRevocation, selectVersion, supportsPlatform } from './market-resolve'
import type { MarketHost, MarketUpdate, ResolvedVersion } from './market-resolve'
import type {
  CollectionPage, MarketBanner, MarketCategory, MarketIndex, MarketRevocations,
  PluginPage, PublicCollectionDetail, PublicPluginDetail,
} from './market-types'

export interface MarketConfig {
  clientId: string
  clientVersion?: string
  baseUrl: string
  cdnUrl?: string
  market: string
  fetch?: typeof globalThis.fetch
}

export interface MarketQuery {
  q?: string
  category?: string
  sort?: string
  page?: number
  pageSize?: number
}

const invalid = UmbraError.invalidInput
function validKey(id: string) {
  return typeof id === 'string' && /^[a-z][a-z0-9-]{0,63}$/.test(id)
}

function key(id: string) {
  if (!validKey(id)) throw invalid('invalid market item key')
  return id
}

function marketUrl(input: string) {
  const url = new URL(input)
  const local = url.protocol === 'http:' && ['localhost', '127.0.0.1', '[::1]'].includes(url.hostname)
  if ((!local && url.protocol !== 'https:') || url.username || url.password || url.search || url.hash) {
    throw invalid('invalid market URL')
  }
  return url.href.replace(/\/+$/, '')
}

function queryString(q: MarketQuery, categories: boolean) {
  const query = new URLSearchParams()
  if (q.q) query.set('q', q.q)
  if (categories && q.category) query.set('category', q.category)
  if (q.sort) query.set('sort', q.sort)
  if (q.page && q.page > 0) query.set('page', String(q.page))
  if (q.pageSize && q.pageSize > 0) query.set('page_size', String(q.pageSize))
  return query.size ? '?' + query : ''
}

async function readBytes(response: Response, limit: number) {
  if (response.status !== 200) {
    if (!response.ok) await decodeEnvelope(response)
    throw invalid('unexpected download status')
  }
  if (!response.body || Number(response.headers.get('content-length')) > limit) {
    await response.body?.cancel()
    throw invalid('invalid market response size')
  }
  const reader = response.body.getReader()
  const parts: Uint8Array[] = []
  let size = 0
  while (true) {
    const { value, done } = await reader.read()
    if (done) break
    size += value.length
    if (size > limit) {
      await reader.cancel()
      throw invalid('market response exceeds size limit')
    }
    parts.push(value)
  }
  const result = new Uint8Array(size)
  let offset = 0
  for (const part of parts) {
    result.set(part, offset)
    offset += part.length
  }
  return result
}

/** Public marketplace API, scoped to one tenant. No desktop session is used. */
export class MarketClient {
  readonly #headers: Record<string, string>
  readonly #api: string
  readonly #cdn: string
  readonly #market: string
  readonly #fetch: typeof globalThis.fetch
  readonly #cache = new Map<string, { etag: string, raw: string }>()

  constructor(config: MarketConfig) {
    const { market } = config
    if (typeof market !== 'string' || !/^[a-z0-9][a-z0-9_-]{1,62}[a-z0-9]$/.test(market) || ['author', 'dev'].includes(market)) {
      throw invalid('invalid market key')
    }
    const { clientId, clientVersion } = config
    if (typeof clientId !== 'string' || !/^[A-Za-z0-9._:+-]{1,128}$/.test(clientId)
      || (clientVersion !== undefined && (typeof clientVersion !== 'string' || !/^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$/.test(clientVersion)))) {
      throw invalid('invalid market client ID or version')
    }
    this.#headers = {
      'X-Umbra-Client-Id': clientId,
      ...(clientVersion && { 'X-Umbra-Client-Version': clientVersion }),
      'X-Umbra-SDK': 'umbra-typescript',
      'X-Umbra-SDK-Version': sdkVersion,
    }
    this.#market = market
    this.#api = marketUrl(config.baseUrl) + '/api/v1/market/' + market
    this.#cdn = marketUrl(config.cdnUrl ?? config.baseUrl)
    this.#fetch = config.fetch ?? globalThis.fetch.bind(globalThis)
  }

  async #request(url: string, init: RequestInit = {}) {
    try {
      return await this.#fetch(url, { ...init, credentials: 'omit', redirect: 'error' })
    }
    catch (error) {
      throw UmbraError.network(error)
    }
  }

  #apiRequest(path: string, init: RequestInit = {}) {
    const headers = new Headers(init.headers)
    for (const [key, value] of Object.entries(this.#headers)) headers.set(key, value)
    return this.#request(this.#api + path, { ...init, headers })
  }

  async #get<T>(path: string) {
    return decodeEnvelope<T>(await this.#apiRequest(path))
  }

  async categories() {
    return (await this.#get<{ items: MarketCategory[] }>('/categories')).items
  }

  async banners() {
    return (await this.#get<{ items: MarketBanner[] }>('/banners')).items
  }

  async listPlugins(query: MarketQuery = {}) {
    const page = await this.#get<PluginPage>('/plugins' + queryString(query, true))
    if (page.items.some(item => item.market !== this.#market)) throw invalid('plugin market mismatch')
    return page
  }

  async getPlugin(id: string) {
    const data = await this.#get<PublicPluginDetail>('/plugins/' + key(id))
    if (data.id !== id || data.market !== this.#market) throw invalid('plugin identity mismatch')
    return data
  }

  async listCollections(query: Omit<MarketQuery, 'category'> = {}) {
    const page = await this.#get<CollectionPage>('/collections' + queryString(query, false))
    if (page.items.some(item => item.market !== this.#market)) throw invalid('collection market mismatch')
    return page
  }

  async getCollection(id: string) {
    const data = await this.#get<PublicCollectionDetail>('/collections/' + key(id))
    if (data.id !== id || data.market !== this.#market) throw invalid('collection identity mismatch')
    return data
  }

  async recordInstall(id: string, version: string, installationId: string) {
    const result = await this.#apiRequest('/plugins/' + key(id) + '/installs', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ version, installation_id: installationId }),
    })
    return (await decodeEnvelope<{ counted: boolean }>(result)).counted
  }

  async #document<T extends MarketIndex | MarketRevocations>(name: string, validate: (doc: T) => boolean) {
    const old = this.#cache.get(name)
    const url = this.#cdn + '/market/' + this.#market + '/v1/' + name + '.json'
    const response = await this.#request(url, { headers: old ? { 'If-None-Match': old.etag } : {} })
    const raw = response.status === 304 && old ? old.raw : new TextDecoder().decode(await readBytes(response, 32 << 20))
    const doc = JSON.parse(raw) as T
    if (doc?.schema !== 1 || doc.tenant !== this.#market || !Number.isSafeInteger(doc.revision)
      || doc.revision < 0 || !validate(doc)) throw invalid('invalid market ' + name)
    if (response.status !== 304) {
      const etag = response.headers.get('etag')
      if (etag) this.#cache.set(name, { etag, raw })
      else this.#cache.delete(name)
    }
    return doc
  }

  fetchIndex() {
    return this.#document<MarketIndex>('index', doc => Array.isArray(doc.plugins)
      && Array.isArray(doc.collections) && doc.plugins.every(p => validKey(p.id) && Array.isArray(p.versions)))
  }

  fetchRevocations() {
    return this.#document<MarketRevocations>('revocations', doc => Array.isArray(doc.items)
      && doc.items.every(item => validKey(item.id) && ['warn', 'disable'].includes(item.action)
        && Array.isArray(item.versions) && item.versions.length > 0
        && item.versions.every(v => v === '*' || compareMarketVersions(v, v) === 0)))
  }

  async resolveVersion(id: string, host: MarketHost) {
    const detail = await this.getPlugin(id)
    return selectVersion(await this.fetchRevocations(), id, detail.versions, host)
  }

  async checkUpdates(installed: Record<string, string>, host: MarketHost) {
    const [index, rev] = await Promise.all([this.fetchIndex(), this.fetchRevocations()])
    if (index.revision !== rev.revision) throw invalid('market revisions differ; retry later')
    const catalog = new Map(index.plugins.map(p => [p.id, p.versions]))
    const results: Record<string, MarketUpdate> = Object.create(null)
    for (const [id, version] of Object.entries(installed)) {
      const versions = catalog.get(id) ?? []
      let update = selectVersion(rev, id, versions, host)
      if (!update && versions.length >= 20) {
        update = selectVersion(rev, id, (await this.getPlugin(id)).versions, host)
      }
      if (update && (compareMarketVersions(update.version.version, version) ?? 0) <= 0) update = null
      results[id] = { installed: version, revocation: matchRevocation(rev, id, version), update }
    }
    return results
  }

  /** Export ZIP only. For installation resolve and verify individual members. */
  async downloadCollection(id: string, platform = currentMarketPlatform()) {
    const query = platform ? '?platform=' + encodeURIComponent(platform) : ''
    const response = await this.#apiRequest('/collections/' + key(id) + '/download' + query)
    const bytes = await readBytes(response, 257 << 20)
    if (bytes[0] !== 80 || bytes[1] !== 75 || bytes[2] !== 3 || bytes[3] !== 4) throw invalid('invalid collection ZIP')
    return bytes
  }

  async downloadVerified(selected: ResolvedVersion) {
    const { id, market, warning } = selected
    if (!supportsPlatform(selected.version, selected.platform)) throw invalid('incompatible plugin platform')
    const { version, url, sha256, size } = selected.version
    if (market !== this.#market || !validKey(id) || compareMarketVersions(version, version) !== 0
      || !Number.isInteger(size) || size <= 0 || size > (32 << 20) || !/^[a-fA-F0-9]{64}$/.test(sha256)
      || !marketUrl(url).startsWith(this.#cdn + '/')) throw invalid('invalid selected version or CDN URL')
    const rule = matchRevocation(await this.fetchRevocations(), id, version)
    if (rule && (rule.action === 'disable' || !warning || warning.reason !== rule.reason)) {
      throw invalid('revocation changed; resolve the version again')
    }
    const bytes = await readBytes(await this.#request(url), size)
    const digest = await crypto.subtle.digest('SHA-256', bytes)
    const hash = Array.from(new Uint8Array(digest), b => b.toString(16).padStart(2, '0')).join('')
    if (bytes.length !== size || hash !== sha256.toLowerCase()) throw invalid('package size or SHA-256 mismatch')
    return bytes
  }
}
