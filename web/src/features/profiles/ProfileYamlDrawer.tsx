import { Check, Copy, Download, Loader2 } from 'lucide-react';
import { useEffect, useState } from 'react';
import { glashApi } from '@/api/glash';
import { Button } from '@/components/ui/Button';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { useToast } from '@/context/ToastContext';
import { copyToClipboard } from '@/lib/theme';
import type { Profile } from '@/types/glash';

interface ProfileYamlDrawerProps {
  profile: Profile | null;
  onClose: () => void;
}

export function ProfileYamlDrawer({ profile, onClose }: ProfileYamlDrawerProps) {
  const { push } = useToast();
  const [content, setContent] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    if (!profile) return;
    let cancelled = false;
    setLoading(true);
    setError('');
    setContent('');
    void glashApi
      .getProfileContent(profile.id)
      .then((res) => {
        if (!cancelled) setContent(res.content);
      })
      .catch((err) => {
        if (!cancelled) setError(err instanceof Error ? err.message : '读取配置内容失败');
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [profile]);

  const handleCopy = async () => {
    if (!content) return;
    const ok = await copyToClipboard(content);
    if (ok) {
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1400);
      push('ok', '已复制 YAML 内容');
    } else {
      push('err', '复制失败');
    }
  };

  const handleDownload = () => {
    if (!profile || !content) return;
    const blob = new Blob([content], { type: 'text/yaml;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    const safeName = (profile.name || profile.id).replace(/[\\/:*?"<>|]/g, '_');
    a.href = url;
    a.download = `${safeName}.yaml`;
    a.click();
    URL.revokeObjectURL(url);
    push('ok', `已导出 ${safeName}.yaml`);
  };

  return (
    <InspectorDrawer
      open={Boolean(profile)}
      title={profile ? `原始 YAML：${profile.name}` : '原始 YAML'}
      subtitle="查看、复制或导出此配置源保存的原始 YAML 内容"
      onClose={onClose}
      footer={
        <>
          <Button size="sm" variant="secondary" disabled={!content} onClick={() => void handleCopy()}>
            {copied ? <Check className="w-3.5 h-3.5 text-st-ok-tx" /> : <Copy className="w-3.5 h-3.5" />}
            {copied ? '已复制' : '复制全文'}
          </Button>
          <Button size="sm" variant="primary" disabled={!content} onClick={handleDownload}>
            <Download className="w-3.5 h-3.5" />
            导出 .yaml
          </Button>
          <Button size="sm" variant="ghost" onClick={onClose}>
            关闭
          </Button>
        </>
      }
    >
      {loading ? (
        <div className="p-8 rounded-card bg-well text-center text-sm text-quiet flex items-center justify-center gap-2">
          <Loader2 className="w-4 h-4 animate-spin" />
          正在读取配置内容...
        </div>
      ) : error ? (
        <div className="p-3.5 rounded-card bg-st-err-bg text-st-err-tx border border-st-err-bd text-sm">
          {error}
        </div>
      ) : (
        <pre className="m-0 p-3 rounded-md bg-well text-xs mono overflow-x-auto max-h-[70vh] text-ink whitespace-pre">
          {content || '# 空配置'}
        </pre>
      )}
    </InspectorDrawer>
  );
}
