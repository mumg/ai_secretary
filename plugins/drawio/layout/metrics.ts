import type { LayoutGraph } from './graph.js';
import type { DCell } from './model.js';
import { parentOriginAbs } from './geometry.js';

export interface Pt {
  x: number;
  y: number;
}

export interface Seg {
  a: Pt;
  b: Pt;
  edge: number; // индекс ребра
}

export interface LayoutMetrics {
  /** число пар сегментов разных рёбер, пересекающихся во внутренней точке */
  crossings: number;
  /** суммарная длина полилиний рёбер */
  totalEdgeLength: number;
  /** макс. число рёбер на одном коридоре (коллинеарные перекрывающиеся сегменты) */
  maxBundle: number;
  /** суммарное число waypoint-ов (изломов) */
  bends: number;
  /** число прохождений сегментов рёбер сквозь чужие узлы */
  nodeOverlaps: number;
  width: number;
  height: number;
}

const EPS = 0.5;
/** пересечение считаем только если оно не ближе TOUCH_EPS к концам сегментов (касания на границах узлов) */
const TOUCH_EPS = 8;

export function pathOf(graph: LayoutGraph, cell: DCell): Pt[] {
  const origin = parentOriginAbs(cell);
  const pts: Pt[] = (cell.geometry?.points ?? []).map((p) => ({ x: p.x + origin.x, y: p.y + origin.y }));
  const s = cell.source ? graph.nodes.get(cell.source) : undefined;
  const t = cell.target ? graph.nodes.get(cell.target) : undefined;
  // концы: exit/entry-пины из стиля (как рисует drawio), иначе центры
  const pin = (key: string): number | undefined => {
    const v = cell.style.entries.get(key);
    if (v === undefined) return undefined;
    const n = Number(v);
    return Number.isFinite(n) ? n : undefined;
  };
  let first: Pt = { x: (s?.x ?? 0) + (s?.w ?? 0) / 2, y: (s?.y ?? 0) + (s?.h ?? 0) / 2 };
  let last: Pt = { x: (t?.x ?? 0) + (t?.w ?? 0) / 2, y: (t?.y ?? 0) + (t?.h ?? 0) / 2 };
  if (s) {
    const ex = pin('exitX');
    const ey = pin('exitY');
    if (ex !== undefined && ey !== undefined) {
      first = { x: s.x + ex * s.w, y: s.y + ey * s.h };
    }
  }
  if (t) {
    const ex = pin('entryX');
    const ey = pin('entryY');
    if (ex !== undefined && ey !== undefined) {
      last = { x: t.x + ex * t.w, y: t.y + ey * t.h };
    }
  }
  return [first, ...pts, last];
}

function segmentsOf(paths: Pt[][]): Seg[] {
  const segs: Seg[] = [];
  paths.forEach((pts, ei) => {
    for (let i = 0; i + 1 < pts.length; i++) {
      segs.push({ a: pts[i]!, b: pts[i + 1]!, edge: ei });
    }
  });
  return segs;
}

function orientation(p: Pt, q: Pt, r: Pt): number {
  const val = (q.x - p.x) * (r.y - p.y) - (q.y - p.y) * (r.x - p.x);
  if (Math.abs(val) < 1e-9) return 0;
  return val > 0 ? 1 : 2;
}

function onSeg(p: Pt, q: Pt, r: Pt): boolean {
  return (
    r.x <= Math.max(p.x, q.x) + EPS &&
    r.x >= Math.min(p.x, q.x) - EPS &&
    r.y <= Math.max(p.y, q.y) + EPS &&
    r.y >= Math.min(p.y, q.y) - EPS
  );
}

function segIntersect(s1: Seg, s2: Seg): boolean {
  const p1 = s1.a;
  const q1 = s1.b;
  const p2 = s2.a;
  const q2 = s2.b;
  const o1 = orientation(p1, q1, p2);
  const o2 = orientation(p1, q1, q2);
  const o3 = orientation(p2, q2, p1);
  const o4 = orientation(p2, q2, q1);
  if (o1 !== o2 && o3 !== o4) return true;
  if (o1 === 0 && onSeg(p1, q1, p2)) return true;
  if (o2 === 0 && onSeg(p1, q1, q2)) return true;
  if (o3 === 0 && onSeg(p2, q2, p1)) return true;
  if (o4 === 0 && onSeg(p2, q2, q1)) return true;
  return false;
}

