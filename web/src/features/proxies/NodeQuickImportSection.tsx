import { Link2 } from 'lucide-react';
import { Button } from '@/components/ui/Button';
import { Field, Input } from '@/components/ui/Field';
import { PillChip } from '@/components/ui/PillChip';
import { NODE_PROTOCOL_TEMPLATES } from '@/features/proxies/groupYaml';

interface NodeQuickImportSectionProps {
  shareLink: string;
  onChangeShareLink: (v: string) => void;
  parsingLink: boolean;
  onParseShareLink: () => void;
  yamlText: string;
  onApplyTemplate: (tpl: string) => void;
}

export function NodeQuickImportSection({
  shareLink,
  onChangeShareLink,
  parsingLink,
  onParseShareLink,
  yamlText,
  onApplyTemplate,
}: NodeQuickImportSectionProps) {
  return (
    <>
      <Field label="分享链接解析">
        <div className="flex gap-2">
          <Input
            className="mono text-xs min-w-0 flex-1"
            value={shareLink}
            onChange={(e) => onChangeShareLink(e.target.value)}
            placeholder="粘贴 vless:// / hy2:// / vmess:// / ss:// ..."
          />
          <Button
            size="sm"
            variant="secondary"
            className="shrink-0"
            disabled={!shareLink.trim() || parsingLink}
            onClick={onParseShareLink}
          >
            <Link2 className="w-3.5 h-3.5" />
            {parsingLink ? '解析中...' : '解析'}
          </Button>
        </div>
      </Field>
      <div className="space-y-1.5">
        <div className="text-xs font-medium text-ink-2">协议模板</div>
        <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar sm:flex-wrap">
          {Object.entries(NODE_PROTOCOL_TEMPLATES).map(([key, tpl]) => (
            <PillChip
              key={key}
              tone="ink"
              className="shrink-0"
              active={yamlText === tpl}
              onClick={() => onApplyTemplate(tpl)}
            >
              {key.toUpperCase()}
            </PillChip>
          ))}
        </div>
      </div>
    </>
  );
}
