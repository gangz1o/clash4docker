#!/usr/bin/env node
import fs from 'node:fs';
import path from 'node:path';
import readline from 'node:readline/promises';
import { stdin as input, stdout as output } from 'node:process';

const ROOT = path.resolve(path.dirname(new URL(import.meta.url).pathname), '..');
const ID_RE = /^[a-z0-9][a-z0-9-]{1,48}$/;
const TEMPLATE_MAP = {
  compile: 'compile-starter',
  runtime: 'runtime-view-starter',
  notify: 'notify-starter',
};

function parseArgs(argv) {
  const args = {};
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a.startsWith('--')) {
      const key = a.slice(2);
      const val = argv[i + 1] && !argv[i + 1].startsWith('--') ? argv[++i] : 'true';
      args[key] = val;
    }
  }
  return args;
}

async function main() {
  const cli = parseArgs(process.argv.slice(2));
  const interactive = !cli.id;
  const rl = interactive ? readline.createInterface({ input, output }) : null;

  try {
    const id = (cli.id || (await rl.question('插件 ID（小写字母/数字/短横线，如 my-routing）: '))).trim();
    if (!ID_RE.test(id)) {
      console.error(`错误：插件 ID "${id}" 格式无效，必须匹配 ^[a-z0-9][a-z0-9-]{1,48}$`);
      process.exit(1);
    }

    const typeRaw = (
      cli.type ||
      (await rl.question('插件类型 [compile / runtime / notify]（默认 compile）: ')) ||
      'compile'
    )
      .trim()
      .toLowerCase();
    const templateDirName = TEMPLATE_MAP[typeRaw];
    if (!templateDirName) {
      console.error(`错误：未知类型 "${typeRaw}"，仅支持 compile / runtime / notify`);
      process.exit(1);
    }

    const name = (
      cli.name ||
      (interactive ? await rl.question(`插件显示名称（默认 ${id}）: `) : '') ||
      id
    ).trim();

    const author = (
      cli.author ||
      (interactive ? await rl.question('作者名（默认 community）: ') : '') ||
      'community'
    ).trim();

    const authorUrl = (
      cli['author-url'] ||
      (interactive ? await rl.question(`作者主页（默认 https://github.com/${author}）: `) : '') ||
      `https://github.com/${author}`
    ).trim();

    const destDir = path.join(ROOT, 'plugins', id);
    if (fs.existsSync(destDir)) {
      console.error(`错误：目录已存在 ${destDir}`);
      process.exit(1);
    }

    const srcDir = path.join(ROOT, 'templates', templateDirName);
    fs.mkdirSync(destDir, { recursive: true });

    const replacements = {
      __PLUGIN_ID__: id,
      __PLUGIN_NAME__: name,
      __AUTHOR__: author,
      __AUTHOR_URL__: authorUrl,
    };

    for (const file of fs.readdirSync(srcDir)) {
      let content = fs.readFileSync(path.join(srcDir, file), 'utf8');
      for (const [k, v] of Object.entries(replacements)) {
        content = content.split(k).join(v);
      }
      fs.writeFileSync(path.join(destDir, file), content, 'utf8');
    }

    console.log(`\n✅ 已生成插件骨架：plugins/${id}/ (模板: ${templateDirName})`);
    console.log('\n下一步：');
    console.log(`  1. 编辑 plugins/${id}/plugin.json 与 plugins/${id}/main.js`);
    console.log(`  2. 本地沙箱试跑：npm run test:plugin -- ${id}`);
    console.log(`  3. 全量规范校验：npm run check`);
  } finally {
    rl?.close();
  }
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
