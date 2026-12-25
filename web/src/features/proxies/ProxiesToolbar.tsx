import {
  ArrowUpDown,
  ChevronsDownUp,
  ChevronsUpDown,
  EyeOff,
  Gauge,
  Search,
  SlidersHorizontal,
  X,
} from 'lucide-react';
import { useRef, useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Field, Input } from '@/components/ui/Field';
import { Popover } from '@/components/ui/Popover';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import type { DelayTestOptions } from '@/features/proxies/useProxiesData';

export type ProxiesViewMode = 'groups' | 'nodes' | 'autoswitch';

interface ProxiesToolbarProps {
  viewOptions: { value: ProxiesViewMode; label: string }[];
  effectiveView: ProxiesViewMode;
  onChangeView: (view: ProxiesViewMode) => void;
  search: string;
  onChangeSearch: (q: string) => void;
  sortByDelay: boolean;
  onToggleSort: () => void;
  hideTimeout: boolean;
  onToggleHideTimeout: () => void;
  allExpanded: boolean;
  onToggleExpandAll: () => void;
  testingAll: boolean;
  onTestAllGroups: () => void;
  testOpts: DelayTestOptions;
  onChangeTestOpts: (opts: DelayTestOptions) => void;
}

export function ProxiesToolbar({
  viewOptions,
  effectiveView,
  onChangeView,
  search,
  onChangeSearch,
  sortByDelay,
  onToggleSort,
  hideTimeout,
  onToggleHideTimeout,
  allExpanded,
  onToggleExpandAll,
  testingAll,
  onTestAllGroups,
  testOpts,
  onChangeTestOpts,
}: ProxiesToolbarProps) {
  const optsAnchorRef = useRef<HTMLSpanElement | null>(null);
  const [optsOpen, setOptsOpen] = useState(false);
  const [draftUrl, setDraftUrl] = useState(testOpts.url);
  const [draftTimeout, setDraftTimeout] = useState(String(testOpts.timeout));

  const saveOpts = () => {
    onChangeTestOpts({
      url: draftUrl,
      timeout: Number(draftTimeout) || 5000,
    });
    setOptsOpen(false);
  };

  return (
    <div className="flex flex-wrap items-center justify-between gap-2.5">
      <SegmentedControl options={viewOptions} value={effectiveView} onChange={onChangeView} />
      {effectiveView !== 'autoswitch' ? (
        <div className="flex items-center gap-1.5 flex-wrap">
          <div className="relative w-52">
            <Search className="w-3.5 h-3.5 text-quiet absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
            <Input
              value={search}
              onChange={(e) => onChangeSearch(e.target.value)}
              placeholder="搜索节点或服务器..."
              className="pl-8 pr-7 h-8 text-xs"
            />
            {search ? (
              <button
                type="button"
                onClick={() => onChangeSearch('')}
                aria-label="清空搜索"
                className="absolute right-2 top-1/2 -translate-y-1/2 p-0.5 text-quiet hover:text-ink border-0 bg-transparent cursor-pointer"
              >
                <X className="w-3.5 h-3.5" />
              </button>
            ) : null}
          </div>
          {effectiveView === 'groups' ? (
            <>
              <Button
                size="sm"
                variant={sortByDelay ? 'primary' : 'secondary'}
                onClick={onToggleSort}
              >
                <ArrowUpDown className="w-3.5 h-3.5" />
                按延迟
              </Button>
              <Button
                size="sm"
                variant={hideTimeout ? 'primary' : 'secondary'}
                onClick={onToggleHideTimeout}
              >
                <EyeOff className="w-3.5 h-3.5" />
                隐藏超时
              </Button>
              <Button size="sm" variant="secondary" onClick={onToggleExpandAll}>
                {allExpanded ? (
                  <ChevronsDownUp className="w-3.5 h-3.5" />
                ) : (
                  <ChevronsUpDown className="w-3.5 h-3.5" />
                )}
                {allExpanded ? '全部收起' : '全部展开'}
              </Button>
              <Button
                size="sm"
                variant="secondary"
                disabled={testingAll}
                onClick={onTestAllGroups}
              >
                <Gauge className={`w-3.5 h-3.5 ${testingAll ? 'animate-spin' : ''}`} />
                {testingAll ? '测速中...' : '全组测速'}
              </Button>
              <span ref={optsAnchorRef} className="inline-flex">
                <Button
                  size="sm"
                  variant={optsOpen ? 'primary' : 'ghost'}
                  title="自定义测速 URL 与超时"
                  aria-label="自定义测速设置"
                  aria-expanded={optsOpen}
                  onClick={() => {
                    setDraftUrl(testOpts.url);
                    setDraftTimeout(String(testOpts.timeout));
                    setOptsOpen((v) => !v);
                  }}
                >
                  <SlidersHorizontal className="w-3.5 h-3.5" />
                </Button>
              </span>

              <Popover
                open={optsOpen}
                onClose={() => setOptsOpen(false)}
                anchorRef={optsAnchorRef}
                align="right"
                widthClass="w-80"
                mobileTitle="测速参数设置"
                ariaLabel="自定义测速 URL 与超时"
              >
                <div className="p-3.5 space-y-3">
                  <Field label="测速 URL">
                    <Input
                      className="h-8 text-xs mono"
                      value={draftUrl}
                      onChange={(e) => setDraftUrl(e.target.value)}
                      placeholder="https://www.gstatic.com/generate_204"
                    />
                  </Field>
                  <Field label="超时阈值 (ms)">
                    <Input
                      type="number"
                      min={1000}
                      max={30000}
                      className="h-8 text-xs mono"
                      value={draftTimeout}
                      onChange={(e) => setDraftTimeout(e.target.value)}
                    />
                  </Field>
                  <div className="flex items-center justify-end gap-1.5 pt-1 border-t border-line">
                    <Button size="sm" variant="ghost" onClick={() => setOptsOpen(false)}>
                      取消
                    </Button>
                    <Button size="sm" variant="primary" onClick={saveOpts}>
                      应用设置
                    </Button>
                  </div>
                </div>
              </Popover>
            </>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
