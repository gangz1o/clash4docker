export const DELAY_FAST_MAX = 150;
export const DELAY_GOOD_MAX = 260;
export const DELAY_WARN_MAX = 450;

export type DelayBadgeTone = 'ok' | 'warn' | 'err' | 'mute';

export function delayBadgeTone(delay?: number): DelayBadgeTone {
  if (delay === 0) return 'err';
  if (typeof delay === 'number' && Number.isFinite(delay) && delay > 0) {
    if (delay < DELAY_GOOD_MAX) return 'ok';
    if (delay < DELAY_WARN_MAX) return 'warn';
    return 'err';
  }
  return 'mute';
}
