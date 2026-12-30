import type { MCPAccessMode } from '@/types/ops';

export type McpSnippetMode = 'prompt' | 'http' | 'stdio';

export const MCP_SNIPPET_OPTIONS: { value: McpSnippetMode; label: string }[] = [
  { value: 'prompt', label: '通用接入 Prompt' },
  { value: 'http', label: 'HTTP JSON' },
  { value: 'stdio', label: 'Stdio (mcp-remote)' },
];

export const MCP_EXAMPLE_PROMPTS = [
  '把 m-team.cc、hdsky.me 这几个 PT 站设成直连',
  '帮我配一套小白用的低内存分流规则并验证生效',
  '为什么 claude.ai 报 403，帮我全面体检一下出口与 DNS',
  '帮我拉取 MetaCubeX 去广告规则集并生效',
];

function accessModeLabel(mode: MCPAccessMode): string {
  if (mode === 'readonly') return '只读诊断（readonly）';
  if (mode === 'full') return '完全控制（full）';
  return '标准运维（standard）';
}

export function isLoopbackHostname(hostname: string): boolean {
  const h = hostname.trim().toLowerCase();
  return h === 'localhost' || h === '127.0.0.1' || h === '::1' || h === '[::1]';
}

export function resolveCandidateEndpoints(
  suggestedFromServer: string[] | undefined,
  hostIps: string[] | undefined,
  networkMode?: string,
): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  const add = (raw: string) => {
    const clean = raw.trim();
    if (!clean || seen.has(clean)) return;
    seen.add(clean);
    out.push(clean);
  };

  for (const ep of suggestedFromServer ?? []) {
    add(ep);
  }

  if (typeof window !== 'undefined') {
    const originEp = `${window.location.origin}/mcp`;
    const port = window.location.port || (window.location.protocol === 'https:' ? '' : '9090');
    const lanList =
      networkMode === 'bridge'
        ? []
        : (hostIps ?? [])
            .map((ip) => ip.trim())
            .filter(Boolean)
            .map((ip) => {
              const host = ip.includes(':') ? `[${ip}]` : ip;
              return port ? `http://${host}:${port}/mcp` : `http://${host}/mcp`;
            });

    if (isLoopbackHostname(window.location.hostname) && lanList.length > 0) {
      lanList.forEach(add);
      add(originEp);
    } else {
      add(originEp);
      lanList.forEach(add);
    }
  }

  return out;
}

export function buildUniversalAgentPrompt(
  endpointUrl: string,
  token: string,
  accessMode: MCPAccessMode,
): string {
  return `请帮我把我的 Glash（Mihomo/Clash 代理控制中心）内置 MCP 服务接入到你当前所在的 AI 客户端中，完成后做一次连通性验收。

连接信息（已自动填入）：
- 服务名称：glash
- 协议类型：Streamable HTTP（远程 MCP）
- 端点 URL：${endpointUrl}
- 鉴权请求头：Authorization: Bearer ${token}
- 当前权限档位：${accessModeLabel(accessMode)}

请按以下步骤执行：
1. 自动识别你当前运行的客户端环境（如 WorkBuddy、Claude Code、Cursor、Antigravity、OpenClaw、Codex、Windsurf、Cline、Claude Desktop、Cherry Studio 等），定位对应的 MCP 配置文件或注册命令（不要改动其他已有 MCP 配置）。
2. 优先配置原生 Streamable HTTP 远程 MCP（url + Authorization Bearer Header）：
   - 例如 Claude Code 可执行：claude mcp add --transport http glash "${endpointUrl}" --header "Authorization: Bearer ${token}"
   - JSON 配置类客户端写入 mcpServers.glash = { "url": "${endpointUrl}", "headers": { "Authorization": "Bearer ${token}" } }
   - 仅当当前客户端不支持远程 HTTP MCP、只支持 stdio 时，再回退为 command: "npx", args: ["-y", "mcp-remote", "${endpointUrl}", "--header", "Authorization: Bearer ${token}"]。
   - 若你处于无权直接修改配置文件的纯图形界面客户端，请直接告诉我针对当前客户端的精确粘贴步骤。
3. 完成配置（或等我重载 MCP）后，调用 glash_get_overview 与 glash_list_groups 验证连通，用通俗中文向我汇报：
   - Glash 版本、Mihomo 运行状态与当前监听端口；
   - 当前所有可用策略组及选中节点；
   - 接着问我第一步想做什么（例如：配置 PT 站点直连/低倍率、生成小白分流规则、拉取开源规则集、或排查网络与 AI 403 问题）。`;
}

export function buildClientJsonSnippet(
  mode: 'http' | 'stdio',
  endpointUrl: string,
  token: string,
): string {
  if (mode === 'stdio') {
    return JSON.stringify(
      {
        mcpServers: {
          glash: {
            command: 'npx',
            args: [
              '-y',
              'mcp-remote',
              endpointUrl,
              '--header',
              `Authorization: Bearer ${token}`,
            ],
          },
        },
      },
      null,
      2,
    );
  }
  return JSON.stringify(
    {
      mcpServers: {
        glash: {
          url: endpointUrl,
          headers: {
            Authorization: `Bearer ${token}`,
          },
        },
      },
    },
    null,
    2,
  );
}
