'use strict';

const assert = require('assert/strict');
const fs = require('fs');
const os = require('os');
const path = require('path');
const test = require('node:test');
const { isPrivateIPv4, lanIPv4, releaseURL, vendorBinaryPath } = require('../lib');
const { parseStartArgs, ensureRuntime } = require('../start');

test('private IPv4 detection skips Tailscale and public addresses', () => {
  assert.equal(isPrivateIPv4('10.112.0.2'), true);
  assert.equal(isPrivateIPv4('192.168.1.20'), true);
  assert.equal(isPrivateIPv4('172.16.0.8'), true);
  assert.equal(isPrivateIPv4('100.68.229.111'), false);
  assert.equal(isPrivateIPv4('8.8.8.8'), false);
});

test('lanIPv4 prefers a private interface address', () => {
  const address = lanIPv4({
    lo0: [{ address: '127.0.0.1', family: 'IPv4', internal: true }],
    utun: [{ address: '100.68.229.111', family: 'IPv4', internal: false }],
    en0: [{ address: '10.112.0.2', family: 'IPv4', internal: false }],
  });
  assert.equal(address, '10.112.0.2');
});

test('Node x64 resolves the packaged amd64 executable on both platforms', () => {
  for (const platform of ['darwin', 'linux']) {
    assert.equal(
      vendorBinaryPath('root', platform, 'x64'),
      path.join('root', 'npm', 'vendor', `${platform}-amd64`, 'agentmate-proxy'),
    );
  }
});

test('release URL uses the GitHub tag and platform asset name', () => {
  assert.equal(
    releaseURL('0.1.0', 'darwin', 'arm64'),
    'https://github.com/icocoding/agentmate/releases/download/v0.1.0/agentmate-proxy-darwin-arm64',
  );
});

test('start arguments accept workspace and console options', () => {
  assert.deepEqual(parseStartArgs(['--workspace', '/tmp/project', '--no-open']), {
    workspace: '/tmp/project',
    listenPort: 63661,
    adminPort: 63660,
    openConsole: false,
  });
});

test('ensureRuntime writes private config and token files', () => {
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'agma-home-'));
  const previous = process.env.AGMA_HOME;
  process.env.AGMA_HOME = home;
  try {
    const runtime = ensureRuntime({ workspace: path.join(home, 'project') });
    assert.equal(fs.statSync(runtime.configFile).mode & 0o777, 0o600);
    assert.equal(fs.statSync(runtime.tokenFile).mode & 0o777, 0o600);
    const config = JSON.parse(fs.readFileSync(runtime.configFile, 'utf8'));
    assert.equal(config.app_server.token_file, runtime.tokenFile);
    assert.equal(config.workspaces[0].path, path.join(home, 'project'));
  } finally {
    if (previous == null) delete process.env.AGMA_HOME;
    else process.env.AGMA_HOME = previous;
  }
});
