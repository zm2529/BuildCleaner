const fs = require('node:fs');
const path = require('node:path');
const os = require('node:os');
const https = require('node:https');
const { spawnSync } = require('node:child_process');

const pkg = JSON.parse(fs.readFileSync(path.join(__dirname, '..', 'package.json'), 'utf8'));
const version = pkg.version;
const platform = os.platform();
const arch = os.arch();
const vendorDir = path.join(__dirname, '..', 'vendor');
const archivePath = path.join(vendorDir, 'buildcleaner.tar.gz');
const binaryPath = path.join(vendorDir, 'buildcleaner');

const matrix = {
  darwin: { arm64: 'darwin_arm64', x64: 'darwin_amd64' },
  linux: { arm64: 'linux_arm64', x64: 'linux_amd64' }
};

function fail(message) {
  console.error(`[buildcleaner] ${message}`);
  process.exit(1);
}

if (!matrix[platform] || !matrix[platform][arch]) {
  fail(`unsupported platform/arch: ${platform}/${arch}`);
}

const triple = matrix[platform][arch];
const tarballName = `buildcleaner_${version}_${triple}.tar.gz`;
const explicitUrl = process.env.BUILDCLEANER_TARBALL_URL;
const baseUrl = process.env.BUILDCLEANER_RELEASE_BASE_URL || `https://github.com/zm2529/BuildCleaner/releases/download/v${version}`;
const tarballUrl = explicitUrl || `${baseUrl}/${tarballName}`;

fs.mkdirSync(vendorDir, { recursive: true });

download(tarballUrl, archivePath)
  .then(() => extractArchive(archivePath, vendorDir))
  .then(() => {
    if (!fs.existsSync(binaryPath)) {
      fail(`archive did not contain buildcleaner binary: ${tarballUrl}`);
    }
    fs.chmodSync(binaryPath, 0o755);
    fs.rmSync(archivePath, { force: true });
    console.log(`[buildcleaner] installed ${tarballName}`);
  })
  .catch((error) => fail(error.message));

function download(url, destination) {
  return new Promise((resolve, reject) => {
    const file = fs.createWriteStream(destination);
    https.get(url, (response) => {
      if (response.statusCode >= 300 && response.statusCode < 400 && response.headers.location) {
        file.close();
        fs.rmSync(destination, { force: true });
        return resolve(download(response.headers.location, destination));
      }
      if (response.statusCode !== 200) {
        file.close();
        fs.rmSync(destination, { force: true });
        return reject(new Error(`download failed: ${response.statusCode} ${url}`));
      }
      response.pipe(file);
      file.on('finish', () => file.close(resolve));
    }).on('error', (error) => {
      file.close();
      fs.rmSync(destination, { force: true });
      reject(error);
    });
  });
}

function extractArchive(archive, destination) {
  const result = spawnSync('tar', ['-xzf', archive, '-C', destination], { stdio: 'inherit' });
  if (result.error) throw result.error;
  if (result.status !== 0) throw new Error(`tar extraction failed with status ${result.status}`);
}
