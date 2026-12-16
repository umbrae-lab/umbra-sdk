#!/usr/bin/env node
'use strict'

const { spawn } = require('node:child_process')
const { constants } = require('node:os')
const { join, dirname } = require('node:path')
const { name, version, optionalDependencies } = require('../package.json')

function fail(message) {
  if (process.argv.includes('--json')) {
    console.log(JSON.stringify({ success: false, error: { code: 'cli_launch_failed', message } }))
  } else {
    console.error(message)
  }
  process.exitCode = 1
}

function launch() {
  const target = name + '-' + process.platform + '-' + process.arch
  if (optionalDependencies?.[target] !== version) {
    return fail('Unsupported Umbra CLI platform: ' + process.platform + ' ' + process.arch)
  }

  let binary
  try {
    const manifest = require.resolve(target + '/package.json')
    const pkg = require(manifest)
    if (pkg.name !== target || pkg.version !== version) throw new Error('incorrect package version')
    binary = join(dirname(manifest), 'bin', process.platform === 'win32' ? 'umbra.exe' : 'umbra')
  } catch {
    return fail('Missing ' + target + '@' + version + '. Reinstall ' + name + ' with --include=optional.')
  }

  const child = spawn(binary, process.argv.slice(2), { stdio: 'inherit', shell: false })
  for (const signal of ['SIGINT', 'SIGTERM']) {
    process.once(signal, () => child.kill(signal))
  }
  child.once('error', error => fail('Could not start ' + target + ': ' + error.message))
  child.once('exit', (code, signal) => {
    process.exitCode = code ?? (128 + (constants.signals[signal] || 0))
  })
}

launch()
