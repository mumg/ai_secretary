import type { DCell } from './model.js';

/** Абсолютный origin родительской цепочки ячейки (для перевода координат waypoints). */
export function parentOriginAbs(cell: DCell): { x: number; y: number } {
  let x = 0;
  let y = 0;
  let anc = cell.parentCell;
  const guard = new Set<string>();
  while (anc && anc.id !== '1' && anc.id !== '0' && !guard.has(anc.id)) {
    guard.add(anc.id);
    x += anc.geometry?.x ?? 0;
    y += anc.geometry?.y ?? 0;
    anc = anc.parentCell;
  }
  return { x, y };
}

/** Детерминированный PRNG (mulberry32). */
export function mulberry32(seed: number): () => number {
  let a = seed >>> 0;
  return () => {
    a |= 0;
    a = (a + 0x6d2b79f5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

/** Пересечение интервалов [a0,a1] и [b0,b1]. */
export function intervalsOverlap(a0: number, a1: number, b0: number, b1: number): boolean {
  return Math.max(a0, b0) <= Math.min(a1, b1) + 1e-6;
}

/** 1D-упаковка: раздвинуть позиции, сохраняя порядок и зазоры. pos — центр. */
export function packPositions(
  items: { id: string; size: number; pos: number }[],
  gap: number,
  minPos: number,
): Map<string, number> {
  const sorted = [...items].sort((p, q) => p.pos - q.pos || (p.id < q.id ? -1 : 1));
  const result = new Map<string, number>();
  let cursor = minPos;
  for (const it of sorted) {
    const left = it.pos - it.size / 2;
    const target = Math.max(left, cursor);
    const center = target + it.size / 2;
    result.set(it.id, center);
    cursor = center + it.size / 2 + gap;
  }
  return result;
}
