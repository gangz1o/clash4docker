import { RotateCcw } from 'lucide-react';
import type { RefObject } from 'react';
import { Button } from '@/components/ui/Button';
import { Popover } from '@/components/ui/Popover';
import { ORIGIN_PRESETS, type GeoCoord } from '@/features/overview/globe/geoCatalog';

interface OriginAnchorPopoverProps {
  open: boolean;
  onClose: () => void;
  anchorRef: RefObject<HTMLButtonElement | null>;
  manualOrigin: GeoCoord | null;
  onChangeOrigin: (coord: GeoCoord | null) => void;
}

export function OriginAnchorPopover({
  open,
  onClose,
  anchorRef,
  manualOrigin,
  onChangeOrigin,
}: OriginAnchorPopoverProps) {
  return (
    <Popover
      open={open}
      onClose={onClose}
      anchorRef={anchorRef}
      align="left"
      width={252}
      mobileTitle="本机城市锚点"
    >
      <div className="space-y-2.5">
        <div className="flex items-center justify-between gap-2">
          <span className="text-xs font-semibold text-ink">本机起点城市</span>
          {manualOrigin ? (
            <Button
              size="xs"
              variant="ghost"
              onClick={() => {
                onChangeOrigin(null);
                onClose();
              }}
            >
              <RotateCcw className="w-3 h-3" />
              自动
            </Button>
          ) : null}
        </div>
        <div className="grid grid-cols-3 gap-1.5">
          {ORIGIN_PRESETS.map((city) => {
            const selected = manualOrigin?.label === city.label;
            return (
              <button
                key={city.label}
                type="button"
                onClick={() => {
                  onChangeOrigin(city);
                  onClose();
                }}
                className={`px-2.5 py-1.5 rounded-pill border-0 text-xs cursor-pointer transition-colors ${
                  selected
                    ? 'bg-brand-wash text-brand-ink font-medium'
                    : 'bg-well text-ink hover:bg-well-hover'
                }`}
              >
                {city.label}
              </button>
            );
          })}
        </div>
      </div>
    </Popover>
  );
}
