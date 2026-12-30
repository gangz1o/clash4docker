import { Copy, Sparkles, Terminal } from 'lucide-react';
import { useMemo, useState } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { Input } from '@/components/ui/Field';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
import {
  MCP_EXAMPLE_PROMPTS,
  MCP_SNIPPET_OPTIONS,
  buildClientJsonSnippet,
  buildUniversalAgentPrompt,
  resolveCandidateEndpoints,
  type McpSnippetMode,
} from '@/features/settings/mcpSnippets';
import { copyToClipboard } from '@/lib/theme';
import type { MCPSettings } from '@/types/ops';

interface McpClientConnectCardProps {
  mcp: MCPSettings;
  savedMcp: MCPSettings;
  suggestedEndpoints?: string[];
}

export function McpClientConnectCard({
  mcp,
  savedMcp,
  suggestedEndpoints,
}: McpClientConnectCardProps) {
  const { overview } = useAppSession();
  const { push } = useToast();
  const [snippetMode, setSnippetMode] = useState<McpSnippetMode>('prompt');
  const [customEndpoint, setCustomEndpoint] = useState('');

  const candidates = useMemo(
    () =>
      resolveCandidateEndpoints(
        suggestedEndpoints,
        overview?.diagnostics?.network?.hostIps,
        overview?.diagnostics?.network?.networkMode,
      ),
    [suggestedEndpoints, overview?.diagnostics?.network?.hostIps, overview?.diagnostics?.network?.networkMode],
  );

  const endpointUrl = useMemo(() => {
    if (customEndpoint.trim()) return customEndpoint.trim();
    return candidates[0] ?? 'http://127.0.0.1:9090/mcp';
  }, [customEndpoint, candidates]);

  const displayToken = (savedMcp.token || mcp.token || '<请先开启并保存，将自动生成 Token>').trim();

  const snippetText = useMemo(() => {
    if (snippetMode === 'prompt') {
      return buildUniversalAgentPrompt(endpointUrl, displayToken, mcp.accessMode);
    }
    return buildClientJsonSnippet(snippetMode, endpointUrl, displayToken);
  }, [snippetMode, endpointUrl, displayToken, mcp.accessMode]);

  const handleCopy = async (text: string, label: string) => {
    const ok = await copyToClipboard(text);
    push(ok ? 'ok' : 'err', ok ? `已复制${label}` : '复制失败');
  };

  return (
    <Card>
      <CardHeader
        title="客户端接入"
        actions={
          <Button size="xs" variant="secondary" onClick={() => void handleCopy(endpointUrl, '端点 URL')}>
            <Copy className="w-3.5 h-3.5" />
            复制端点
          </Button>
        }
      />

      <div className="space-y-3">
        <div className="space-y-2">
          <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar sm:flex-wrap">
            <span className="text-xs text-quiet whitespace-nowrap shrink-0">端点：</span>
            {candidates.map((ep) => (
              <Badge
                key={ep}
                tone={endpointUrl === ep ? 'brand' : 'mute'}
                variant="tag"
                className="max-w-full whitespace-nowrap shrink-0"
                onClick={() => setCustomEndpoint(ep)}
              >
                <span className="truncate">{ep}</span>
              </Badge>
            ))}
          </div>
          <Input
            value={endpointUrl}
            onChange={(e) => setCustomEndpoint(e.target.value)}
            placeholder="自定义反代或 Tailscale 端点"
          />
        </div>

        <SegmentedControl options={MCP_SNIPPET_OPTIONS} value={snippetMode} onChange={setSnippetMode} soft />

        <div className="rounded-card bg-well p-3.5 space-y-2.5 min-w-0">
          <div className="flex items-center justify-between gap-2 min-w-0">
            <span className="inline-flex items-center gap-1.5 text-xs text-quiet mono min-w-0 flex-1">
              <Terminal className="w-3.5 h-3.5 shrink-0" />
              <span className="truncate">
                {snippetMode === 'prompt' ? '发送给任意 AI 客户端' : endpointUrl}
              </span>
            </span>
            <Button
              size="xs"
              variant="primary"
              className="shrink-0"
              onClick={() =>
                void handleCopy(
                  snippetText,
                  snippetMode === 'prompt' ? '接入 Prompt' : '配置 JSON',
                )
              }
            >
              <Copy className="w-3.5 h-3.5" />
              {snippetMode === 'prompt' ? '复制 Prompt' : '复制 JSON'}
            </Button>
          </div>
          <pre className="m-0 text-xs mono text-ink overflow-x-auto whitespace-pre-wrap break-words leading-relaxed">
            {snippetText}
          </pre>
        </div>

        <div className="space-y-1.5">
          <div className="text-xs font-medium text-ink-2 flex items-center gap-1.5">
            <Sparkles className="w-3.5 h-3.5 text-brand" />
            示例指令（点击复制）
          </div>
          <div className="flex flex-wrap gap-1.5">
            {MCP_EXAMPLE_PROMPTS.map((prompt) => (
              <button
                key={prompt}
                type="button"
                onClick={() => void handleCopy(prompt, '示例指令')}
                className="max-w-full text-left rounded-md bg-st-ai-bg text-st-ai-tx hover:opacity-85 px-2.5 py-1.5 text-xs leading-snug break-words cursor-pointer transition-opacity"
              >
                “{prompt}”
              </button>
            ))}
          </div>
        </div>
      </div>
    </Card>
  );
}
