#!/usr/bin/env node
const { spawnSync } = require('node:child_process');
const fs = require('node:fs');
const path = require('node:path');

const binaryPath = path.join(__dirname, '..', 'vendor', 'buildcleaner');

if (!fs.existsSync(binaryPath)) {
  console.error('buildcleaner binary is not installed. Reinstall the package or run npm rebuild buildcleaner.');
  process.exit(1);
}

const result = spawnSync(binaryPath, process.argv.slice(2), { stdio: 'inherit' });
if (result.error) {
  console.error(result.error.message);
  process.exit(1);
}
process.exit(result.status ?? 0);
