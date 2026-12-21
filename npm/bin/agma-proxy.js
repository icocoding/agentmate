#!/usr/bin/env node
'use strict';

const { spawn } = require('child_process');
const fs = require('fs');
const { vendorBinaryPath } = require('../lib');
const { install } = require('../install');
const { start } = require('../start');

async function ensureBinary() {
  const binary = vendorBinaryPath();
  if (!fs.existsSync(binary)) await install();
  if (!fs.existsSync(binary)) {
    throw new Error('Agma Proxy binary is missing. Run npm install -g agma-proxy again.');
  }
  return binary;
}

async function main() {
  const argv = process.argv.slice(2);
  if (argv.length === 0 || argv[0] === 'start') {
    await ensureBinary();
    await start(argv[0] === 'start' ? argv.slice(1) : argv);
    return;
  }

  const binary = await ensureBinary();
  const child = spawn(binary, argv, { stdio: 'inherit' });
  child.on('exit', (code, signal) => {
    if (signal) process.kill(process.pid, signal);
    else process.exit(code == null ? 1 : code);
  });
}

main().catch((error) => {
  console.error(error.message);
  process.exit(1);
});
