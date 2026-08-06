import type { CollectedDeviceMetadataFields, DeviceMetadata } from './device'
import { execFile } from 'node:child_process'
import { randomBytes, createHash } from 'node:crypto'
import { readFile, mkdir, writeFile } from 'node:fs/promises'
import { hostname } from 'node:os'
import { dirname } from 'node:path'
import { promisify } from 'node:util'
import { markAutoCollectedDeviceMetadata } from './device'
import { UmbraError } from './errors'

export * from './node'

const execFileAsync = promisify(execFile)
const windowsCurrentVersionKey = String.raw`HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion`
const windowsDeviceFingerprintDomain = 'umbra-device-fingerprint:v1\0windows\0'
const linuxDeviceFingerprintDomain = 'umbra-device-fingerprint:v1\0linux\0'
const darwinDeviceFingerprintDomain = 'umbra-device-fingerprint:v1\0darwin\0'

export interface DeviceMetadataOptions {
  appVersion?: string
  installId?: string
  installIdPath?: string
  metadata?: Record<string, unknown>
}

export interface WindowsDeviceMetadataOptions extends DeviceMetadataOptions {}
export interface LinuxDeviceMetadataOptions extends DeviceMetadataOptions {}
export interface MacOSDeviceMetadataOptions extends DeviceMetadataOptions {}

export interface WindowsDeviceMetadataSource {
  hostname: string
  arch: string
  registry: Record<string, string>
  installId?: string
  machineGuid?: string
}

export interface LinuxDeviceMetadataSource {
  hostname: string
  arch: string
  osRelease: Record<string, string>
  kernelRelease?: string
  installId?: string
  machineId?: string
}

export interface MacOSDeviceMetadataSource {
  hostname: string
  arch: string
  platformUuid?: string
  productName?: string
  productVersion?: string
  buildVersion?: string
  model?: string
  installId?: string
}

export async function detectDeviceMetadata(options: DeviceMetadataOptions = {}): Promise<DeviceMetadata> {
  switch (process.platform) {
    case 'win32':
      return detectWindowsDeviceMetadata(options)
    case 'linux':
      return detectLinuxDeviceMetadata(options)
    case 'darwin':
      return detectMacOSDeviceMetadata(options)
    default:
      throw UmbraError.invalidInput('device metadata detection is only supported on Windows, Linux, and macOS')
  }
}

export async function detectWindowsDeviceMetadata(options: WindowsDeviceMetadataOptions = {}): Promise<DeviceMetadata> {
  if (process.platform !== 'win32') {
    throw UmbraError.invalidInput('windows device metadata detection is only supported on Windows')
  }

  const registry = await readWindowsCurrentVersionRegistry()
  const installId = options.installId?.trim()
    || await loadOrCreateWindowsInstallId(options.installIdPath)
    || undefined
  const machineGuid = await readWindowsRegistryValue(String.raw`HKLM\SOFTWARE\Microsoft\Cryptography`, 'MachineGuid')
  if (!machineGuid.trim()) {
    throw UmbraError.invalidInput('windows MachineGuid is unavailable')
  }

  return markAutoCollectedDeviceMetadata(buildWindowsDeviceMetadata({
    hostname: hostname(),
    arch: process.arch,
    registry,
    ...(installId ? { installId } : {}),
    machineGuid,
  }, options))
}

export function buildWindowsDeviceMetadata(
  source: WindowsDeviceMetadataSource,
  options: WindowsDeviceMetadataOptions = {},
): CollectedDeviceMetadataFields {
  if (!source.machineGuid?.trim()) {
    throw UmbraError.invalidInput('windows MachineGuid is unavailable')
  }
  const metadata: Record<string, unknown> = { ...(options.metadata ?? {}) }
  const installId = options.installId?.trim() || source.installId?.trim()
  if (installId) metadata.install_id = installId
  metadata.windows = {
    product_name: source.registry.ProductName || '',
    display_version: source.registry.DisplayVersion || '',
    build: source.registry.CurrentBuildNumber || '',
    ubr: source.registry.UBR || '',
    edition_id: source.registry.EditionID || '',
  }

  return {
    name: source.hostname.trim(),
    platform: `windows-${normalizeWindowsArch(source.arch)}`,
    os_version: windowsOsVersion(source.registry),
    ...(options.appVersion?.trim() ? { app_version: options.appVersion.trim() } : {}),
    fingerprint: windowsDeviceFingerprint(source.machineGuid),
    metadata,
  }
}

