import { ArchiveRestore, ArrowRight, ChevronRight, CloudDownload, FileCode2, Link2, Loader2 } from 'lucide-react';
import type { ReactNode } from 'react';
import { Button } from '@/components/ui/Button';
import { Field, PasswordInput } from '@/components/ui/Field';
import type { SetupSourceMode } from '@/features/auth/setupHelpers';

interface SetupWelcomeStepProps {
  setupTokenRequired: boolean;
  setupToken: string;
  busy: boolean;
  onSetupTokenChange: (v: string) => void;
  onSelectSource: (mode: SetupSourceMode) => void;
  onSkip: () => void;
}

const CHOICES: { mode: SetupSourceMode; title: string; desc: string; icon: ReactNode }[] = [
  {
    mode: 'subscription',
    title: '远程订阅',
    desc: 'Clash / Mihomo YAML 或 Base64 链接',
    icon: <Link2 className="w-4 h-4" />,
  },
  {
    mode: 'local',
    title: '本地配置或节点',
    desc: '上传 .yaml，或粘贴配置与分享链接',
    icon: <FileCode2 className="w-4 h-4" />,
  },
  {
    mode: 'backup',
    title: '从本地备份恢复',
    desc: '导入 glash-backup.json 一键迁移',
    icon: <ArchiveRestore className="w-4 h-4" />,
  },
  {
    mode: 'webdav',
    title: '从 WebDAV 云端恢复',
    desc: '直连坚果云 / Nextcloud / NAS 拉取配置或快照',
    icon: <CloudDownload className="w-4 h-4" />,
  },
];

export function SetupWelcomeStep({
  setupTokenRequired,
  setupToken,
  busy,
  onSetupTokenChange,
  onSelectSource,
  onSkip,
}: SetupWelcomeStepProps) {
  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-xl font-semibold tracking-[-0.025em] text-ink m-0">
          欢迎使用 glash
        </h1>
        <p className="text-sm text-ink-2 mt-1.5 mb-0">
          选择配置来源，或直接跳过进入控制台。
        </p>
      </div>

      {setupTokenRequired ? (
        <Field label="初始化口令（GLASH_SETUP_TOKEN）" hint="当前实例已启用首次初始化保护">
          <PasswordInput
            value={setupToken}
            onChange={(e) => onSetupTokenChange(e.target.value)}
            placeholder="输入环境变量 GLASH_SETUP_TOKEN"
            disabled={busy}
            autoComplete="off"
          />
        </Field>
      ) : null}

      <div className="space-y-2.5">
        {CHOICES.map((item) => (
          <button
            key={item.mode}
            type="button"
            disabled={busy}
            onClick={() => onSelectSource(item.mode)}
            className="w-full text-left flex items-center gap-3.5 px-4 py-3.5 rounded-card border-0 bg-well hover:bg-well-hover transition-colors cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed group"
          >
            <span className="w-9 h-9 rounded-md bg-card shadow-card text-ink grid place-items-center shrink-0 group-hover:text-brand-ink transition-colors">
              {item.icon}
            </span>
            <span className="min-w-0 flex-1">
              <span className="block text-sm font-medium text-ink">{item.title}</span>
              <span className="block text-xs text-quiet mt-0.5 truncate">{item.desc}</span>
            </span>
            <ChevronRight className="w-4 h-4 text-quiet group-hover:text-ink group-hover:translate-x-0.5 transition-[color,transform] shrink-0" />
          </button>
        ))}
      </div>

      <div className="pt-1 flex justify-center">
        <Button type="button" variant="ghost" size="sm" disabled={busy} onClick={onSkip}>
          {busy ? (
            <>
              <Loader2 className="w-3.5 h-3.5 animate-spin" />
              正在进入控制台...
            </>
          ) : (
            <>
              暂不配置，直接进入控制台
              <ArrowRight className="w-3.5 h-3.5" />
            </>
          )}
        </Button>
      </div>
    </div>
  );
}
