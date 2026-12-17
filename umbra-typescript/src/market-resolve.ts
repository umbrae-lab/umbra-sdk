import type { MarketPlatform, MarketRevocation, MarketRevocations, MarketVersion } from './market-types'

export function currentMarketPlatform(): MarketPlatform | undefined {
  if (typeof process === 'undefined') return
  const os = process.platform === 'win32' ? 'windows' : process.platform
  const arch = process.arch === 'x64' ? 'amd64' : process.arch
  if ((os === 'windows' || os === 'linux' || os === 'darwin') && (arch === 'amd64' || arch === 'arm64')) {
    return `${os}-${arch}`
  }
}

export function supportsPlatform(version: MarketVersion, platform?: MarketPlatform) {
  return version.platforms === undefined
    || (platform !== undefined && Array.isArray(version.platforms) && version.platforms.includes(platform))
}

export interface MarketHost {
  platform?: MarketPlatform
  apiVersion: number
  version: string
  engine?: string
  matchEngine?: (version: string, constraint: string) => boolean
}

export interface ResolvedVersion {
  platform?: MarketPlatform
  market: string
  id: string
  version: MarketVersion
  warning: MarketRevocation | null
}

export interface MarketUpdate {
  installed: string
  revocation: MarketRevocation | null
  update: ResolvedVersion | null
}

// Compare decimal identifiers as strings so arbitrarily large versions keep
// their ordering. Missing minor/patch numbers mean zero, build tags are ignored.
const pattern = /^v?(0|[1-9]\d*)(?:\.(0|[1-9]\d*))?(?:\.(0|[1-9]\d*))?(?:-([A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*))?(?:\+[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*)?$/

function parseVersion(raw: string) {
  const parts = typeof raw === 'string' && pattern.exec(raw)
  if (!parts) return null
  const pre = parts[4]?.split('.') ?? []
  if (pre.some(id => /^0\d+$/.test(id))) return null
  return { core: [parts[1]!, parts[2] ?? '0', parts[3] ?? '0'], pre }
}

function compareIds(a: string[], b: string[]) {
  for (let i = 0; i < Math.min(a.length, b.length); i++) {
    const x = a[i]!
    const y = b[i]!
    if (x === y) continue
    const numeric = /^\d+$/.test(x)
    if (numeric !== /^\d+$/.test(y)) return numeric ? -1 : 1
    if (numeric && x.length !== y.length) return x.length - y.length
    return x < y ? -1 : 1
  }
  return a.length - b.length
}

type SemVer = NonNullable<ReturnType<typeof parseVersion>>

function compare(a: SemVer, b: SemVer) {
  return compareIds(a.core, b.core) || (a.pre.length && b.pre.length
    ? compareIds(a.pre, b.pre)
    : b.pre.length - a.pre.length)
}

export function compareMarketVersions(left: string, right: string): number | null {
  const a = parseVersion(left)
  const b = parseVersion(right)
  return a && b ? compare(a, b) : null
}

function matchEngine(version: string, expr: string) {
  if (!expr.trim() || expr.trim() === '*' || version.toLowerCase() === 'dev') return true
  const host = parseVersion(version)
  if (!host) return false
  host.pre = []
  return expr.split('||').some(branch => branch.trim() && branch.trim().split(/\s+/).every(term => {
    if (term === '*') return true
    const op = /^[<>=^~]*/.exec(term)![0]
    const rhs = parseVersion(term.slice(op.length))
    if (!rhs) return false
    const n = compare(host, rhs)
    switch (op) {
      case '':
      case '=': return n === 0
      case '>': return n > 0
      case '>=': return n >= 0
      case '<': return n < 0
      case '<=': return n <= 0
      case '^': return n >= 0 && host.core[0] === rhs.core[0]
      case '~': return n >= 0 && host.core[0] === rhs.core[0] && host.core[1] === rhs.core[1]
      default: return false
    }
  }))
}

export function matchRevocation(doc: MarketRevocations, id: string, version: string) {
  let warning: MarketRevocation | null = null
  for (const item of doc.items) {
    if (item.id !== id || !item.versions.some(v => v === '*' || compareMarketVersions(v, version) === 0)) continue
    if (item.action === 'disable') return item
    warning = item
  }
  return warning
}

export function selectVersion(doc: MarketRevocations, id: string, versions: MarketVersion[], host: MarketHost): ResolvedVersion | null {
  const platform = host.platform ?? currentMarketPlatform()
  const compatible = host.matchEngine ?? matchEngine
  let best: ResolvedVersion | null = null
  for (const v of versions) {
    if (v.api_version !== host.apiVersion || !(v.api_version > 0) || !parseVersion(v.version)) continue
    if (!supportsPlatform(v, platform)) continue
    if (!compatible(host.version, v.engines?.[host.engine ?? doc.tenant] ?? '')) continue
    const rule = matchRevocation(doc, id, v.version)
    if (rule?.action === 'disable') continue
    if (!best || compareMarketVersions(v.version, best.version.version)! > 0) {
      best = { market: doc.tenant, id, version: v, warning: rule }
      if (platform) best.platform = platform
    }
  }
  return best
}
