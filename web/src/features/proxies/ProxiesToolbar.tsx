import {
  ArrowUpDown,
  ChevronsDownUp,
  ChevronsUpDown,
  Columns2,
  EyeOff,
  Gauge,
  Rows3,
  SlidersHorizontal,
} from 'lucide-react';
import { useRef, useState } from 'react';
import { Button } from '@/components/ui/Button';
import { Field, Input, SearchInput } from '@/components/ui/Field';
import { Popover } from '@/components/ui/Popover';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import type { GroupColumns } from '@/features/proxies/proxyTestOpts';
import type { DelayTestOptions } from '@/features/proxies/useProxiesData';

export type ProxiesViewMode = 'groups' | 'nodes' | 'chains' | 'autoswitch';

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
  groupColumns: GroupColumns;
  onToggleGroupColumns: () => void;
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
  groupColumns,
  onToggleGroupColumns,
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
      <div className="w-full sm:w-auto max-w-full flex items-center flex-nowrap overflow-x-auto no-scrollbar">
        <SegmentedControl
          options={viewOptions}
          value={effectiveView}
          onChange={onChangeView}
          className="proxies-view-tabs shrink-0"
        />
      </div>
      {effectiveView !== 'autoswitch' && effectiveView !== 'chains' ? (
        <div className="flex flex-col sm:flex-row sm:items-center gap-2 sm:gap-1.5 w-full sm:w-auto min-w-0 max-w-full">
          <SearchInput
            compact
            value={search}
            onValueChange={onChangeSearch}
            placeholder="搜索节点..."
            aria-label="搜索节点"
            wrapperClassName="w-full sm:w-48 xl:w-52 shrink-0"
          />
          {effectiveView === 'groups' ? (
            <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar whitespace-nowrap w-full sm:w-auto min-w-0">
              <Button
                size="sm"
                variant={sortByDelay ? 'primary' : 'secondary'}
                onClick={onToggleSort}
                className="shrink-0 whitespace-nowrap px-2.5 sm:px-3.5"
              >
                <ArrowUpDown className="w-3.5 h-3.5 shrink-0" />
                按延迟
              </Button>
              <Button
                size="sm"
                variant={hideTimeout ? 'primary' : 'secondary'}
                onClick={onToggleHideTimeout}
                className="shrink-0 whitespace-nowrap px-2.5 sm:px-3.5"
              >
                <EyeOff className="w-3.5 h-3.5 shrink-0" />
                隐藏超时
              </Button>
              <Button
                size="sm"
                variant="secondary"
                onClick={onToggleExpandAll}
                className="shrink-0 whitespace-nowrap px-2.5 sm:px-3.5"
              >
                {allExpanded ? (
                  <ChevronsDownUp className="w-3.5 h-3.5 shrink-0" />
                ) : (
                  <ChevronsUpDown className="w-3.5 h-3.5 shrink-0" />
                )}
                {allExpanded ? '收起' : '展开'}
              </Button>
              <Button
                size="sm"
                variant="secondary"
                onClick={onToggleGroupColumns}
                tooltip={groupColumns === 2 ? '切换为每行 1 组' : '切换为每行 2 组'}
                className="hidden xl:inline-flex shrink-0 whitespace-nowrap"
              >
                {groupColumns === 2 ? (
                  <Columns2 className="w-3.5 h-3.5 shrink-0" />
                ) : (
                  <Rows3 className="w-3.5 h-3.5 shrink-0" />
                )}
                {groupColumns === 2 ? '双列' : '单列'}
              </Button>
              <Button
                size="sm"
                variant="secondary"
                disabled={testingAll}
                onClick={onTestAllGroups}
                className="shrink-0 whitespace-nowrap px-2.5 sm:px-3.5"
              >
                <Gauge className={`w-3.5 h-3.5 shrink-0 ${testingAll ? 'animate-spin' : ''}`} />
                {testingAll ? '测速中...' : '全组测速'}
              </Button>
              <span ref={optsAnchorRef} className="inline-flex shrink-0">
                <Button
                  size="icon-sm"
                  variant={optsOpen ? 'primary' : 'ghost'}
                  tooltip="测速参数"
                  aria-label="测速参数设置"
                  aria-expanded={optsOpen}
                  className="shrink-0"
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
                mobileTitle="测速设置"
                ariaLabel="测速参数"
              >
                <div className="space-y-3">
                  <Field label="测速 URL">
                    <Input
                      className="h-8 text-xs mono"
                      value={draftUrl}
                      onChange={(e) => setDraftUrl(e.target.value)}
                      placeholder="https://www.gstatic.com/generate_204"
                    />
                  </Field>
                  <Field label="超时 (ms)">
                    <Input
                      type="number"
                      min={1000}
                      max={30000}
                      className="h-8 text-xs mono"
                      value={draftTimeout}
                      onChange={(e) => setDraftTimeout(e.target.value)}
                    />
                  </Field>
                  <div className="flex items-center justify-end gap-1.5 pt-2">
                    <Button size="sm" variant="ghost" onClick={() => setOptsOpen(false)}>
                      取消
                    </Button>
                    <Button size="sm" variant="primary" onClick={saveOpts}>
                      应用
                    </Button>
                  </div>
                </div>
              </Popover>
            </div>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