export async function detectLinuxDeviceMetadata(options: LinuxDeviceMetadataOptions = {}): Promise<DeviceMetadata> {
  if (process.platform !== 'linux') {
    throw UmbraError.invalidInput('linux device metadata detection is only supported on Linux')
  }

  const installId = options.installId?.trim()
    || await loadOrCreateLinuxInstallId(options.installIdPath)
    || undefined
  const machineId = await readFirstNonemptyFile(['/etc/machine-id', '/var/lib/dbus/machine-id'])
  if (!machineId) {
    throw UmbraError.invalidInput('linux machine-id is unavailable or invalid')
  }
  const osRelease = parseOSRelease(
    await readFirstNonemptyFile(['/etc/os-release', '/usr/lib/os-release']),
  )
  const kernelRelease = await readFirstNonemptyFile(['/proc/sys/kernel/osrelease'])

  return markAutoCollectedDeviceMetadata(buildLinuxDeviceMetadata({
    hostname: hostname(),
    arch: process.arch,
    osRelease,
    kernelRelease,
    ...(installId ? { installId } : {}),
    machineId,
  }, options))
}

export function buildLinuxDeviceMetadata(
  source: LinuxDeviceMetadataSource,
  options: LinuxDeviceMetadataOptions = {},
): CollectedDeviceMetadataFields {
  if (!source.machineId?.trim() || !/^[0-9a-f]{32}$/i.test(source.machineId.trim())) {
    throw UmbraError.invalidInput('linux machine-id is unavailable or invalid')
  }
  const metadata: Record<string, unknown> = { ...(options.metadata ?? {}) }
  const installId = options.installId?.trim() || source.installId?.trim()
  if (installId) metadata.install_id = installId
  metadata.linux = {
    id: source.osRelease.ID?.trim() || '',
    name: source.osRelease.NAME?.trim() || '',
    version_id: source.osRelease.VERSION_ID?.trim() || '',
    pretty_name: source.osRelease.PRETTY_NAME?.trim() || '',
    kernel_release: source.kernelRelease?.trim() || '',
  }

  return {
    name: source.hostname.trim(),
    platform: `linux-${normalizeLinuxArch(source.arch)}`,
    os_version: linuxOsVersion(source.osRelease),
    ...(options.appVersion?.trim() ? { app_version: options.appVersion.trim() } : {}),
    fingerprint: linuxDeviceFingerprint(source.machineId),
    metadata,
  }
}

export async function detectMacOSDeviceMetadata(options: MacOSDeviceMetadataOptions = {}): Promise<DeviceMetadata> {
  if (process.platform !== 'darwin') {
    throw UmbraError.invalidInput('macos device metadata detection is only supported on macOS')
  }

  const installId = options.installId?.trim()
    || await loadOrCreateMacOSInstallId(options.installIdPath)
    || undefined
  const ioreg = await commandOutput('/usr/sbin/ioreg', ['-rd1', '-c', 'IOPlatformExpertDevice', '-k', 'IOPlatformUUID'])
  const platformUuid = parseIORegStringValue(ioreg, 'IOPlatformUUID')
  if (!darwinDeviceFingerprint(platformUuid)) {
    throw UmbraError.invalidInput('macos IOPlatformUUID is unavailable or invalid')
  }

  const [productName, productVersion, buildVersion, model] = await Promise.all([
    commandOutput('/usr/bin/sw_vers', ['-productName']),
    commandOutput('/usr/bin/sw_vers', ['-productVersion']),
    commandOutput('/usr/bin/sw_vers', ['-buildVersion']),
    commandOutput('/usr/sbin/sysctl', ['-n', 'hw.model']),
  ])

  return markAutoCollectedDeviceMetadata(buildMacOSDeviceMetadata({
    hostname: hostname(),
    arch: process.arch,
    platformUuid,
    productName,
    productVersion,
    buildVersion,
    model,
    ...(installId ? { installId } : {}),
  }, options))
}

