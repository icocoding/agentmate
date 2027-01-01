#!/usr/bin/env node
'use strict';

const { spawnSync } = require('child_process');
const crypto = require('crypto');
const fs = require('fs');
const path = require('path');
const { PACKAGE_ROOT, binaryName, vendorBinaryPath } = require('./lib');

const TARGETS = [
  ['darwin', 'arm64'],
  ['darwin', 'amd64'],
  ['linux', 'amd64'],
  ['linux', 'arm64'],
];

function run(command, args, options = {}) {
  const result = spawnSync(command, args, { stdio: 'inherit', ...options });
  if (result.status !== 0) {
    throw new Error(`${command} ${args.join(' ')} failed`);
  }
}

function buildTarget(platform, arch) {
  const dest = vendorBinaryPath(PACKAGE_ROOT, platform, arch);
  fs.mkdirSync(path.dirname(dest), { recursive: true });
  run('go', ['build', '-trimpath', '-o', dest, './proxy/cmd/agentmate-proxy'], {
    cwd: PACKAGE_ROOT,
    env: { ...process.env, CGO_ENABLED: '0', GOOS: platform, GOARCH: arch },
  });
  fs.chmodSync(dest, 0o755);
  if (platform === 'darwin' && process.platform === 'darwin') {
    run('codesign', ['--force', '--sign', '-', dest]);
    run('codesign', ['--verify', '--strict', dest]);
  }
  return dest;
}

function sha256(file) {
  return crypto.createHash('sha256').update(fs.readFileSync(file)).digest('hex');
}

function pack() {
  for (const [platform, arch] of TARGETS) {
    const dest = buildTarget(platform, arch);
    process.stdout.write(`built ${path.relative(PACKAGE_ROOT, dest)}\n`);
  }

  const native = vendorBinaryPath(PACKAGE_ROOT);
  const version = require('../package.json').version;
  const result = spawnSync(native, ['--version'], { encoding: 'utf8' });
  if (result.status !== 0 || result.stdout.trim() !== `agentmate-proxy ${version}`) {
    throw new Error(`Expected a runnable native Proxy at version ${version}`);
  }

  const dist = path.join(PACKAGE_ROOT, 'dist');
  fs.mkdirSync(dist, { recursive: true });
  for (const name of fs.readdirSync(dist)) {
    if (name.endsWith('.tgz') || name === 'SHA256SUMS') fs.unlinkSync(path.join(dist, name));
  }

  run('npm', ['pack', '--ignore-scripts', '--pack-destination', dist], { cwd: PACKAGE_ROOT });
  const archives = fs.readdirSync(dist).filter((name) => name.endsWith('.tgz'));
  if (archives.length !== 1) throw new Error('expected one npm package in dist/');
  const archive = path.join(dist, archives[0]);
  const sums = `${sha256(archive)}  ${archives[0]}\n`;
  fs.writeFileSync(path.join(dist, 'SHA256SUMS'), sums);
  process.stdout.write(`packed dist/${archives[0]}\n`);
  process.stdout.write(sums);
}

if (require.main === module) {
  try {
    pack();
  } catch (error) {
    console.error(error.message);
    process.exit(1);
  }
}

module.exports = { pack, TARGETS, binaryName };
