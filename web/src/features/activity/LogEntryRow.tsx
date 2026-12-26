import { Copy } from 'lucide-react';
import { Badge, type BadgeTone } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';

interface LogEntryRowProps {
  time: string;
  tag: string;
  tone: BadgeTone;
  body: string;
  copyLabel: string;
  sansBody?: boolean;
  onCopy: () => void;
}

export function LogEntryRow({
  time,
  tag,
  tone,
  body,
  copyLabel,
  sansBody = false,
  onCopy,
}: LogEntryRowProps) {
  return (
    <div className="group px-3.5 sm:px-4 py-2 flex flex-col sm:flex-row sm:items-start gap-1 sm:gap-2.5 hover:bg-shell transition-colors">
      <div className="flex items-center justify-between sm:justify-start gap-2 shrink-0">
        <div className="flex items-center gap-2">
          <span className="text-quiet shrink-0">{time}</span>
          <Badge variant="tag" size="xs" tone={tone}>
            {tag}
          </Badge>
        </div>
        <Button
          size="icon-xs"
          variant="ghost"
          aria-label={copyLabel}
          tooltip={copyLabel}
          onClick={onCopy}
          className="sm:hidden h-6 w-6"
        >
          <Copy className="w-3 h-3" />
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
        tooltip={copyLabel}
        onClick={onCopy}
        className="hidden sm:inline-flex h-6 w-6 opacity-50 group-hover:opacity-100"
      >
        <Copy className="w-3 h-3" />
      </Button>
    </div>
  );
}
