import { Check, Copy } from 'lucide-react';
import { memo, useEffect, useRef, useState } from 'react';
import { Badge, type BadgeTone } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';

interface LogEntryRowProps {
  time: string;
  tag: string;
  tone: BadgeTone;
  body: string;
  copyLabel: string;
  copyText: string;
  sansBody?: boolean;
  onCopy: (text: string) => Promise<boolean>;
}

export const LogEntryRow = memo(function LogEntryRow({
  time,
  tag,
  tone,
  body,
  copyLabel,
  copyText,
  sansBody = false,
  onCopy,
}: LogEntryRowProps) {
  const [copied, setCopied] = useState(false);
  const mountedRef = useRef(true);
  const timerRef = useRef<number | null>(null);

  useEffect(
    () => () => {
      mountedRef.current = false;
      if (timerRef.current !== null) window.clearTimeout(timerRef.current);
    },
    [],
  );

  const handleCopy = () => {
    void onCopy(copyText).then((ok) => {
      if (!ok || !mountedRef.current) return;
      setCopied(true);
      if (timerRef.current !== null) window.clearTimeout(timerRef.current);
      timerRef.current = window.setTimeout(() => setCopied(false), 1200);
    });
  };

  const icon = copied ? (
    <Check className="w-3 h-3 text-st-ok-tx" />
  ) : (
    <Copy className="w-3 h-3" />
  );

  return (
    <div className="log-entry-row group px-3 py-1.5 rounded-md flex flex-col sm:flex-row sm:items-start gap-1 sm:gap-2.5 hover:bg-well-hover/70 transition-colors">
      <div className="flex items-center justify-between sm:justify-start gap-2 shrink-0 min-w-0">
        <div className="flex items-center gap-2 flex-nowrap min-w-0">
          <span className="text-quiet shrink-0 whitespace-nowrap tabular">{time}</span>
          <Badge variant="tag" size="xs" tone={tone} className="shrink-0">
            {tag}
          </Badge>
        </div>
        <Button
          size="icon-xs"
          variant="ghost"
          aria-label={copyLabel}
          onClick={handleCopy}
          className="sm:hidden h-6 w-6 shrink-0"
        >
          {icon}
        </Button>
      </div>
      <span
        className={`text-ink break-all flex-1 leading-relaxed ${sansBody ? 'font-sans text-sm' : ''}`}
      >
        {body}
      </span>
      <Button
        size="icon-xs"
        variant="ghost"
        aria-label={copyLabel}
        onClick={handleCopy}
        className="hidden sm:inline-flex h-6 w-6 opacity-50 group-hover:opacity-100"
      >
        {icon}
      </Button>
    </div>
  );
});
