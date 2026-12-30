import type { DiagnosticsReport } from '@/types/glash';

export const RULE_TYPE_PLACEHOLDERS: Record<string, string> = {
  'DOMAIN-SUFFIX': 'openai.com',
  DOMAIN: 'api.openai.com',
  'DOMAIN-KEYWORD': 'openai',
  'DOMAIN-REGEX': '^.*\\.example\\.com$',
  'IP-CIDR': '192.168.0.0/16',
  'IP-CIDR6': '2001:db8::/32',
  'IP-ASN': '13335（纯数字 ASN，如 Cloudflare）',
  'SRC-IP-CIDR': '192.168.1.50/32',
  'DST-PORT': '443 或 8000-9000 / 80/443',
  'SRC-PORT': '6881 或 51413',
  'PROCESS-NAME': 'qbittorrent',
  GEOIP: 'CN / LAN / US / telegram',
  GEOSITE: 'cn / openai / netflix',
};

export function getRulePayloadPlaceholder(type: string): string {
  return RULE_TYPE_PLACEHOLDERS[type.toUpperCase()] ?? 'example.com / 192.168.1.50/32 / 6881';
}

export function normalizeRulePayload(type: string, rawPayload: string): string {
  const trimmed = rawPayload.trim();
  const upper = type.trim().toUpperCase();
  if (upper === 'IP-ASN' || upper === 'SRC-IP-ASN') {
    if (/^as\d+$/i.test(trimmed)) {
      return trimmed.slice(2);
    }
  }
  return trimmed;
}

export function validateRulePayload(type: string, payload: string): string | null {
  const upper = type.trim().toUpperCase();
  if (upper === 'IP-ASN' || upper === 'SRC-IP-ASN') {
    if (!/^\d+$/.test(payload)) {
      return `${upper} 请输入纯数字 ASN 编号（例如 13335，输入 AS13335 也会自动去除前缀）`;
    }
  }
  return null;
}

export interface RuleTypeHint {
  tone: 'info' | 'warn';
  text: string;
}

export function getRuleTypeHint(type: string, diagnostics?: DiagnosticsReport): RuleTypeHint | null {
  const upper = type.trim().toUpperCase();
  const net = diagnostics?.network;
  const geo = diagnostics?.geodata;

  switch (upper) {
    case 'IP-ASN':
      if (geo && geo.asnMmdb === false) {
        return {
          tone: 'warn',
          text: '当前尚未下载 ASN.mmdb；点击「保存」时将自动通过代理/镜像按需补全，也可先在总览点击「更新 GeoData」。输入纯数字 ASN（如 13335）。',
        };
      }
      return {
        tone: 'info',
        text: '按目标 IP 所属自治系统号匹配（如 Cloudflare 为 13335），建议勾选 no-resolve 避免对域名额外触发本地 DNS 解析。',
      };
    case 'PROCESS-NAME':
      if (net?.inContainer && !net.hostPid) {
        return {
          tone: 'warn',
          text: '当前运行在独立 PID 命名空间的 Docker 容器内，无法识别宿主机或局域网其他设备的进程；如需匹配宿主机进程，请使用 network_mode: host + pid: host（跨设备流量无法按进程名匹配）。',
        };
      }
      return {
        tone: 'info',
        text: '仅对与 Mihomo 运行在同一台设备本机发起的进程生效（局域网其他设备转发来的流量无法识别进程名）；保存时已自动跳过 find-process-mode: off。',
      };
    case 'SRC-IP-CIDR':
    case 'SRC-PORT':
      if (net?.networkMode === 'bridge') {
        return {
          tone: 'warn',
          text: '当前处于 Docker Bridge 网络模式，局域网设备经端口映射进入容器后源 IP/源端口常被 NAT 改写；如需按局域网设备精准分流，建议改用 network_mode: host。',
        };
      }
      return null;
    case 'GEOSITE':
      if (geo && !geo.geositeDat) {
        return {
          tone: 'warn',
          text: '当前配置目录缺少 geosite.dat（如梅林精简模式）；点击「保存」时将自动按需补全下载。',
        };
      }
      return null;
    case 'IP-CIDR6':
      return {
        tone: 'info',
        text: '匹配 IPv6 目标网段；请确认在「设置 → 常规 / DNS」已开启 IPv6 且宿主机网络支持 IPv6。',
      };
    default:
      return null;
  }
}
