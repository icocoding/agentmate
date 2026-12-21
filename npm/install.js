#!/usr/bin/env node
'use strict';

const { spawnSync } = require('child_process');
const fs = require('fs');
const https = require('https');
const path = require('path');
const {
  PACKAGE_ROOT,
  vendorBinaryPath,
  binaryName,
  releaseURL,
} = require('./lib');

function log(message) {
  process.stderr.write(`${message}\n`);
}

function commandExists(command) {
  const result = spawnSync(command, ['--version'], { encoding: 'utf8' });
  return result.status === 0;
}

function chmodExecutable(file) {
  if (process.platform !== 'win32') fs.chmodSync(file, 0o755);
}

function copyBinary(from, to) {
  fs.mkdirSync(path.dirname(to), { recursive: true });
  fs.copyFileSync(from, to);
  chmodExecutable(to);
}

function download(url, dest) {
  return new Promise((resolve, reject) => {
    const request = https.get(url, { headers: { 'User-Agent': 'agma-proxy-install' } }, (response) => {
      if (response.statusCode >= 300 && response.statusCode < 400 && response.headers.location) {
        response.resume();
        download(response.headers.location, dest).then(resolve, reject);
        return;
      }
      if (response.statusCode !== 200) {
        response.resume();
        reject(new Error(`download failed: HTTP ${response.statusCode}`));
        return;
      }
      fs.mkdirSync(path.dirname(dest), { recursive: true });
      const file = fs.createWriteStream(dest, { mode: 0o755 });
      response.pipe(file);
      file.on('finish', () => file.close(() => resolve()));
      file.on('error', reject);
    });
    request.on('error', reject);
  });
}

function buildFromSource(dest) {
  if (!fs.existsSync(path.join(PACKAGE_ROOT, 'go.mod')) || !commandExists('go')) {
    return false;
  }
  fs.mkdirSync(path.dirname(dest), { recursive: true });
  const env = { ...process.env, CGO_ENABLED: process.env.CGO_ENABLED || '0' };
  const build = spawnSync(
    'go',
    ['build', '-trimpath', '-o', dest, './proxy/cmd/agentmate-proxy'],
    { cwd: PACKAGE_ROOT, env, stdio: 'inherit' },
  );
  if (build.status !== 0) return false;
  chmodExecutable(dest);
  if (process.platform === 'darwin' && commandExists('codesign')) {
    spawnSync('codesign', ['--force', '--sign', '-', dest], { stdio: 'inherit' });
  }
  return fs.existsSync(dest);
}

async function install() {
  if (process.env.AGMA_PROXY_SKIP_INSTALL === '1') return;
  const dest = vendorBinaryPath();
  if (fs.existsSync(dest)) {
    chmodExecutable(dest);
    return;
  }

  const override = process.env.AGMA_PROXY_BINARY;
  if (override && fs.existsSync(override)) {
    copyBinary(override, dest);
    return;
  }

  const localBuild = path.join(PACKAGE_ROOT, 'bin', binaryName());
  if (fs.existsSync(localBuild)) {
    copyBinary(localBuild, dest);
    return;
  }

  const version = require('../package.json').version;
  if (process.env.AGMA_PROXY_SKIP_DOWNLOAD !== '1') {
    try {
      await download(releaseURL(version), dest);
      chmodExecutable(dest);
      return;
    } catch (error) {
      log(`No published binary for this platform yet (${error.message}).`);
    }
  }

  if (buildFromSource(dest)) return;

  throw new Error(
    'Could not install the Agma Proxy binary. Install Go 1.22+ and run npm install again, or set AGMA_PROXY_BINARY to a built agentmate-proxy.',
  );
}

if (require.main === module) {
  install().catch((error) => {
    console.error(error.message);
    process.exit(1);
  });
}

module.exports = { install };
