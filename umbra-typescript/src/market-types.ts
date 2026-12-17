export interface MarketCategory {
  key: string
  label: string
  icon: string
  enabled: boolean
}

export interface MarketBanner {
  image_url: string
  link_url?: string
  alt?: string
}

export interface PublicPlugin {
  platforms?: MarketPlatform[]
  author_avatar_url?: string
  id: string
  market: string
  name: Record<string, string>
  description: Record<string, string> | null
  author: string
  icon_url: string
  homepage: string
  repository: string
  license: string
  keywords: string[]
  categories: string[]
  installs: number
  latest_version: string
  updated_at: string
}

export type MarketPlatform = `${'darwin' | 'linux' | 'windows'}-${'amd64' | 'arm64'}`

export interface MarketVersion {
  platforms?: MarketPlatform[]
  version: string
  api_version: number
  engines: Record<string, string> | null
  url: string
  sha256: string
  size: number
  changelog?: string
  published_at?: string
}

export interface PublicPluginDetail extends PublicPlugin {
  versions: MarketVersion[]
}

export interface PluginPage {
  items: PublicPlugin[]
  total: number
  page: number
  page_size: number
}

export interface CollectionPluginPreview {
  plugin_key: string
  name: Record<string, string>
  icon_url: string
}

export interface CollectionPluginItem {
  platforms?: MarketPlatform[]
  plugin_id: number
  plugin_key: string
  name: Record<string, string>
  description: Record<string, string> | null
  author: string
  icon_url: string
  categories: string[]
  installs: number
  latest_version: string
  download_url: string
  status: string
  available: boolean
}

export interface PublicCollection {
  icon_url?: string
  author_avatar_url?: string
  id: string
  market: string
  name: string
  description: string
  author: string
  plugin_count: number
  available_plugin_count: number
  downloads: number
  preview_plugins: CollectionPluginPreview[]
  updated_at: string
}

export interface PublicCollectionDetail extends PublicCollection {
  plugins: CollectionPluginItem[]
}

export interface CollectionPage {
  items: PublicCollection[]
  total: number
  page: number
  page_size: number
}

export interface IndexPlugin {
  id: string
  name: Record<string, string>
  description: Record<string, string> | null
  author: string
  icon: string
  homepage: string
  repository: string
  license: string
  keywords: string[]
  categories: string[]
  installs: number
  updated_at: string
  versions: MarketVersion[]
}

export interface IndexCollection {
  icon?: string
  id: string
  name: string
  description: string
  author: string
  plugins: string[]
  downloads: number
  updated_at: string
}

export interface MarketIndex {
  schema: number
  tenant: string
  revision: number
  generated_at: string
  plugins: IndexPlugin[]
  collections: IndexCollection[]
}

export interface MarketRevocation {
  id: string
  versions: string[]
  action: 'warn' | 'disable'
  reason: string
  revoked_at: string
}

export interface MarketRevocations {
  schema: number
  tenant: string
  revision: number
  generated_at: string
  items: MarketRevocation[]
}
