import type { RadarArc } from '@/features/overview/globe/routeTypes';

interface ArcEntry {
  phase: number;
  speed: number;
  lastSeen: number;
}

const MAX_TRACKED_ARCS = 96;
const PRUNE_AFTER_SEC = 20;

function hashArcPhase(id: string): number {
  let h = 2166136261;
  for (let i = 0; i < id.length; i++) {
    h ^= id.charCodeAt(i);
    h = Math.imul(h, 16777619);
  }
  return ((h >>> 0) % 1000) / 1000;
}

function targetArcSpeed(arc: RadarArc): number {
  if (arc.standby) return 0.22;
  return 0.28 + Math.min(0.55, Math.log10(1 + arc.downSpeed + arc.upSpeed) * 0.08);
}

/**
 * Integrates per-arc particle phases monotonically by stable arc ID so fluctuating traffic
 * speeds or arc re-sorting smoothly accelerate/decelerate particles instead of teleporting them.
 */
export class ArcMotionTracker {
  private readonly entries = new Map<string, ArcEntry>();
  private readonly phases = new Map<string, number>();

  step(arcs: readonly RadarArc[], dtSec: number, nowSec: number): ReadonlyMap<string, number> {
    const dt = Math.min(0.05, Math.max(0, dtSec));
    const ease = Math.min(1, dt * 4.5);
    this.phases.clear();

    for (let i = 0; i < arcs.length; i++) {
      const arc = arcs[i];
      const target = targetArcSpeed(arc);
      let entry = this.entries.get(arc.id);
      if (!entry) {
        entry = { phase: hashArcPhase(arc.id), speed: target, lastSeen: nowSec };
        this.entries.set(arc.id, entry);
      } else {
        entry.speed += (target - entry.speed) * ease;
        entry.phase = (entry.phase + dt * entry.speed) % 1;
        entry.lastSeen = nowSec;
      }
      this.phases.set(arc.id, entry.phase);
    }

    if (this.entries.size > MAX_TRACKED_ARCS) {
      for (const [id, entry] of this.entries) {
        if (nowSec - entry.lastSeen > PRUNE_AFTER_SEC) {
          this.entries.delete(id);
        }
      }
    }
    return this.phases;
  }

  reset(): void {
    this.entries.clear();
    this.phases.clear();
  }
}
