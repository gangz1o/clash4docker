import type { KeyboardEvent } from 'react';
import { ApiError } from '@/api/http';

export interface ScriptTemplate {
  id: string;
  label: string;
  description: string;
  content: string;
}

export const DEFAULT_SCRIPT_TEMPLATE = `// 兼容 Clash Verge Rev / Mihomo Party 扩展脚本入口
function main(config, profileName) {
  return config;
}
`;

const REGION_ROUTING_SCRIPT = `// 全地区自动分组 + 主流分流模板（自动跳过空地区，零空组报错）
const INVALID_NODE_RE = /剩余|到期|官网|流量|重置|过期|套餐|频道|群组|通知|维护/i;

const REGION_RULES = [
  { name: "🇭🇰 香港", regex: /🇭🇰|香港|港|HK|Hong\\s?Kong/i },
  { name: "🇹🇼 台湾", regex: /🇹🇼|台湾|台|新北|彰化|TW|Taiwan/i },
  { name: "🇯🇵 日本", regex: /🇯🇵|日本|东京|大阪|埼玉|泉日|JP|Japan/i },
  { name: "🇸🇬 新加坡", regex: /🇸🇬|新加坡|狮城|坡|SG|Singapore/i },
  { name: "🇰🇷 韩国", regex: /🇰🇷|韩国|首尔|韩|KR|Korea/i },
  { name: "🇺🇸 美国", regex: /🇺🇸|美国|美|洛杉矶|硅谷|西雅图|圣何塞|芝加哥|达拉斯|凤凰城|US|United\\s?States/i },
  { name: "🇬🇧 英国", regex: /🇬🇧|英国|伦敦|英|UK|Britain/i },
  { name: "🇩🇪 德国", regex: /🇩🇪|德国|法兰克福|德|DE|Germany/i },
  { name: "🇫🇷 法国", regex: /🇫🇷|法国|巴黎|FR|France/i },
  { name: "🇳🇱 荷兰", regex: /🇳🇱|荷兰|阿姆斯特丹|NL|Netherlands/i },
  { name: "🇮🇳 印度", regex: /🇮🇳|印度|孟买|IN|India/i },
  { name: "🇹🇷 土耳其", regex: /🇹🇷|土耳其|TR|Turkey/i },
];

const TEST_URL = "https://www.gstatic.com/generate_204";

function main(config, profileName) {
  const rawProxies = Array.isArray(config.proxies) ? config.proxies : [];
  const proxies = rawProxies.filter((p) => p && p.name && !INVALID_NODE_RE.test(p.name));
  if (proxies.length === 0) {
    console.warn("未识别到有效内联节点，保留原始分组与规则");
    return config;
  }
  for (const p of proxies) {
    p.udp = true;
  }
  config.proxies = proxies;

  const allNames = proxies.map((p) => p.name);
  const regionGroups = [];
  const matchedSet = new Set();

  for (const r of REGION_RULES) {
    const names = proxies.filter((p) => r.regex.test(p.name)).map((p) => p.name);
    if (names.length === 0) continue;
    names.forEach((n) => matchedSet.add(n));
    regionGroups.push({
      name: r.name,
      type: "url-test",
      url: TEST_URL,
      interval: 300,
      tolerance: 50,
      proxies: names,
    });
  }

  const otherNames = allNames.filter((n) => !matchedSet.has(n));
  if (otherNames.length > 0) {
    regionGroups.push({
      name: "🌐 其他地区",
      type: "select",
      proxies: otherNames,
    });
  }

  const regionNames = regionGroups.map((g) => g.name);
  const aiPreferred = regionNames.filter((n) => !n.includes("香港"));
  const aiChoices = [...(aiPreferred.length > 0 ? aiPreferred : regionNames), "🚀 节点选择"];

  config["proxy-groups"] = [
    { name: "🚀 节点选择", type: "select", proxies: ["♻️ 自动选择", ...regionNames, "DIRECT"] },
    { name: "♻️ 自动选择", type: "url-test", url: TEST_URL, interval: 300, tolerance: 50, proxies: allNames },
    { name: "🤖 AI 服务", type: "select", proxies: aiChoices },
    { name: "🎬 流媒体", type: "select", proxies: ["🚀 节点选择", ...regionNames, "DIRECT"] },
    { name: "💬 Telegram", type: "select", proxies: ["🚀 节点选择", ...regionNames] },
    ...regionGroups,
  ];

  config.rules = [
    "IP-CIDR,127.0.0.0/8,DIRECT,no-resolve",
    "IP-CIDR,10.0.0.0/8,DIRECT,no-resolve",
    "IP-CIDR,172.16.0.0/12,DIRECT,no-resolve",
    "IP-CIDR,192.168.0.0/16,DIRECT,no-resolve",
    "GEOIP,LAN,DIRECT,no-resolve",
    "GEOSITE,openai,🤖 AI 服务",
    "GEOSITE,anthropic,🤖 AI 服务",
    "GEOSITE,google-gemini,🤖 AI 服务",
    "GEOSITE,netflix,🎬 流媒体",
    "GEOSITE,youtube,🎬 流媒体",
    "GEOSITE,disney,🎬 流媒体",
    "GEOSITE,spotify,🎬 流媒体",
    "GEOSITE,telegram,💬 Telegram",
    "GEOIP,telegram,💬 Telegram,no-resolve",
    "GEOSITE,cn,DIRECT",
    "GEOIP,CN,DIRECT,no-resolve",
    "MATCH,🚀 节点选择",
  ];

  console.log(\`[\${profileName || "profile"}] 已整理 \${proxies.length} 个有效节点，生成 \${regionGroups.length} 个地区分组\`);
  return config;
}
`;