export function buildMacOSDeviceMetadata(
  source: MacOSDeviceMetadataSource,
  options: MacOSDeviceMetadataOptions = {},
): CollectedDeviceMetadataFields {
  const fingerprint = darwinDeviceFingerprint(source.platformUuid ?? '')
  if (!fingerprint) {
    throw UmbraError.invalidInput('macos IOPlatformUUID is unavailable or invalid')
  }
  const metadata: Record<string, unknown> = { ...(options.metadata ?? {}) }
  const installId = options.installId?.trim() || source.installId?.trim()
  if (installId) metadata.install_id = installId
  metadata.macos = {
    product_name: source.productName?.trim() || '',
    product_version: source.productVersion?.trim() || '',
    build_version: source.buildVersion?.trim() || '',
    model: source.model?.trim() || '',
  }

  return {
    name: source.hostname.trim(),
    platform: `darwin-${normalizeMacOSArch(source.arch)}`,
    os_version: macOSVersion(source.productName, source.productVersion, source.buildVersion),
    ...(options.appVersion?.trim() ? { app_version: options.appVersion.trim() } : {}),
    fingerprint,
    metadata,
  }
}

export async function loadOrCreateWindowsInstallId(path?: string): Promise<string> {
  return loadOrCreateInstallId(path)
}

export async function loadOrCreateLinuxInstallId(path?: string): Promise<string> {
  return loadOrCreateInstallId(path)
}

export async function loadOrCreateMacOSInstallId(path?: string): Promise<string> {
  return loadOrCreateInstallId(path)
}

async function loadOrCreateInstallId(path?: string): Promise<string> {
  const target = path?.trim()
  if (!target) return ''
  try {
    const existing = (await readFile(target, 'utf8')).trim()
    if (existing) return existing
  }
  catch (error) {
    if (!isNodeError(error) || error.code !== 'ENOENT') throw error
  }
  const installId = randomBase64Url(18)
  const dir = dirname(target)
  if (dir && dir !== '.') await mkdir(dir, { recursive: true })
  await writeFile(target, `${installId}\n`, { mode: 0o600 })
  return installId
}

export function parseOSRelease(input: string): Record<string, string> {
  const values: Record<string, string> = {}
  for (const rawLine of input.split(/\r?\n/)) {
    const line = rawLine.trim()
    if (!line || line.startsWith('#')) continue
    const separator = line.indexOf('=')
    if (separator <= 0) continue
    const key = line.slice(0, separator).trim()
    let value = line.slice(separator + 1).trim()
    if (value.length >= 2 && ((value.startsWith('"') && value.endsWith('"'))
      || (value.startsWith("'") && value.endsWith("'")))) {
      value = value.slice(1, -1)
        .replaceAll('\\"', '"')
        .replaceAll('\\\\', '\\')
    }
    values[key] = value
  }
  return values
}

export function parseRegQueryValue(output: string, value: string): string {
  const wanted = value.toLowerCase()
  for (const rawLine of output.split(/\r?\n/)) {
    const line = rawLine.trim()
    if (!line.toLowerCase().startsWith(wanted)) continue
    const parts = line.split(/\s+/)
    if (parts.length < 3) return ''
    return parts.slice(2).join(' ').trim()
  }
  return ''
}

async function readWindowsCurrentVersionRegistry() {
  const values: Record<string, string> = {}
  for (const value of ['ProductName', 'DisplayVersion', 'CurrentBuildNumber', 'UBR', 'EditionID']) {
    const got = await readWindowsRegistryValue(windowsCurrentVersionKey, value).catch(() => '')
    if (got) values[value] = got
  }
  return values
}

async function readWindowsRegistryValue(key: string, value: string) {
  const { stdout } = await execFileAsync('reg', ['query', key, '/v', value], { windowsHide: true })
  return parseRegQueryValue(stdout, value)
}

function windowsOsVersion(values: Record<string, string>) {
  let version = values.ProductName?.trim() || 'Windows'
  const displayVersion = values.DisplayVersion?.trim()
  const build = values.CurrentBuildNumber?.trim()
  const ubr = values.UBR?.trim()
  if (displayVersion) version += ` ${displayVersion}`
  if (build) version += ` build ${build}${ubr && /^\d+$/.test(ubr) ? `.${ubr}` : ''}`
  return version.trim()
}