function dist(p: Pt, q: Pt): number {
  return Math.hypot(p.x - q.x, p.y - q.y);
}

function distToSeg(p: Pt, s: Seg): number {
  const dx = s.b.x - s.a.x;
  const dy = s.b.y - s.a.y;
  const l2 = dx * dx + dy * dy;
  if (l2 === 0) return dist(p, s.a);
  let t = ((p.x - s.a.x) * dx + (p.y - s.a.y) * dy) / l2;
  t = Math.max(0, Math.min(1, t));
  return dist(p, { x: s.a.x + t * dx, y: s.a.y + t * dy });
}

/** пересечение двух сегментов во внутренней точке (не у самых концов) */
function innerIntersect(s1: Seg, s2: Seg): boolean {
  if (!segIntersect(s1, s2)) return false;
  // точка пересечения для коллинеарных не определена — используем перекрытие диапазонов
  // грубая, но устойчивая проверка: оба конца одного сегмента не «почти на концах» другого
  const d1 = Math.min(distToSeg(s1.a, s2), distToSeg(s1.b, s2));
  const d2 = Math.min(distToSeg(s2.a, s1), distToSeg(s2.b, s1));
  // если пересечение строго у общих концов (общий узел) — не считаем
  return d1 > TOUCH_EPS || d2 > TOUCH_EPS;
}

function maxOverlapBundle(segs: Seg[], busEdgeIdx?: Set<number>): number {
  // вертикальные: группируем по x, горизонтальные по y; максимум числа рёбер с перекрытием
  let best = 1;
  for (const axis of [0, 1] as const) {
    const groups = new Map<number, Seg[]>();
    for (const s of segs) {
      if (busEdgeIdx?.has(s.edge)) continue; // жгутные наложения — осознанные
      const vertical = Math.abs(s.a.x - s.b.x) < EPS;
      const horizontal = Math.abs(s.a.y - s.b.y) < EPS;
      if (vertical && axis === 0) {
        const key = Math.round(s.a.x / 2);
        const arr = groups.get(key) ?? [];
        arr.push(s);
        groups.set(key, arr);
      } else if (horizontal && axis === 1) {
        const key = Math.round(s.a.y / 2);
        const arr = groups.get(key) ?? [];
        arr.push(s);
        groups.set(key, arr);
      }
    }
    for (const arr of groups.values()) {
      if (arr.length <= best) continue;
      // sweep по интервалам
      const events: { pos: number; delta: number; edge: number }[] = [];
      for (const s of arr) {
        const from = axis === 0 ? Math.min(s.a.y, s.b.y) : Math.min(s.a.x, s.b.x);
        const to = axis === 0 ? Math.max(s.a.y, s.b.y) : Math.max(s.a.x, s.b.x);
        events.push({ pos: from, delta: 1, edge: s.edge });
        events.push({ pos: to, delta: -1, edge: s.edge });
      }
      events.sort((e1, e2) => e1.pos - e2.pos || e1.delta - e2.delta);
      const active = new Set<number>();
      for (const ev of events) {
        if (ev.delta === 1) active.add(ev.edge);
        else active.delete(ev.edge);
        best = Math.max(best, active.size);
      }
    }
  }
  return best;
}

/** Метрики по текущему состоянию графа (waypoints из ячеек, или прямые между центрами). */
export function computeMetrics(graph: LayoutGraph): LayoutMetrics {
  const paths = new Map<string, Pt[]>();
  for (const e of graph.edges) paths.set(e.id, pathOf(graph, e.cell));
  return metricsFromPaths(graph, paths);
}

/**
 * Метрики по готовым путям (после роутера).
 * busGroups — жгуты (осознанные объединения): пересечения/наложения рёбер одной
 * группы не считаются дефектом.
 */
