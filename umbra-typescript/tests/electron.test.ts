import { mkdtemp, readFile, rm } from 'node:fs/promises'
import { join } from 'node:path'
import { tmpdir } from 'node:os'
import { describe, expect, it, vi } from 'vitest'
import {
  buildLinuxDeviceMetadata,
  buildMacOSDeviceMetadata,
  buildWindowsDeviceMetadata,
  detectMacOSDeviceMetadata,
  detectWindowsDeviceMetadata,
  loadOrCreateWindowsInstallId,
  parseOSRelease,
  parseIORegStringValue,
  parseRegQueryValue,
} from '../src/electron'

const execFileMock = vi.hoisted(() => vi.fn((
  _command: string,
  args: string[],
  _options: { windowsHide?: boolean },
  callback: (error: Error | null, result: { stdout: string, stderr: string }) => void,
) => {
  if (_command === '/usr/sbin/ioreg') {
    callback(null, {
      stdout: '    "IOPlatformUUID" = "A5C090AA-D5D6-5D65-A2CF-FA679D28A69D"',
      stderr: '',
    })
    return
  }
  if (_command === '/usr/bin/sw_vers') {
    const values: Record<string, string> = {
      '-productName': 'macOS',
      '-productVersion': '15.0',
      '-buildVersion': '24A335',
    }
    callback(null, { stdout: values[args[0] ?? ''] ?? '', stderr: '' })
    return
  }
  if (_command === '/usr/sbin/sysctl') {
    callback(null, { stdout: 'Mac14,2', stderr: '' })
    return
  }
  const value = args.at(-1) ?? ''
  callback(null, {
    stdout: `${value}    REG_SZ    test-value`,
    stderr: '',
  })
}))

vi.mock('node:child_process', () => ({ execFile: execFileMock }))

describe('electron windows metadata helpers', () => {
  it('parses reg query output', () => {
    const output = String.raw`
HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Windows NT\CurrentVersion
    ProductName    REG_SZ    Windows 11 Pro
`
    expect(parseRegQueryValue(output, 'ProductName')).toBe('Windows 11 Pro')
  })

  it('builds device metadata from windows source values', () => {
    const metadata = buildWindowsDeviceMetadata({
      hostname: 'LunaBook',
      arch: 'x64',
      installId: 'install-123',
      machineGuid: 'machine-guid',
      registry: {
        ProductName: 'Windows 11 Pro',
        DisplayVersion: '23H2',
        CurrentBuildNumber: '22631',
        UBR: '3593',
        EditionID: 'Professional',
      },
    }, {
      appVersion: '1.0.0',
    })

    expect(metadata).toMatchObject({
      name: 'LunaBook',
      platform: 'windows-amd64',
      os_version: 'Windows 11 Pro 23H2 build 22631.3593',
      app_version: '1.0.0',
      fingerprint: 'windows:v1:dedf1fa9f8b1d3b4826b2a935b09f6fca8280863881c1989d21c86885fdecf16',
    })
    expect(metadata.metadata?.install_id).toBe('install-123')
    expect(metadata.metadata?.windows).toMatchObject({
      product_name: 'Windows 11 Pro',
      display_version: '23H2',
      build: '22631',
      ubr: '3593',
      edition_id: 'Professional',
    })
  })

  it('keeps the device fingerprint stable across formatting and collection options', () => {
    const first = buildWindowsDeviceMetadata({
      hostname: 'LunaBook',
      arch: 'x64',
      installId: 'first-install',
      machineGuid: '4C4C4544-0038-3710-8051-CAC04F4B4332',
      registry: {},
    }, { appVersion: '1.0.0' })
    const second = buildWindowsDeviceMetadata({
      hostname: 'Renamed-LunaBook',
      arch: 'x64',
      installId: 'second-install',
      machineGuid: ' {4c4c4544-0038-3710-8051-cac04f4b4332} ',
      registry: {},
    }, { appVersion: '2.0.0' })

    expect(first.fingerprint).toBe('windows:v1:068442b331fed45178be4b7e7a403f261b19e55ff789340babc97e60cdcb414f')
    expect(second.fingerprint).toBe(first.fingerprint)
  })

  it('requires MachineGuid for Windows metadata', () => {
    expect(() => buildWindowsDeviceMetadata({
      hostname: 'LunaBook',
      arch: 'x64',
      registry: {},
    })).toThrow('windows MachineGuid is unavailable')
  })

  it('hides every registry query subprocess window', async () => {
    const platform = vi.spyOn(process, 'platform', 'get').mockReturnValue('win32')
    execFileMock.mockClear()

    try {
      await detectWindowsDeviceMetadata({ installId: 'install-123' })
    }
    finally {
      platform.mockRestore()
    }

    expect(execFileMock).toHaveBeenCalledTimes(6)
    for (const call of execFileMock.mock.calls) {
      expect(call[0]).toBe('reg')
      expect(call[2]).toMatchObject({ windowsHide: true })
    }
  })

  it('persists generated install ids', async () => {
    const dir = await mkdtemp(join(tmpdir(), 'umbra-sdk-'))
    try {
      const path = join(dir, 'install_id')
      const first = await loadOrCreateWindowsInstallId(path)
      const second = await loadOrCreateWindowsInstallId(path)
      expect(second).toBe(first)
      await expect(readFile(path, 'utf8')).resolves.toBe(`${first}\n`)
    }
    finally {
      await rm(dir, { recursive: true, force: true })
    }
  })
})

