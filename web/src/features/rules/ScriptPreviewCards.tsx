import { Terminal } from 'lucide-react';
import { Card, CardHeader } from '@/components/ui/Card';

interface ScriptPreviewCardsProps {
  scriptLogs: string[];
  previewYaml: string;
}

export function ScriptPreviewCards({ scriptLogs, previewYaml }: ScriptPreviewCardsProps) {
  return (
    <>
      {scriptLogs.length > 0 ? (
        <Card>
          <CardHeader
            title="控制台输出"
            actions={<Terminal className="w-4 h-4 text-quiet" />}
          />
          <pre className="m-0 p-3.5 rounded-card bg-well text-xs mono overflow-x-auto max-h-52 text-ink">
            {scriptLogs.join('\n')}
          </pre>
        </Card>
      ) : null}

      {previewYaml ? (
        <Card>
          <CardHeader title="编译预览" />
          <pre className="m-0 p-3.5 rounded-card bg-well text-xs mono overflow-x-auto max-h-96 text-ink">
            {previewYaml}
          </pre>
        </Card>
      ) : null}
    </>
  );
}