const CLEAN_NODES_SCRIPT = `// 保留原有分组结构，仅清洗无效信息节点 / 高倍率节点，并批量开启 UDP
const EXCLUDE_RE = /剩余|到期|官网|流量|重置|过期|套餐|频道|([3-9]|\\d{2,})\\s*[xX倍]/i;

function main(config, profileName) {
  const rawProxies = Array.isArray(config.proxies) ? config.proxies : [];
  const removed = new Set();
  const kept = [];

  for (const p of rawProxies) {
    if (!p || !p.name) continue;
    if (EXCLUDE_RE.test(p.name)) {
      removed.add(p.name);
      continue;
    }
    p.udp = true;
    kept.push(p);
  }

  if (kept.length > 0) {
    config.proxies = kept;
    if (Array.isArray(config["proxy-groups"])) {
      for (const g of config["proxy-groups"]) {
        if (!Array.isArray(g.proxies)) continue;
        g.proxies = g.proxies.filter((name) => !removed.has(name));
        if (g.proxies.length === 0 && (!Array.isArray(g.use) || g.use.length === 0) && !g["include-all"]) {
          g.proxies = ["DIRECT"];
        }
      }
    }
  }

  console.log(\`[\${profileName || "profile"}] 保留 \${kept.length} 个节点，过滤 \${removed.size} 个无效/高倍率节点\`);
  return config;
}
`;

export const SCRIPT_TEMPLATES: ScriptTemplate[] = [
  {
    id: 'region-routing',
    label: '全地区自动分组 + 主流分流',
    description: '按地区正则动态建组（自动跳过空地区），同时重建 AI / 流媒体 / Telegram / 国内直连规则',
    content: REGION_ROUTING_SCRIPT,
  },
  {
    id: 'clean-nodes',
    label: '节点清洗 + 开启 UDP',
    description: '剔除剩余流量/到期提示及 3x 以上高倍率节点，保留原有策略组并自动清理悬空引用',
    content: CLEAN_NODES_SCRIPT,
  },
  {
    id: 'minimal',
    label: '重置为最小模板',
    description: '恢复为空白 function main(config, profileName) 骨架',
    content: DEFAULT_SCRIPT_TEMPLATE,
  },
];

export function validateScriptOverride(script: string): string[] {
  const warnings: string[] = [];
  const trimmed = script.trim();
  if (!trimmed) return warnings;

  const hasMain =
    /\bfunction\s+main\s*\(/.test(trimmed) ||
    /\b(?:const|let|var)\s+main\s*=/.test(trimmed);
  if (!hasMain) {
    warnings.push('未检测到 main(config, profileName) 函数定义，执行时将无法找到入口函数');
  }
  if (!/\breturn\b/.test(trimmed)) {
    warnings.push('未检测到 return 语句，请确认 main() 最终返回了 config 对象');
  }
  return warnings;
}

export function extractScriptLogsFromError(err: unknown): string[] {
  if (!(err instanceof ApiError) || typeof err.payload !== 'object' || err.payload === null) {
    return [];
  }
  const raw = (err.payload as { scriptLogs?: unknown }).scriptLogs;
  return Array.isArray(raw) ? raw.filter((x): x is string => typeof x === 'string') : [];
}

export function handleCodeTabIndent(
  e: KeyboardEvent<HTMLTextAreaElement>,
  value: string,
  onChange: (next: string) => void,
): void {
  if (e.key !== 'Tab') return;
  e.preventDefault();
  const el = e.currentTarget;
  const start = el.selectionStart;
  const end = el.selectionEnd;
  if (e.shiftKey) {
    const lineStart = value.lastIndexOf('\n', start - 1) + 1;
    if (value.slice(lineStart, lineStart + 2) === '  ') {
      onChange(value.slice(0, lineStart) + value.slice(lineStart + 2));
      window.requestAnimationFrame(() => {
        el.selectionStart = Math.max(lineStart, start - 2);
        el.selectionEnd = Math.max(lineStart, end - 2);
      });
    }
    return;
  }
  onChange(`${value.slice(0, start)}  ${value.slice(end)}`);
  window.requestAnimationFrame(() => {
    el.selectionStart = start + 2;
    el.selectionEnd = start + 2;
  });
}