describe('electron linux metadata helpers', () => {
  it('parses os-release values', () => {
    expect(parseOSRelease('ID=ubuntu\nNAME=\'Ubuntu\'\nPRETTY_NAME="Ubuntu 24.04 LTS"\n')).toEqual({
      ID: 'ubuntu',
      NAME: 'Ubuntu',
      PRETTY_NAME: 'Ubuntu 24.04 LTS',
    })
  })

  it('builds stable Linux device metadata', () => {
    const first = buildLinuxDeviceMetadata({
      hostname: 'luna-box',
      arch: 'x86_64',
      machineId: '0123456789ABCDEF0123456789ABCDEF',
      installId: 'install-123',
      kernelRelease: '6.8.0-40-generic',
      osRelease: {
        ID: 'ubuntu',
        NAME: 'Ubuntu',
        VERSION_ID: '24.04',
        PRETTY_NAME: 'Ubuntu 24.04 LTS',
      },
    }, { appVersion: '1.0.0' })
    const second = buildLinuxDeviceMetadata({
      hostname: 'renamed-luna-box',
      arch: 'x64',
      machineId: ' 0123456789abcdef0123456789abcdef\n',
      osRelease: {},
    })

    expect(first).toMatchObject({
      name: 'luna-box',
      platform: 'linux-amd64',
      os_version: 'Ubuntu 24.04 LTS',
      app_version: '1.0.0',
    })
    expect(first.fingerprint).toBe('linux:v1:92dffd64dfaca130a07f2c8e1d0fa58ccb01e6d9d26bbc40ab67ac3f8f12883a')
    expect(second.fingerprint).toBe(first.fingerprint)
    expect(first.metadata?.install_id).toBe('install-123')
    expect(first.metadata?.linux).toMatchObject({
      id: 'ubuntu',
      version_id: '24.04',
      kernel_release: '6.8.0-40-generic',
    })
  })

  it('requires machine-id for Linux metadata', () => {
    expect(() => buildLinuxDeviceMetadata({
      hostname: 'luna-box',
      arch: 'x64',
      osRelease: {},
    })).toThrow('linux machine-id is unavailable or invalid')

    expect(() => buildLinuxDeviceMetadata({
      hostname: 'luna-box',
      arch: 'x64',
      machineId: 'uninitialized',
      osRelease: {},
    })).toThrow('linux machine-id is unavailable or invalid')
  })
})

describe('electron macos metadata helpers', () => {
  it('parses IORegistry string values', () => {
    const output = '    "IOPlatformUUID" = "A5C090AA-D5D6-5D65-A2CF-FA679D28A69D"'
    expect(parseIORegStringValue(output, 'IOPlatformUUID')).toBe('A5C090AA-D5D6-5D65-A2CF-FA679D28A69D')
  })

  it('builds stable macOS device metadata', () => {
    const first = buildMacOSDeviceMetadata({
      hostname: 'LunaBook',
      arch: 'arm64',
      platformUuid: 'A5C090AA-D5D6-5D65-A2CF-FA679D28A69D',
      productName: 'macOS',
      productVersion: '15.0',
      buildVersion: '24A335',
      model: 'Mac14,2',
      installId: 'install-123',
    }, { appVersion: '1.0.0' })
    const second = buildMacOSDeviceMetadata({
      hostname: 'Renamed-LunaBook',
      arch: 'aarch64',
      platformUuid: ' {a5c090aa-d5d6-5d65-a2cf-fa679d28a69d} ',
    })

    expect(first).toMatchObject({
      name: 'LunaBook',
      platform: 'darwin-arm64',
      os_version: 'macOS 15.0 build 24A335',
      app_version: '1.0.0',
    })
    expect(first.fingerprint).toBe('darwin:v1:afac6b0209e293a69c46159de16c305babb697bf3365628f1f5895909f57b683')
    expect(second.fingerprint).toBe(first.fingerprint)
    expect(first.metadata?.install_id).toBe('install-123')
    expect(first.metadata?.macos).toMatchObject({
      product_name: 'macOS',
      product_version: '15.0',
      build_version: '24A335',
      model: 'Mac14,2',
    })
  })

  it('requires IOPlatformUUID for macOS metadata', () => {
    expect(() => buildMacOSDeviceMetadata({
      hostname: 'LunaBook',
      arch: 'arm64',
    })).toThrow('macos IOPlatformUUID is unavailable or invalid')

    expect(() => buildMacOSDeviceMetadata({
      hostname: 'LunaBook',
      arch: 'arm64',
      platformUuid: 'not-a-uuid',
    })).toThrow('macos IOPlatformUUID is unavailable or invalid')
  })

  it('detects macOS metadata with system utilities', async () => {
    const platform = vi.spyOn(process, 'platform', 'get').mockReturnValue('darwin')
    execFileMock.mockClear()

    try {
      await expect(detectMacOSDeviceMetadata({ installId: 'install-123' })).resolves.toMatchObject({
        platform: `darwin-${process.arch === 'arm64' ? 'arm64' : 'amd64'}`,
        os_version: 'macOS 15.0 build 24A335',
        fingerprint: 'darwin:v1:afac6b0209e293a69c46159de16c305babb697bf3365628f1f5895909f57b683',
      })
    }
    finally {
      platform.mockRestore()
    }

    expect(execFileMock).toHaveBeenCalledTimes(5)
    expect(execFileMock.mock.calls[0]?.[0]).toBe('/usr/sbin/ioreg')
  })
})