function windowsDeviceFingerprint(machineGuid: string) {
  const normalized = machineGuid.trim().replace(/^\{\s*|\s*\}$/g, '').trim().toLowerCase()
  if (!normalized) return ''
  return `windows:v1:${createHash('sha256')
    .update(windowsDeviceFingerprintDomain)
    .update(normalized)
    .digest('hex')}`
}

function linuxOsVersion(values: Record<string, string>) {
  const prettyName = values.PRETTY_NAME?.trim()
  if (prettyName) return prettyName
  const name = values.NAME?.trim() || 'Linux'
  const version = values.VERSION?.trim() || values.VERSION_ID?.trim()
  return version ? `${name} ${version}` : name
}

function linuxDeviceFingerprint(machineId: string) {
  const normalized = machineId.trim().toLowerCase()
  if (!/^[0-9a-f]{32}$/.test(normalized)) return ''
  return `linux:v1:${createHash('sha256')
    .update(linuxDeviceFingerprintDomain)
    .update(normalized)
    .digest('hex')}`
}

function macOSVersion(productName?: string, productVersion?: string, buildVersion?: string) {
  let version = productName?.trim() || 'macOS'
  if (productVersion?.trim()) version += ` ${productVersion.trim()}`
  if (buildVersion?.trim()) version += ` build ${buildVersion.trim()}`
  return version
}

function darwinDeviceFingerprint(platformUuid: string) {
  const compact = platformUuid.trim().replace(/^\{\s*|\s*\}$/g, '').trim().toLowerCase().replaceAll('-', '')
  if (!/^[0-9a-f]{32}$/.test(compact)) return ''
  const normalized = `${compact.slice(0, 8)}-${compact.slice(8, 12)}-${compact.slice(12, 16)}-${compact.slice(16, 20)}-${compact.slice(20)}`
  return `darwin:v1:${createHash('sha256')
    .update(darwinDeviceFingerprintDomain)
    .update(normalized)
    .digest('hex')}`
}

function normalizeWindowsArch(arch: string) {
  switch (arch) {
    case 'x64':
      return 'amd64'
    case 'ia32':
      return '386'
    default:
      return arch
  }
}

function normalizeLinuxArch(arch: string) {
  switch (arch.trim().toLowerCase()) {
    case 'x64':
    case 'x86_64':
    case 'amd64':
      return 'amd64'
    case 'ia32':
    case 'x86':
    case 'i386':
    case 'i686':
    case '386':
      return '386'
    case 'aarch64':
    case 'arm64':
      return 'arm64'
    default:
      return arch.trim().toLowerCase()
  }
}

function normalizeMacOSArch(arch: string) {
  switch (arch.trim().toLowerCase()) {
    case 'x64':
    case 'x86_64':
    case 'amd64':
      return 'amd64'
    case 'aarch64':
    case 'arm64':
      return 'arm64'
    default:
      return arch.trim().toLowerCase()
  }
}

export function parseIORegStringValue(output: string, key: string) {
  const needle = `"${key}"`
  for (const line of output.split(/\r?\n/)) {
    if (!line.includes(needle)) continue
    const separator = line.indexOf('=')
    if (separator < 0) return ''
    return line.slice(separator + 1).trim().replace(/^"|"$/g, '')
  }
  return ''
}

async function commandOutput(command: string, args: string[]) {
  try {
    const { stdout } = await execFileAsync(command, args, {})
    return stdout.trim()
  }
  catch {
    return ''
  }
}

async function readFirstNonemptyFile(paths: string[]) {
  for (const path of paths) {
    try {
      const value = (await readFile(path, 'utf8')).trim()
      if (value) return value
    }
    catch (error) {
      if (!isNodeError(error)) throw error
    }
  }
  return ''
}

function randomBase64Url(size: number) {
  return randomBytes(size).toString('base64url')
}

function isNodeError(error: unknown): error is NodeJS.ErrnoException {
  return error instanceof Error && 'code' in error
}
