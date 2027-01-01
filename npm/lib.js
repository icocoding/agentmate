'use strict';

const fs = require('fs');
const os = require('os');
const path = require('path');

const PACKAGE_ROOT = path.resolve(__dirname, '..');

function platformKey(platform = process.platform, arch = process.arch) {
  return `${platform}-${arch === 'x64' ? 'amd64' : arch}`;
}

function binaryName(platform = process.platform) {
  return platform === 'win32' ? 'agentmate-proxy.exe' : 'agentmate-proxy';
}

function vendorBinaryPath(root = PACKAGE_ROOT, platform = process.platform, arch = process.arch) {
  return path.join(root, 'npm', 'vendor', platformKey(platform, arch), binaryName(platform));
}

function isPrivateIPv4(address) {
  if (typeof address !== 'string') return false;
  if (address.startsWith('10.') || address.startsWith('192.168.')) return true;
  const match = /^172\.(\d+)\./.exec(address);
  return Boolean(match && Number(match[1]) >= 16 && Number(match[1]) <= 31);
}

function lanIPv4(interfaces = os.networkInterfaces()) {
  const found = [];
  for (const entries of Object.values(interfaces)) {
    for (const entry of entries || []) {
      const family = entry.family === 4 || entry.family === 'IPv4';
      if (!family || entry.internal) continue;
      if (isPrivateIPv4(entry.address)) found.push(entry.address);
    }
  }
  return found[0] || null;
}

function defaultHome() {
  return process.env.AGMA_HOME || path.join(os.homedir(), '.agma');
}

function ensurePrivateDir(dir) {
  fs.mkdirSync(dir, { recursive: true, mode: 0o700 });
  fs.chmodSync(dir, 0o700);
}

function writePrivateFile(file, contents) {
  fs.writeFileSync(file, contents, { mode: 0o600 });
  fs.chmodSync(file, 0o600);
}

function releaseAssetName(version, platform = process.platform, arch = process.arch) {
  return `agentmate-proxy-${platformKey(platform, arch)}${platform === 'win32' ? '.exe' : ''}`;
}

function releaseURL(version, platform = process.platform, arch = process.arch) {
  const tag = version.startsWith('v') ? version : `v${version}`;
  return `https://github.com/icocoding/agentmate/releases/download/${tag}/${releaseAssetName(version, platform, arch)}`;
}

module.exports = {
  PACKAGE_ROOT,
  platformKey,
  binaryName,
  vendorBinaryPath,
  isPrivateIPv4,
  lanIPv4,
  defaultHome,
  ensurePrivateDir,
  writePrivateFile,
  releaseAssetName,
  releaseURL,
};
