import { execFileSync } from 'node:child_process'
import { chmodSync, copyFileSync, mkdirSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { digest, dist, manifest, root, tag, tarball, targets, version } from './release.mjs'

if (process.argv.length > 3 || (process.argv[2] && process.argv[2] !== tag)) {
  throw new Error('Expected CLI release tag ' + tag)
}

const assets = join(dist, 'release')
const npm = join(dist, 'npm')
const stage = join(dist, 'stage')
for (const dir of [assets, npm, stage]) {
  rmSync(dir, { recursive: true, force: true })
  mkdirSync(dir, { recursive: true })
}

function pack(dir, pkg) {
  writeFileSync(join(dir, 'package.json'), JSON.stringify(pkg, null, 2) + '\n')
  const packed = JSON.parse(execFileSync('npm', [
    'pack', '--json', '--ignore-scripts', '--pack-destination', npm,
  ], { cwd: dir, encoding: 'utf8' }))
  // npm 11 returns an array and npm 12 keys the result by package name.
  const result = Array.isArray(packed) ? packed[0] : packed[pkg.name]
  const sum = 'sha512-' + digest(tarball(pkg.name), 'sha512', 'base64')
  if (result.integrity !== sum || result.version !== version || result.name !== pkg.name) {
    throw new Error('Unexpected npm tarball for ' + pkg.name)
  }
  console.log('Packed', result.id)
}

const checksums = []
const optionalDependencies = {}
for (const { os, cpu, goos, goarch, binary, packageName } of targets) {
  const dir = join(stage, os + '-' + cpu)
  const bin = join(dir, 'bin')
  mkdirSync(bin, { recursive: true })
  const output = join(bin, binary)
  execFileSync('go', ['build', '-trimpath', '-buildvcs=false',
    '-ldflags', '-s -w -X main.version=' + version, '-o', output, './cmd/umbra'], {
    cwd: root, stdio: 'inherit',
    env: { ...process.env, GOWORK: 'off', CGO_ENABLED: '0', GOOS: goos, GOARCH: goarch },
  })
  chmodSync(output, 0o755)
  const archive = 'umbra-cli-' + version + '-' + goos + '-' + goarch + (os === 'win32' ? '.zip' : '.tar.gz')
  const file = join(assets, archive)
  if (os === 'win32') execFileSync('zip', ['-Xq', file, binary], { cwd: bin })
  else execFileSync('tar', ['-czf', file, binary], { cwd: bin, env: { ...process.env, COPYFILE_DISABLE: '1' } })
  checksums.push(digest(file, 'sha256', 'hex') + '  ' + archive)
  pack(dir, {
    name: packageName, version, os: [os], cpu: [cpu],
    description: 'Umbra CLI binary for ' + os + ' ' + cpu,
    license: manifest.license, repository: manifest.repository,
    files: ['bin/' + binary],
  })
  optionalDependencies[packageName] = version
}
writeFileSync(join(assets, 'SHA256SUMS'), checksums.join('\n') + '\n')

const launcher = join(stage, 'launcher')
mkdirSync(join(launcher, 'bin'), { recursive: true })
copyFileSync(join(root, 'npm/bin/umbra.cjs'), join(launcher, 'bin/umbra.cjs'))
copyFileSync(join(root, 'README.md'), join(launcher, 'README.md'))
const pkg = { ...manifest, optionalDependencies }
delete pkg.private
pack(launcher, pkg)
