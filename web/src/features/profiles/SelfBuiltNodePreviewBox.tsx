import { CheckCircle2 } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { opsApi } from '@/api/ops';
import { Badge } from '@/components/ui/Badge';
import { protocolBadgeTone, protocolLabel } from '@/lib/proxyMatcher';
import { supportsSkipCertVerify } from '@/lib/proxyYaml';
import type { ParsedNodeSummary } from '@/types/chains';

const MAX_PREVIEW_TAGS = 10;

interface SelfBuiltNodePreviewBoxProps {
  rawText: string;
  forceSkipCertVerify: boolean;
}

export function SelfBuiltNodePreviewBox({
  rawText,
  forceSkipCertVerify,
}: SelfBuiltNodePreviewBoxProps) {
  const [parsing, setParsing] = useState(false);
  const [nodes, setNodes] = useState<ParsedNodeSummary[]>([]);
  const [warnings, setWarnings] = useState<string[]>([]);
  const [error, setError] = useState('');
  const reqSeqRef = useRef(0);

  useEffect(() => {
    const text = rawText.trim();
    if (!text) {
      reqSeqRef.current += 1;
      setParsing(false);
      setNodes([]);
      setWarnings([]);
      setError('');
      return;
    }
    let cancelled = false;
    const seq = ++reqSeqRef.current;
    const timer = window.setTimeout(async () => {
      if (cancelled) return;
      setParsing(true);
      try {
        const res = await opsApi.parseShareLinks(text);
        if (cancelled || seq !== reqSeqRef.current) return;
        setNodes(res.nodes ?? []);
        setWarnings(res.warnings ?? []);
        setError('');
      } catch (err) {
        if (cancelled || seq !== reqSeqRef.current) return;
        setNodes([]);
        setWarnings([]);
        setError(err instanceof Error ? err.message : '暂未识别到有效节点');
      } finally {
        if (!cancelled && seq === reqSeqRef.current) setParsing(false);
      }
    }, 450);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [rawText]);

  if (nodes.length === 0 && !error && warnings.length === 0) return null;

  return (
    <div className="p-3.5 rounded-card bg-well space-y-2 text-xs">
      {nodes.length > 0 ? (
        <>
          <div className="flex items-center gap-1.5 text-st-ok-tx font-medium">
            <CheckCircle2 className="w-3.5 h-3.5 shrink-0" />
            <span>
              识别到 {nodes.length} 个节点{parsing ? '（更新中...）' : ''}
            </span>
          </div>
          <div className="flex flex-wrap gap-1.5">
            {nodes.slice(0, MAX_PREVIEW_TAGS).map((n, idx) => {
              const willSkip =
                Boolean(n.skipCertVerify) || (forceSkipCertVerify && supportsSkipCertVerify(n.type));
              return (
                <Badge
                  key={`${n.name}-${idx}`}
                  variant="tag"
                  size="xs"
                  tone={protocolBadgeTone(n.type)}
                  className="max-w-full"
                >
                  <span className="truncate">
                    {protocolLabel(n.type)} · {n.name}
                    {willSkip ? ' · 跳过证书' : ''}
                  </span>
                </Badge>
              );
            })}
            {nodes.length > MAX_PREVIEW_TAGS ? (
              <Badge variant="tag" size="xs" tone="mute">
                +{nodes.length - MAX_PREVIEW_TAGS}
              </Badge>
            ) : null}
          </div>
        </>
      ) : null}
      {warnings.map((w, i) => (
        <div key={i} className="text-st-warn-tx">
          {w}
        </div>
      ))}
      {error ? <div className="text-st-err-tx">{error}</div> : null}
    </div>
  );
}
