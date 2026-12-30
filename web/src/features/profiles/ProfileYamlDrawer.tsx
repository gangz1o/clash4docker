import { Check, Copy, Download, Loader2 } from 'lucide-react';
import { useEffect, useState } from 'react';
import { glashApi } from '@/api/glash';
import { Button } from '@/components/ui/Button';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { useToast } from '@/context/ToastContext';
import { useCopyFeedback } from '@/hooks/useCopyFeedback';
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
  const { copied, copy, reset: resetCopy } = useCopyFeedback(1400);

  useEffect(() => {
    if (!profile) {
      setContent('');
      setError('');
      setLoading(false);
      resetCopy();
      return;
    }
    const ctrl = new AbortController();
    setLoading(true);
    setError('');
    setContent('');
    void glashApi
      .getProfileContent(profile.id, ctrl.signal)
      .then((res) => {
        if (!ctrl.signal.aborted) setContent(res.content);
      })
      .catch((err) => {
        if (!ctrl.signal.aborted) {
          setError(err instanceof Error ? err.message : '读取配置内容失败');
        }
      })
      .finally(() => {
        if (!ctrl.signal.aborted) setLoading(false);
      });
    return () => {
      ctrl.abort();
    };
  }, [profile, resetCopy]);

  const handleCopy = async () => {
    if (!content) return;
    if (await copy(content)) {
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
      title={profile ? `原始 YAML · ${profile.name}` : '原始 YAML'}
      onClose={onClose}
      footer={
        <>
          <Button size="sm" variant="secondary" disabled={!content} onClick={() => void handleCopy()}>
            {copied ? <Check className="w-3.5 h-3.5 text-st-ok-tx" /> : <Copy className="w-3.5 h-3.5" />}
            {copied ? '已复制' : '复制'}
          </Button>
          <Button size="sm" variant="primary" disabled={!content} onClick={handleDownload}>
            <Download className="w-3.5 h-3.5" />
            导出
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
          读取中...
        </div>
      ) : error ? (
        <div className="p-3.5 rounded-card bg-st-err-bg text-st-err-tx text-sm">
          {error}
        </div>
      ) : (
        <pre className="m-0 p-3.5 rounded-card bg-well text-xs mono overflow-auto overscroll-contain max-h-[70vh] text-ink whitespace-pre">
          {content || '# 空配置'}
        </pre>
      )}
    </InspectorDrawer>
  );
}
