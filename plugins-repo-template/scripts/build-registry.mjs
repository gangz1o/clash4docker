#!/usr/bin/env node
import crypto from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';

const ROOT = path.resolve(path.dirname(new URL(import.meta.url).pathname), '..');
const PLUGINS_DIR = path.join(ROOT, 'plugins');
const REGISTRY_PATH = path.join(ROOT, 'registry.json');
const CHECK_ONLY = process.argv.includes('--check');

const ID_RE = /^[a-z0-9][a-z0-9-]{1,48}$/;
const VALID_CAPS = new Set(['compile', 'cron', 'action', 'notify', 'view']);
const VALID_PERMS = new Set([
  'storage',
  'notify',
  'mihomo:read',
  'mihomo:select',
  'http',
  'http:lan',
  'proxy_http',
  'config:add_proxies',
]);

function computeBundleSHA256(manifestRaw, mainJS) {
  const h = crypto.createHash('sha256');
  h.update('plugin.json\n');
  h.update(manifestRaw);
  h.update('\nmain.js\n');
  h.update(mainJS);
  return h.digest('hex');
}

function fail(msg) {
  console.error(`ERROR: ${msg}`);
  process.exitCode = 1;
}

if (!fs.existsSync(PLUGINS_DIR)) {
  fail(`Missing plugins directory: ${PLUGINS_DIR}`);
  process.exit(1);
}

const dirs = fs
  .readdirSync(PLUGINS_DIR, { withFileTypes: true })
  .filter((d) => d.isDirectory() && !d.name.startsWith('.'))
  .map((d) => d.name)
  .sort();

const entries = [];

for (const dirName of dirs) {
  if (!ID_RE.test(dirName)) {
    fail(`Invalid plugin directory ID "${dirName}"`);
    continue;
  }
  const dir = path.join(PLUGINS_DIR, dirName);
  const manifestPath = path.join(dir, 'plugin.json');
  const mainPath = path.join(dir, 'main.js');

  if (!fs.existsSync(manifestPath) || !fs.existsSync(mainPath)) {
    fail(`Plugin "${dirName}" must contain both plugin.json and main.js`);
    continue;
  }

  const manifestRaw = fs.readFileSync(manifestPath);
  const mainJS = fs.readFileSync(mainPath);
  if (manifestRaw.length > 64 * 1024) fail(`Plugin "${dirName}" plugin.json exceeds 64KB`);
  if (mainJS.length > 512 * 1024) fail(`Plugin "${dirName}" main.js exceeds 512KB`);

  let manifest;
  try {
    manifest = JSON.parse(manifestRaw.toString('utf8'));
  } catch (err) {
    fail(`Plugin "${dirName}" invalid JSON in plugin.json: ${err.message}`);
    continue;
  }

  if (manifest.id !== dirName) fail(`Plugin "${dirName}" manifest.id "${manifest.id}" must match folder name`);
  if (!manifest.name || !manifest.version || !manifest.author) {
    fail(`Plugin "${dirName}" missing required name/version/author`);
  }
  if (!Array.isArray(manifest.capabilities) || manifest.capabilities.length === 0) {
    fail(`Plugin "${dirName}" must declare at least one capability`);
  } else {
    for (const c of manifest.capabilities) {
      if (!VALID_CAPS.has(c)) fail(`Plugin "${dirName}" unknown capability "${c}"`);
    }
  }
  for (const p of manifest.permissions ?? []) {
    if (!VALID_PERMS.has(p)) fail(`Plugin "${dirName}" unknown permission "${p}"`);
  }
  if (manifest.history && !Object.prototype.hasOwnProperty.call(manifest.history, manifest.version)) {
    fail(`Plugin "${dirName}" history must include current version "${manifest.version}"`);
  }

  // JS syntax validation via Node vm.Script
  try {
    new vm.Script(mainJS.toString('utf8'), { filename: `${dirName}/main.js` });
  } catch (err) {
    fail(`Plugin "${dirName}" main.js syntax error: ${err.message}`);
    continue;
  }

  let iconRel = '';
  if (manifest.icon) {
    if (/^https?:\/\//i.test(manifest.icon)) {
      iconRel = manifest.icon;
    } else {
      const candidate = manifest.icon.includes('/') ? manifest.icon : `plugins/${dirName}/${manifest.icon}`;
      const absIcon = path.join(ROOT, candidate);
      if (!fs.existsSync(absIcon)) {
        fail(`Plugin "${dirName}" icon not found: ${candidate}`);
      } else if (fs.statSync(absIcon).size > 128 * 1024) {
        fail(`Plugin "${dirName}" icon exceeds 128KB`);
      }
      iconRel = candidate;
    }
  }

  const readmeRel = fs.existsSync(path.join(dir, 'README.md')) ? `plugins/${dirName}/README.md` : '';
  const mtime = new Date(
    Math.max(fs.statSync(manifestPath).mtimeMs, fs.statSync(mainPath).mtimeMs),
  ).toISOString();

  entries.push({
    ...manifest,
    mainPath: `plugins/${dirName}/main.js`,
    ...(readmeRel ? { readmePath: readmeRel } : {}),
    ...(iconRel ? { iconPath: iconRel } : {}),
    sha256: computeBundleSHA256(manifestRaw, mainJS),
    updatedAt: mtime,
  });
}

if (process.exitCode) {
  process.exit(process.exitCode);
}

const registryDoc = {
  schemaVersion: 1,
  repoName: 'Glash 官方插件仓',
  description: 'Glash 官方精选与社区共创插件仓库，自动经 CI 校验与 SHA256 哈希签名',
  updatedAt: new Date().toISOString(),
  plugins: entries,
};

if (CHECK_ONLY) {
  console.log(`Validated ${entries.length} plugins successfully.`);
} else {
  fs.writeFileSync(REGISTRY_PATH, `${JSON.stringify(registryDoc, null, 2)}\n`, 'utf8');
  console.log(`Generated registry.json with ${entries.length} plugins.`);
}
