import { ChevronDown, ChevronRight, Crosshair, Gauge, Pencil } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { ProxyAvatar } from '@/components/ui/ProxyAvatar';
import type { SelectedChainStatus } from '@/features/proxies/proxyDelay';
import { protocolLabel } from '@/lib/proxyMatcher';
import type { GroupItemSummary } from '@/types/glash';
import type { ProxyNode } from '@/types/mihomo';

interface ProxyGroupHeaderProps {
  group: ProxyNode;
  groupLabel: string;
  count: number;
  chainSummary: string;
  chainFull: string;
  selectedStatus: SelectedChainStatus;
  isGlobalActive?: boolean;
  customized?: boolean;
  compact?: boolean;
  expanded: boolean;
  testingGroup: boolean;
  editableGroup?: GroupItemSummary;
  onToggleExpand: () => void;
  onLocateSelected: () => void;
  onTestGroup: () => void;
  onEditGroup?: (item: GroupItemSummary) => void;
}

export function ProxyGroupHeader({
  group,
  groupLabel,
  count,
  chainSummary,
  chainFull,
  selectedStatus,
  isGlobalActive,
  customized,
  compact = false,
  expanded,
  testingGroup,
  editableGroup,
  onToggleExpand,
  onLocateSelected,
  onTestGroup,
  onEditGroup,
}: ProxyGroupHeaderProps) {
  const chainTooltip = selectedStatus.tooltipSuffix
    ? `${chainFull} · ${selectedStatus.tooltipSuffix}`
    : chainFull;

  return (
    <>
      <div className="flex items-center justify-between gap-2 sm:gap-3 flex-nowrap">
        <div className="flex items-center gap-1.5 sm:gap-2 min-w-0 flex-1 flex-nowrap">
          <Button
            size="icon-xs"
            variant="ghost"
            onClick={onToggleExpand}
            aria-label={expanded ? `收起 ${groupLabel}` : `展开 ${groupLabel}`}
            aria-expanded={expanded}
            className="h-6 w-5 sm:w-6 shrink-0"
          >
            {expanded ? <ChevronDown className="w-4 h-4" /> : <ChevronRight className="w-4 h-4" />}
          </Button>
          <div className="shrink-0">
            <ProxyAvatar name={group.name} nodeType={group.type} size="sm" interactive />
          </div>
          <button
            type="button"
            onClick={onToggleExpand}
            className="flex items-center gap-1.5 bg-transparent border-0 p-0 cursor-pointer text-left min-w-0 flex-1 flex-nowrap"
          >
            <span className="text-sm sm:text-md font-semibold tracking-[-0.015em] text-ink truncate">
              {groupLabel}
            </span>
            <Badge variant="tag" size="xs" tone="mute" className="font-sans shrink-0 whitespace-nowrap">
              {protocolLabel(group.type)} · {count}
            </Badge>
            {isGlobalActive ? (
              <Badge variant="pill" size="xs" tone="ai" dot className="hidden sm:inline-flex shrink-0 whitespace-nowrap">
                全局生效
              </Badge>
            ) : null}
            {chainSummary ? (
              <Badge
                variant="pill"
                size="sm"
                tone={selectedStatus.tone}
                dot
                tooltip={chainTooltip}
                className={`hidden sm:inline-flex min-w-0 ${compact ? 'max-w-[210px] 2xl:max-w-[320px]' : 'max-w-[260px] md:max-w-[400px]'}`}
              >
                <span className="truncate min-w-0">{chainSummary}</span>
                {selectedStatus.statusLabel ? (
                  <span className="inline-flex items-center gap-1 text-2xs shrink-0">
                    <span className="opacity-50" aria-hidden="true">·</span>
                    <span className={selectedStatus.isNumericDelay ? 'mono' : undefined}>
                      {selectedStatus.statusLabel}
                    </span>
                  </span>
                ) : null}
              </Badge>
            ) : null}
            {customized ? (
              <Badge variant="tag" size="xs" tone="ai" className="hidden sm:inline-flex shrink-0 whitespace-nowrap">
                自定义
              </Badge>
            ) : null}
          </button>
        </div>

        <div className="flex items-center gap-1 sm:gap-1.5 shrink-0 flex-nowrap">
          {group.now ? (
            <Button
              size="icon-sm"
              variant="ghost"
              tooltip="定位选中节点"
              aria-label="定位选中节点"
              onClick={onLocateSelected}
              className="h-7 w-7 sm:h-8 sm:w-8 shrink-0"
            >
              <Crosshair className="w-3.5 h-3.5" />
            </Button>
          ) : null}
          {editableGroup && onEditGroup ? (
            <Button
              size="sm"
              variant="ghost"
              tooltip="编辑策略组"
              aria-label={`编辑策略组 ${groupLabel}`}
              onClick={() => onEditGroup(editableGroup)}
              className="h-7 w-7 p-0 sm:h-8 sm:w-auto sm:px-3 shrink-0 whitespace-nowrap"
            >
              <Pencil className="w-3.5 h-3.5 shrink-0" />
              <span className="hidden sm:inline">编辑</span>
            </Button>
          ) : null}
          <Button
            size="sm"
            variant="secondary"
            disabled={testingGroup}
            onClick={onTestGroup}
            className="h-7 px-2 gap-1 sm:h-8 sm:px-3.5 sm:gap-1.5 shrink-0 whitespace-nowrap"
          >
            <Gauge className={`w-3.5 h-3.5 shrink-0 ${testingGroup ? 'animate-spin' : ''}`} />
            {testingGroup ? '测速中' : '测速'}
          </Button>
        </div>
      </div>

      {chainSummary || isGlobalActive || customized ? (
        <div className="mt-2 flex items-center gap-1.5 w-full min-w-0 sm:hidden">
          {chainSummary ? (
            <Badge
              variant="pill"
              size="sm"
              tone={selectedStatus.tone}
              dot
              tooltip={chainTooltip}
              onClick={onToggleExpand}
              className="flex-1 min-w-0 max-w-full justify-start h-7 px-2.5"
            >
              <span className="truncate min-w-0">{chainSummary}</span>
              {selectedStatus.statusLabel ? (
                <span
                  className={`ml-auto pl-1.5 text-2xs shrink-0 ${selectedStatus.isNumericDelay ? 'mono' : ''}`}
                >
                  {selectedStatus.statusLabel}
                </span>
              ) : null}
            </Badge>
          ) : null}
          {isGlobalActive ? (
            <Badge variant="pill" size="xs" tone="ai" dot className="shrink-0 whitespace-nowrap">
              全局生效
            </Badge>
          ) : null}
          {customized ? (
            <Badge variant="tag" size="xs" tone="ai" className="shrink-0 whitespace-nowrap">
              自定义
            </Badge>
          ) : null}
        </div>
      ) : null}
    </>
  );
}
