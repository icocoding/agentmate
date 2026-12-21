'use strict';

const { spawn } = require('child_process');
const crypto = require('crypto');
const fs = require('fs');
const net = require('net');
const path = require('path');
const {
  defaultHome,
  ensurePrivateDir,
  writePrivateFile,
  lanIPv4,
  vendorBinaryPath,
} = require('./lib');

function portOpen(host, port) {
  return new Promise((resolve) => {
    const socket = net.connect({ host, port }, () => {
      socket.end();
      resolve(true);
    });
    socket.on('error', () => resolve(false));
  });
}

function waitForPort(host, port, timeoutMs) {
  const started = Date.now();
  return new Promise((resolve, reject) => {
    const tick = async () => {
      if (await portOpen(host, port)) {
        resolve();
        return;
      }
      if (Date.now() - started > timeoutMs) {
        reject(new Error(`timed out waiting for ${host}:${port}`));
        return;
      }
      setTimeout(tick, 150);
    };
    tick();
  });
}

function parseStartArgs(argv) {
  const options = {
    workspace: null,
    listenPort: 63661,
    adminPort: 63660,
    openConsole: process.env.AGMA_PROXY_NO_OPEN !== '1',
  };
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    if (arg === '--no-open') options.openConsole = false;
    else if (arg === '--workspace') options.workspace = argv[++i];
    else if (arg === '--listen-port') options.listenPort = Number(argv[++i]);
    else if (arg === '--admin-port') options.adminPort = Number(argv[++i]);
    else throw new Error(`unknown start option: ${arg}`);
  }
  return options;
}

function ensureRuntime(options) {
  const home = defaultHome();
  const stateDir = path.join(home, 'lan-state');
  const workspace = path.resolve(options.workspace || path.join(home, 'workspace'));
  const tokenFile = path.join(home, 'codex-app-server.token');
  const configFile = path.join(home, 'proxy-config.json');

  ensurePrivateDir(home);
  ensurePrivateDir(stateDir);
  fs.mkdirSync(workspace, { recursive: true });

  if (!fs.existsSync(tokenFile)) {
    writePrivateFile(tokenFile, `${crypto.randomBytes(24).toString('hex')}\n`);
  } else {
    fs.chmodSync(tokenFile, 0o600);
  }

  if (!fs.existsSync(configFile)) {
    const config = {
      app_server: {
        url: 'ws://127.0.0.1:8767',
        token_file: tokenFile,
      },
      workspaces: [
        {
          id: 'default',
          label: path.basename(workspace) || 'Agma',
          path: workspace,
          disable_create: false,
        },
      ],
      threads: [],
    };
    writePrivateFile(configFile, `${JSON.stringify(config, null, 2)}\n`);
  } else {
    fs.chmodSync(configFile, 0o600);
  }

  return { home, stateDir, workspace, tokenFile, configFile };
}

function commandPath(command) {
  const paths = (process.env.PATH || '').split(path.delimiter);
  const names = process.platform === 'win32' ? [`${command}.exe`, command] : [command];
  for (const dir of paths) {
    for (const name of names) {
      const candidate = path.join(dir, name);
      if (fs.existsSync(candidate)) return candidate;
    }
  }
  return null;
}

async function startCodex(tokenFile) {
  if (await portOpen('127.0.0.1', 8767)) return null;
  const codex = commandPath('codex');
  if (!codex) {
    process.stderr.write('Codex CLI was not found. Proxy will start, and conversations stay unavailable until Codex App Server is running.\n');
    return null;
  }
  const child = spawn(
    codex,
    [
      'app-server',
      '--listen',
      'ws://127.0.0.1:8767',
      '--ws-auth',
      'capability-token',
      '--ws-token-file',
      tokenFile,
    ],
    { stdio: 'inherit' },
  );
  await waitForPort('127.0.0.1', 8767, 15000);
  return child;
}

function openConsole(url) {
  if (process.platform === 'darwin') spawn('open', [url], { detached: true, stdio: 'ignore' }).unref();
  else if (process.platform === 'win32') spawn('cmd', ['/c', 'start', '', url], { detached: true, stdio: 'ignore' }).unref();
  else spawn('xdg-open', [url], { detached: true, stdio: 'ignore' }).unref();
}

async function start(argv) {
  const options = parseStartArgs(argv);
  const runtime = ensureRuntime(options);
  const address = lanIPv4();
  if (!address) {
    throw new Error('No private IPv4 address found. Connect this computer to a local network and try again.');
  }
  if (await portOpen('127.0.0.1', options.adminPort)) {
    throw new Error(`Agma Proxy already appears to be running at http://127.0.0.1:${options.adminPort}/`);
  }

  const binary = vendorBinaryPath();
  if (!fs.existsSync(binary)) {
    throw new Error('Agma Proxy binary is missing. Run npm install -g agma-proxy again.');
  }

  const children = [];
  const stop = () => {
    for (const child of children) {
      if (!child.killed) child.kill('SIGTERM');
    }
  };
  process.on('SIGINT', stop);
  process.on('SIGTERM', stop);

  const codex = await startCodex(runtime.tokenFile);
  if (codex) children.push(codex);

  const proxy = spawn(
    binary,
    [
      '--listen',
      `${address}:${options.listenPort}`,
      '--admin-listen',
      `127.0.0.1:${options.adminPort}`,
      '--state-dir',
      runtime.stateDir,
      '--config',
      runtime.configFile,
    ],
    { stdio: 'inherit' },
  );
  children.push(proxy);

  await waitForPort('127.0.0.1', options.adminPort, 10000);
  const consoleURL = `http://127.0.0.1:${options.adminPort}/`;
  process.stdout.write(`Agma Proxy console: ${consoleURL}\n`);
  process.stdout.write(`Direct address: https://${address}:${options.listenPort}\n`);
  process.stdout.write(`Workspace: ${runtime.workspace}\n`);
  if (options.openConsole) openConsole(consoleURL);

  const code = await new Promise((resolve) => proxy.on('exit', resolve));
  stop();
  process.exit(code == null ? 1 : code);
}

module.exports = { start, parseStartArgs, ensureRuntime };