export function metricsFromPaths(
  graph: LayoutGraph,
  paths: Map<string, Pt[]>,
  busGroups?: Map<string, string[]>,
): LayoutMetrics {
  const list = graph.edges.map((e) => paths.get(e.id) ?? pathOf(graph, e.cell));
  const segs = segmentsOf(list);

  const busGroupOf = new Map<string, string>();
  for (const [key, ids] of busGroups ?? []) {
    for (const id of ids) busGroupOf.set(id, key);
  }
  // индексы жгутных рёбер (Seg.edge хранит индекс в graph.edges)
  const busIndexes = new Set<number>();
  graph.edges.forEach((e, ei) => {
    if (busGroupOf.has(e.id)) busIndexes.add(ei);
  });

  let crossings = 0;
  for (let i = 0; i < segs.length; i++) {
    for (let j = i + 1; j < segs.length; j++) {
      const s1 = segs[i]!;
      const s2 = segs[j]!;
      if (s1.edge === s2.edge) continue;
      const e1 = graph.edges[s1.edge]!;
      const e2 = graph.edges[s2.edge]!;
      // рёбра одного жгута сознательно делят ствол — не дефект
      const g1 = busGroupOf.get(e1.id);
      if (g1 !== undefined && g1 === busGroupOf.get(e2.id)) continue;
      // рёбра с общим узлом касаются у узла — не считать
      const shareNode =
        e1.sourceId === e2.sourceId ||
        e1.sourceId === e2.targetId ||
        e1.targetId === e2.sourceId ||
        e1.targetId === e2.targetId;
      if (segIntersect(s1, s2) && (!shareNode || innerIntersect(s1, s2))) crossings++;
    }
  }

  let totalEdgeLength = 0;
  let bends = 0;
  for (const p of list) {
    bends += Math.max(0, p.length - 2);
    for (let i = 0; i + 1 < p.length; i++) {
      totalEdgeLength += dist(p[i]!, p[i + 1]!);
    }
  }

  let minX = Infinity;
  let minY = Infinity;
  let maxX = -Infinity;
  let maxY = -Infinity;
  for (const n of graph.nodes.values()) {
    minX = Math.min(minX, n.x);
    minY = Math.min(minY, n.y);
    maxX = Math.max(maxX, n.x + n.w);
    maxY = Math.max(maxY, n.y + n.h);
  }

  // прохождения рёбер сквозь чужие узлы (учёт boundaries уменьшен — их и так «протыкают»)
  let nodeOverlaps = 0;
  const PAD = 4;
  graph.edges.forEach((e, ei) => {
    const segsE = segs.filter((sg) => sg.edge === ei);
    for (const n of graph.nodes.values()) {
      if (n.id === e.sourceId || n.id === e.targetId) continue;
      const isBoundary = n.cell && n.cell.attrs && (n.cell.attrs['type'] === 'product' || n.cell.attrs['type'] === 'systemBoundary');
      const weight = isBoundary ? 0.2 : 1;
      for (const sg of segsE) {
        if (segmentHitsRect(sg, n, PAD)) {
          nodeOverlaps += weight;
          break; // одно ребро считается один раз на узел
        }
      }
    }
  });

  return {
    crossings,
    totalEdgeLength: Math.round(totalEdgeLength),
    maxBundle: maxOverlapBundle(segs, busIndexes),
    bends,
    nodeOverlaps: Math.round(nodeOverlaps),
    width: graph.nodes.size ? Math.round(maxX - minX) : 0,
    height: graph.nodes.size ? Math.round(maxY - minY) : 0,
  };
}

function segmentHitsRect(sg: Seg, n: { x: number; y: number; w: number; h: number }, pad: number): boolean {
  const rx0 = n.x + pad;
  const ry0 = n.y + pad;
  const rx1 = n.x + n.w - pad;
  const ry1 = n.y + n.h - pad;
  if (rx1 <= rx0 || ry1 <= ry0) return false;
  const corners = [
    { x: rx0, y: ry0 },
    { x: rx1, y: ry0 },
    { x: rx1, y: ry1 },
    { x: rx0, y: ry1 },
  ];
  // вершина сегмента внутри прямоугольника
  for (const c of [sg.a, sg.b]) {
    if (c.x > rx0 && c.x < rx1 && c.y > ry0 && c.y < ry1) return true;
  }
  // пересечение с одной из сторон
  for (let i = 0; i < 4; i++) {
    const p = corners[i]!;
    const q = corners[(i + 1) % 4]!;
    if (segIntersect(sg, { a: p, b: q, edge: sg.edge })) return true;
  }
  return false;
}
