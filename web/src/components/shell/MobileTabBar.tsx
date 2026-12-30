import { Ellipsis, FolderSync, LayoutDashboard, Network } from 'lucide-react';
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type PointerEvent } from 'react';
import { MORE_IDS, MORE_TABS, MobileMoreSheet } from '@/components/shell/MobileMoreSheet';
import { triggerAndroidHaptic } from '@/lib/androidBridge';
import type { NavSection } from '@/types/glash';

interface DragState {
  pointerId: number;
  startX: number;
  lastX: number;
  moved: boolean;
  slotWidth: number;
  capsuleLeft: number;
  lastIdx: number;
}

const PRIMARY_TABS: { id: NavSection; label: string; icon: typeof LayoutDashboard }[] = [
  { id: 'overview', label: '概览', icon: LayoutDashboard },
  { id: 'proxies', label: '代理', icon: Network },
  { id: 'profiles', label: '订阅', icon: FolderSync },
];

const PAD = 4;
const DRAG_THRESHOLD_PX = 6;
const SUPPRESS_CLICK_MS = 120;

interface MobileTabBarProps {
  active: NavSection;
  onSelect: (section: NavSection) => void;
}

export function MobileTabBar({ active, onSelect }: MobileTabBarProps) {
  const [moreOpen, setMoreOpen] = useState(false);
  const [pressing, setPressing] = useState(false);
  const [dragging, setDragging] = useState(false);
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);

  const capsuleRef = useRef<HTMLDivElement | null>(null);
  const lensRef = useRef<HTMLDivElement | null>(null);
  const moreBtnRef = useRef<HTMLButtonElement | null>(null);
  const dragStateRef = useRef<DragState | null>(null);
  const rafIdRef = useRef<number | null>(null);
  const pendingTransformRef = useRef<string | null>(null);
  const suppressClickRef = useRef(0);

  const activePrimaryIdx = PRIMARY_TABS.findIndex((t) => t.id === active);
  const activeMore = MORE_TABS.find((t) => t.id === active);
  const isMoreActive = MORE_IDS.has(active);
  const MoreIcon = activeMore ? activeMore.icon : Ellipsis;
  const restTransform = `translate3d(${Math.max(0, activePrimaryIdx) * 100}%, 0, 0) scale(${pressing ? '1.03, 1.05' : '1, 1'})`;

  const cancelPendingRaf = useCallback(() => {
    if (rafIdRef.current !== null) {
      cancelAnimationFrame(rafIdRef.current);
      rafIdRef.current = null;
    }
    pendingTransformRef.current = null;
  }, []);

  const scheduleLensTransform = useCallback((transform: string) => {
    pendingTransformRef.current = transform;
    if (rafIdRef.current !== null) return;
    rafIdRef.current = requestAnimationFrame(() => {
      rafIdRef.current = null;
      if (lensRef.current && pendingTransformRef.current !== null) {
        lensRef.current.style.transform = pendingTransformRef.current;
      }
    });
  }, []);

  useLayoutEffect(() => {
    if (!dragging && lensRef.current) lensRef.current.style.transform = restTransform;
  }, [dragging, restTransform]);

  useEffect(() => cancelPendingRaf, [cancelPendingRaf]);

  const handlePick = useCallback(
    (id: NavSection) => {
      setMoreOpen(false);
      if (id !== active) triggerAndroidHaptic('tap');
      onSelect(id);
    },
    [active, onSelect],
  );

  const finishPointer = useCallback(
    (pointerId: number, cancelled: boolean) => {
      const st = dragStateRef.current;
      if (!st || st.pointerId !== pointerId) return;
      dragStateRef.current = null;
      cancelPendingRaf();
      if (capsuleRef.current?.hasPointerCapture(pointerId)) {
        capsuleRef.current.releasePointerCapture(pointerId);
      }
      setPressing(false);
      if (st.moved) {
        suppressClickRef.current = performance.now() + SUPPRESS_CLICK_MS;
        setDragging(false);
        setHoverIdx(null);
        const target = !cancelled ? PRIMARY_TABS[st.lastIdx] : undefined;
        if (target) handlePick(target.id);
      }
    },
    [cancelPendingRaf, handlePick],
  );

  useEffect(() => {
    if (!pressing) return;
    const onWinUp = (e: globalThis.PointerEvent) => finishPointer(e.pointerId, false);
    const onWinCancel = (e: globalThis.PointerEvent) => finishPointer(e.pointerId, true);
    window.addEventListener('pointerup', onWinUp);
    window.addEventListener('pointercancel', onWinCancel);
    return () => {
      window.removeEventListener('pointerup', onWinUp);
      window.removeEventListener('pointercancel', onWinCancel);
    };
  }, [pressing, finishPointer]);

  const handlePointerDown = (e: PointerEvent<HTMLDivElement>) => {
    const el = capsuleRef.current;
    if (!el || e.button !== 0 || dragStateRef.current) return;
    suppressClickRef.current = 0;
    const rect = el.getBoundingClientRect();
    const innerW = Math.max(1, rect.width - PAD * 2);
    const slotW = innerW / PRIMARY_TABS.length;
    const idx = Math.max(0, Math.min(PRIMARY_TABS.length - 1, Math.floor((e.clientX - rect.left - PAD) / slotW)));

    setPressing(true);
    dragStateRef.current = {
      pointerId: e.pointerId, startX: e.clientX, lastX: e.clientX,
      moved: false, slotWidth: slotW, capsuleLeft: rect.left + PAD, lastIdx: idx,
    };
  };

  const handlePointerMove = (e: PointerEvent<HTMLDivElement>) => {
    const st = dragStateRef.current;
    if (!st || st.pointerId !== e.pointerId) return;
    const justStarted = !st.moved && Math.abs(e.clientX - st.startX) > DRAG_THRESHOLD_PX;
    if (justStarted) {
      st.moved = true;
      try { capsuleRef.current?.setPointerCapture(e.pointerId); } catch { /* ignore */ }
      setDragging(true);
    }
    if (!st.moved) return;

    const maxOffset = st.slotWidth * (PRIMARY_TABS.length - 1);
    const rawOffset = e.clientX - st.capsuleLeft - st.slotWidth / 2;
    const clamped = Math.max(0, Math.min(maxOffset, rawOffset));
    const idx = Math.max(0, Math.min(PRIMARY_TABS.length - 1, Math.round(clamped / st.slotWidth)));
    const velocity = Math.min(1, Math.abs(e.clientX - st.lastX) / 28);
    st.lastX = e.clientX;

    const stretch = 1 + velocity * 0.14;
    scheduleLensTransform(`translate3d(${clamped.toFixed(1)}px, 0, 0) scale(${(1.06 * stretch).toFixed(3)}, 1.12)`);

    if (idx !== st.lastIdx) {
      st.lastIdx = idx;
      triggerAndroidHaptic('tick');
      setHoverIdx(idx);
    } else if (justStarted) {
      setHoverIdx(idx);
    }
  };

  const consumeSuppressedClick = () => {
    if (performance.now() >= suppressClickRef.current) return false;
    suppressClickRef.current = 0;
    return true;
  };

  const showLens = dragging || (activePrimaryIdx >= 0 && !moreOpen);

  return (
    <>
      <div className="lg-dock-wrap">
        <nav className="lg-dock" aria-label="移动端液态玻璃导航">
          <div
            ref={capsuleRef}
            onPointerDown={handlePointerDown}
            onPointerMove={handlePointerMove}
            onPointerUp={(e) => finishPointer(e.pointerId, false)}
            onPointerCancel={(e) => finishPointer(e.pointerId, true)}
            onLostPointerCapture={(e) => {
              if (e.target === e.currentTarget) finishPointer(e.pointerId, true);
            }}
            onClickCapture={(e) => {
              if (!consumeSuppressedClick()) return;
              e.preventDefault();
              e.stopPropagation();
            }}
            className={`lg-capsule ${pressing ? 'is-pressing' : ''}`}
          >
            <div
              ref={lensRef}
              aria-hidden="true"
              className={`lg-lens ${dragging ? 'is-dragging' : ''} ${!showLens ? 'is-hidden' : ''}`}
              style={{ width: `calc((100% - ${PAD * 2}px) / ${PRIMARY_TABS.length})` }}
            />

            {PRIMARY_TABS.map((item, idx) => {
              const Icon = item.icon;
              const isCurrent = dragging ? hoverIdx === idx : active === item.id && !moreOpen;
              return (
                <button
                  key={item.id}
                  type="button"
                  onClick={() => { if (!consumeSuppressedClick()) handlePick(item.id); }}
                  aria-label={item.label}
                  aria-current={active === item.id ? 'page' : undefined}
                  className={`lg-tab-btn ${isCurrent ? 'is-active' : ''} ${dragging && hoverIdx === idx ? 'is-hovered' : ''}`}
                >
                  <Icon className="w-[19px] h-[19px] shrink-0" strokeWidth={isCurrent ? 2.2 : 1.9} />
                  <span className="text-2xs font-medium leading-none">{item.label}</span>
                </button>
              );
            })}
          </div>

          <button
            ref={moreBtnRef}
            type="button"
            onClick={() => {
              triggerAndroidHaptic('tap');
              setMoreOpen((v) => !v);
            }}
            aria-label="更多功能"
            aria-expanded={moreOpen}
            aria-haspopup="dialog"
            className={`lg-orb ${isMoreActive || moreOpen ? 'is-active' : ''}`}
          >
            <MoreIcon className="w-[20px] h-[20px] shrink-0" strokeWidth={isMoreActive ? 2.2 : 1.9} />
            <span className="text-2xs font-medium leading-none">
              {activeMore ? activeMore.label : '更多'}
            </span>
            {isMoreActive ? <span className="lg-orb-dot" aria-hidden="true" /> : null}
          </button>
        </nav>
      </div>

      {moreOpen ? (
        <MobileMoreSheet
          open={moreOpen}
          onClose={() => setMoreOpen(false)}
          anchorRef={moreBtnRef}
          active={active}
          onPick={handlePick}
        />
      ) : null}
    </>
  );
}
