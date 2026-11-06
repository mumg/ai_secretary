import type { LayoutGraph, LNode, Side } from '../graph.js';
import type { LayoutResult, LayoutOptions } from './placement.js';
import { DEFAULT_OPTIONS } from './placement.js';
import type { Pt } from '../metrics.js';
import { labelOf } from '../labels.js';

/**
 * Ортогональный роутер с анти-жгут механикой:
 *  - слоты выхода/входа на сторонах узлов (сортировка по направлению на цель);
 *  - горизонтальные лейны в коридорах между полосами (шаг edgeSpacing);
 *  - pierce-вертикали сквозь границы без длинных соединений вдоль границ;
 *  - вертикали с nudge от соседних узлов.
 * Возвращает абсолютные waypoints (без конечных точек) для каждого ребра.
 */

interface SlotRequest {
  nodeId: string;
  side: Side;
  edgeId: string;
  sortX: number;
}

interface CorridorRequest {
  key: string;
  edgeId: string;
  exitX: number;
  entryX: number;
  /** направление движения в коридоре: south = вниз (лейны снизу) */
  down: boolean;
}

type PlanStep =
  | { kind: 'pierce'; from: string; to: string; side: Side; slotNode: string }
  | {
      kind: 'level';
      from: string;
      to: string;
      fromSide: Side;
      toSide: Side;
      corridors: { key: string; bandFrom: number; bandTo: number }[];
    };

interface Plan {
  edgeId: string;
  steps: PlanStep[];
}

function opposite(s: Side): Side {
  return s === 'north' ? 'south' : s === 'south' ? 'north' : s === 'east' ? 'west' : 'east';
}

function isVertical(s: Side): boolean {
  return s === 'north' || s === 'south';
}

function borderPoint(r: { x: number; y: number; w: number; h: number }, side: Side, along: number): Pt {
  return isVertical(side)
    ? { x: along, y: side === 'south' ? r.y + r.h : r.y }
    : { x: side === 'east' ? r.x + r.w : r.x, y: along };
}

export interface RouteResult {
  /** абсолютные waypoints (без конечных точек) для каждого ребра */
  paths: Map<string, Pt[]>;
  /** жгуты: ключ группы → id рёбер (общий ствол) */
  busGroups: Map<string, string[]>;
  /** подписи жгутных рёбер: edgeId → geometry x ∈ [-1,1] (вне ствола) */
  labelPos: Map<string, number>;
}

export function routeEdges(
  graph: LayoutGraph,
  layout: LayoutResult,
  opts: LayoutOptions = DEFAULT_OPTIONS,
): RouteResult {
  const nodeById = (id: string): LNode => {
    const n = graph.nodes.get(id);
    if (!n) throw new Error(`unknown node ${id}`);
    return n;
  };
  const nodeSize = (id: string): { x: number; y: number; w: number; h: number } => {
    const base = nodeById(id);
    const s = layout.sizes.get(id);
    return s ? { x: base.x, y: base.y, w: s.w, h: s.h } : { x: base.x, y: base.y, w: base.w, h: base.h };
  };

  /** цепочка якорей от u к v через общий уровень-пространство */
  const anchorChain = (u: string, v: string): string[] => {
    const chainOf = (start: string): string[] => {
      const chain: string[] = [start];
      let cur = start;
      const guard = new Set<string>();
      while (true) {
        const p = nodeById(cur).parentId;
        if (!p || guard.has(cur)) {
          chain.push('__root__');
          break;
        }
        guard.add(cur);
        chain.push(p);
        cur = p;
      }
      return chain;
    };
    const chainU = chainOf(u);
    const chainV = chainOf(v);
    const setU = new Set(chainU);
    const lca = chainV.find((id) => setU.has(id)) ?? '__root__';
    const upPart = chainU.slice(0, chainU.indexOf(lca));
    const vPart = chainV.slice(0, chainV.indexOf(lca)).reverse();
    return [u, ...upPart.slice(1), ...vPart, v].filter((id, i, arr) => i === 0 || id !== arr[i - 1]);
  };

  /** сторона по семантическим полосам; внутри одной полосы — по строкам (y),
   *  в одной строке — напрямую (east/west), если между узлами нет других узлов,
   *  иначе через коридор (south) — линия не сквозь элементы */
  const sideBetween = (aId: string, bId: string): Side => {
    const ba = layout.bandOf.get(aId) ?? 1;
    const bb = layout.bandOf.get(bId) ?? 1;
    if (bb > ba) return 'south';
    if (bb < ba) return 'north';
    const ra = nodeSize(aId);
    const rb = nodeSize(bId);
    const dy = rb.y + rb.h / 2 - (ra.y + ra.h / 2);
    if (Math.abs(dy) > Math.max(120, ra.h / 2 + rb.h / 2)) {
      return dy > 0 ? 'south' : 'north';
    }
    // одна строка: прямое соединение допускаем только если чиста ВСЯ зона
    // Z-обвода (объединение y-полос узлов ± clearance) — иначе вертикальный
    // перемык или горизонталь у края ряда цепляет соседние коробки
    const left = ra.x + ra.w / 2 <= rb.x + rb.w / 2 ? ra : rb;
    const right = left === ra ? rb : ra;
    const x0 = left.x + left.w;
    const x1 = right.x;
    const cClr = opts.clearance + 1;
    const yLo = Math.min(ra.y, rb.y) - cClr;
    const yHi = Math.max(ra.y + ra.h, rb.y + rb.h) + cClr;
    for (const n of graph.nodes.values()) {
      if (n.id === aId || n.id === bId) continue;
      if (n.kind === 'boundary') continue; // контуры — фон, но их содержимое — препятствие
      const sz = layout.sizes.get(n.id);
      const nw = sz?.w ?? n.w;
      const nh = sz?.h ?? n.h;
      if (n.x + nw + cClr > x0 && n.x - cClr < x1 && n.y + nh + cClr > yLo && n.y - cClr < yHi) {
        return 'south'; // между узлами есть элементы — через коридор
      }
    }
    return right === rb ? 'east' : 'west';
  };

  /** занят ли прямой горизонтальный прокол между узлом и его границей
   *  (листья всех уровней: линия не должна касаться элементов) */
  const pierceHorizontalBlocked = (inner: string, container: string, side: Side): boolean => {
    const ri = nodeSize(inner);
    const rc = nodeSize(container);
    const c = opts.clearance + 1;
    const xIn = side === 'east' ? ri.x + ri.w : ri.x;
    const xOut = side === 'east' ? rc.x + rc.w : rc.x;
    const lo = Math.min(xIn, xOut);
    const hi = Math.max(xIn, xOut);
    const yLo = ri.y - c;
    const yHi = ri.y + ri.h + c;
    for (const n of graph.nodes.values()) {
      if (n.id === inner || n.id === container) continue;
      if (n.kind === 'boundary') continue;
      const sz = layout.sizes.get(n.id);
      const nw = sz?.w ?? n.w;
      const nh = sz?.h ?? n.h;
      if (n.x + nw + c > lo && n.x - c < hi && n.y + nh + c > yLo && n.y - c < yHi) return true;
    }
    return false;
  };

  /** прокол занят — уходим в коридор ниже/выше по положению якоря */
  const fallbackPierceSide = (container: string, anchor: string): Side => {
    const rc = nodeSize(container);
    const ra = nodeSize(anchor);
    return ra.y + ra.h / 2 > rc.y + rc.h / 2 ? 'south' : 'north';
  };

  /** цепочка коридоров уровня от полосы bandA к bandB (по фактическим коридорам) */
  const corridorChainRef = (
    levelId: string,
    bandA: number,
    bandB: number,
  ): { key: string; bandFrom: number; bandTo: number }[] => {
    const levelCorridors = layout.corridors.filter((c) => c.levelId === levelId);
    const chain: { key: string; bandFrom: number; bandTo: number }[] = [];
    let cur = bandA;
    const guard = new Set<number>();
    while (cur !== bandB && !guard.has(cur)) {
      guard.add(cur);
      const next =
        levelCorridors.find((c) => c.bandFrom === cur && c.bandTo <= bandB) ??
        levelCorridors.find((c) => c.bandTo === cur && c.bandFrom >= bandB) ??
        levelCorridors.find((c) => c.bandFrom === cur) ??
        levelCorridors.find((c) => c.bandTo === cur);
      if (!next) break;
      chain.push({
        key: `${levelId}#${next.bandFrom}->${next.bandTo}`,
        bandFrom: next.bandFrom,
        bandTo: next.bandTo,
      });
      cur = next.bandFrom === cur ? next.bandTo : next.bandFrom;
    }
    return chain;
  };

  // --- планы ---
  const plans: Plan[] = [];
  for (const e of graph.edges) {
    const anchors = anchorChain(e.sourceId, e.targetId);
    const steps: PlanStep[] = [];
    for (let i = 0; i + 1 < anchors.length; i++) {
      const a = anchors[i]!;
      const b = anchors[i + 1]!;
      const aNode = nodeById(a);
      const bNode = nodeById(b);
      if (aNode.parentId === b) {
        const nextAnchor = anchors[i + 2] ?? anchors[i - 1] ?? b;
        let side = sideBetween(b, nextAnchor);
        // прямой горизонтальный прокол может пройти сквозь соседей внутри
        // границы — тогда уходим в коридор (вертикальный прокол с обходом)
        if (!isVertical(side) && pierceHorizontalBlocked(a, b, side)) {
          side = fallbackPierceSide(b, nextAnchor);
        }
        steps.push({ kind: 'pierce', from: a, to: b, side, slotNode: a });
      } else if (bNode.parentId === a) {
        const prevAnchor = anchors[i - 1] ?? anchors[i + 2] ?? a;
        let side = sideBetween(a, prevAnchor);
        if (!isVertical(side) && pierceHorizontalBlocked(b, a, side)) {
          side = fallbackPierceSide(a, prevAnchor);
        }
        steps.push({ kind: 'pierce', from: a, to: b, side, slotNode: b });
      } else {
        const fromSide = sideBetween(a, b);
        const toSide = opposite(fromSide);
        const la = layout.levelOf.get(a) ?? '__root__';
        const corridors = corridorChainRef(
          la,
          layout.bandOf.get(a) ?? 1,
          layout.bandOf.get(b) ?? 1,
        );
        steps.push({ kind: 'level', from: a, to: b, fromSide, toSide, corridors });
      }
    }
    plans.push({ edgeId: e.id, steps });
  }

  // --- жгуты: веер из одного элемента в одну сторону объединяется в общий ствол ---
  // группа = (владелец слота выхода, сторона); условие читаемости: подписи
  // выставляются на индивидуальные участки пути (не на ствол) — см. labelPos ниже
  interface BusGroup {
    key: string;
    /** источник веера (реальный элемент) */
    source: string;
    /** где сливаются: бортик границы (для рёбер изнутри) либо сам источник */
    owner: string;
    side: Side;
    edgeIds: string[];
  }
  const busGroupsByKey = new Map<string, BusGroup>();
  for (const p of plans) {
    const first = p.steps[0];
    if (!first) continue;
    // источник веера и сторона выхода
    const source = first.kind === 'pierce' ? first.slotNode : first.from;
    const side = first.kind === 'pierce' ? first.side : first.fromSide;
    // точка слияния: первый level-шаг (бортик границы), иначе сам источник
    const levelStep = p.steps.find((st) => st.kind === 'level');
    const owner = levelStep ? (levelStep as Extract<PlanStep, { kind: 'level' }>).from : source;
    // группа = (источник, сторона, точка слияния): внутренний и внешний веер
    // одного элемента сливается в разных местах — это разные жгуты
    const key = `${source}\u0000${side}\u0000${owner}`;
    const g = busGroupsByKey.get(key) ?? { key, source, owner, side, edgeIds: [] };
    g.edgeIds.push(p.edgeId);
    busGroupsByKey.set(key, g);
  }
  const buses: BusGroup[] = [...busGroupsByKey.values()].filter(
    (g) => g.edgeIds.length >= Math.max(2, opts.busThreshold),
  );
  const busGroupOfEdge = new Map<string, BusGroup>();
  for (const g of buses) {
    for (const id of g.edgeIds) busGroupOfEdge.set(id, g);
  }

  // --- слоты: pierce всегда; level exit — только если шаг первый или предыдущий тоже level ---
  const slotRequests: SlotRequest[] = [];
  for (const p of plans) {
    const bus = busGroupOfEdge.get(p.edgeId);
    for (let i = 0; i < p.steps.length; i++) {
      const s = p.steps[i]!;
      if (s.kind === 'pierce') {
        // выходы из сервиса остаются индивидуальными (короткие)
        slotRequests.push({ nodeId: s.slotNode, side: s.side, edgeId: p.edgeId, sortX: 0 });
      } else {
        const prev = i > 0 ? p.steps[i - 1] : null;
        if (!prev || prev.kind === 'level') {
          if (bus && s.from === bus.owner && s.fromSide === bus.side) {
            continue; // жгут: один общий слот на бортике, добавим ниже
          }
          slotRequests.push({
            nodeId: s.from,
            side: s.fromSide,
            edgeId: p.edgeId,
            sortX: centerX(s.to),
          });
        }
        slotRequests.push({
          nodeId: s.to,
          side: s.toSide,
          edgeId: p.edgeId,
          sortX: centerX(s.from),
        });
      }
    }
  }
  // жгутный слот на точке слияния: один на группу, sortX — медиана центров целей
  for (const g of buses) {
    const targets = g.edgeIds.map((id) => {
      const e = graph.edges.find((ee) => ee.id === id)!;
      return centerX(e.sourceId === g.source ? e.targetId : e.sourceId);
    });
    targets.sort((a, b) => a - b);
    const sortX = targets[Math.floor(targets.length / 2)]!;
    slotRequests.push({ nodeId: g.owner, side: g.side, edgeId: g.key, sortX });
  }

  function centerX(id: string): number {
    const r = nodeSize(id);
    return r.x + r.w / 2;
  }

  const slotPos = new Map<string, number>(); // `edgeId|nodeId|side` → координата вдоль стороны
  {
    const byNodeSide = new Map<string, SlotRequest[]>();
    for (const req of slotRequests) {
      const k = `${req.nodeId}|${req.side}`;
      (byNodeSide.get(k) ?? byNodeSide.set(k, []).get(k)!).push(req);
    }
    for (const [k, reqs] of byNodeSide) {
      const [nodeId, side] = k.split('|') as [string, Side];
      const r = nodeSize(nodeId);
      const horizontal = isVertical(side);
      reqs.sort((p, q) => p.sortX - q.sortX || (p.edgeId < q.edgeId ? -1 : p.edgeId > q.edgeId ? 1 : 0));
      reqs.forEach((req, i) => {
        const t = (i + 0.5) / reqs.length;
        const along = horizontal ? r.x + r.w * t : r.y + r.h * t;
        slotPos.set(`${req.edgeId}|${nodeId}|${side}`, along);
      });
    }
    // жгут: общий ствол на точке слияния (бортик границы), размножаем на все рёбра группы
    for (const g of buses) {
      const trunk = slotPos.get(`${g.key}|${g.owner}|${g.side}`);
      if (trunk === undefined) continue;
      for (const id of g.edgeIds) {
        slotPos.set(`${id}|${g.owner}|${g.side}`, trunk);
      }
    }
  }

  const obstaclesAt = (
    levelId: string,
    y0: number,
    y1: number,
    ...alsoAvoid: string[]
  ): { l: number; r: number }[] => {
    void levelId;
    // препятствия — ВСЕ листья глобально (не только свой уровень): линия не
    // должна касаться элементов и внутри вложенных границ; контуры границ — фон.
    // Прямоугольники раздуваем на clearance (+1 — запас на округление в файле).
    const minY = Math.min(y0, y1);
    const maxY = Math.max(y0, y1);
    const avoidSet = new Set(alsoAvoid);
    const c = opts.clearance + 1;
    const rects: { l: number; r: number }[] = [];
    for (const n of graph.nodes.values()) {
      if (avoidSet.has(n.id)) continue;
      if (n.kind === 'boundary') continue;
      const s = layout.sizes.get(n.id);
      const nw = s?.w ?? n.w;
      const nh = s?.h ?? n.h;
      if (maxY > n.y - c && minY < n.y + nh + c) rects.push({ l: n.x - c, r: n.x + nw + c });
    }
    return rects;
  };

  const collidesAt = (
    levelId: string,
    x: number,
    y0: number,
    y1: number,
    ...alsoAvoid: string[]
  ): boolean => obstaclesAt(levelId, y0, y1, ...alsoAvoid).some((rc) => x > rc.l && x < rc.r);

  // уже проложенные вертикали: новые линии разойдутся в канале с шагом edgeSpacing
  const routedVerts: { x: number; y0: number; y1: number }[] = [];
  const lineCrowded = (x: number, y0: number, y1: number): boolean =>

    routedVerts.some(
      (v) => Math.abs(v.x - x) < opts.edgeSpacing - 2 && Math.max(y0, v.y0) < Math.min(y1, v.y1),
    );

  const clearVertical = (
    levelId: string,
    x: number,
    y0: number,
    y1: number,
    ...alsoAvoid: string[]
  ): number => {
    const rects = obstaclesAt(levelId, y0, y1, ...alsoAvoid);
    const collides = (cx: number): boolean =>
      rects.some((rc) => cx > rc.l && cx < rc.r);
    // микроскан внутри канала: разойтись с уже проложенными линиями
    const spread = (base: number): number => {
      for (const d of [0, opts.edgeSpacing, -opts.edgeSpacing, opts.edgeSpacing * 2, -opts.edgeSpacing * 2]) {
        const c = base + d;
        if (!collides(c) && !lineCrowded(c, Math.min(y0, y1), Math.max(y0, y1))) return c;
      }
      return base;
    };
    if (!collides(x)) return spread(x);
    // кандидаты: центры зазоров между объединёнными интервалами + за краями
    rects.sort((p, q) => p.l - q.l);
    const merged: { l: number; r: number }[] = [];
    for (const rc of rects) {
      const last = merged[merged.length - 1];
      if (last && rc.l <= last.r) last.r = Math.max(last.r, rc.r);
      else merged.push({ ...rc });
    }
    const cands: number[] = [];
    if (merged.length > 0) {
      cands.push(merged[0]!.l - 14, merged[merged.length - 1]!.r + 14);
      for (let i = 0; i + 1 < merged.length; i++) {
        cands.push((merged[i]!.r + merged[i + 1]!.l) / 2);
      }
    }
    cands.sort((p, q) => Math.abs(p - x) - Math.abs(q - x));
    for (const c of cands) {
      if (!collides(c)) return spread(c);
    }
    for (let d = 10; d <= 600; d += 10) {
      if (!collides(x - d)) return x - d;
      if (!collides(x + d)) return x + d;
    }
    return x;
  };

  /** горизонтальный сегмент с nudge от узлов (все листья, зазор clearance) */
  const clearHorizontal = (
    levelId: string,
    y: number,
    x0: number,
    x1: number,
    ...alsoAvoid: string[]
  ): number => {
    void levelId;
    const minX = Math.min(x0, x1);
    const maxX = Math.max(x0, x1);
    const avoidSet = new Set(alsoAvoid);
    const c = opts.clearance + 1;
    const collides = (cy: number): boolean => {
      for (const n of graph.nodes.values()) {
        if (avoidSet.has(n.id)) continue;
        if (n.kind === 'boundary') continue;
        const s = layout.sizes.get(n.id);
        const nw = s?.w ?? n.w;
        const nh = s?.h ?? n.h;
        if (cy > n.y - c && cy < n.y + nh + c && maxX > n.x - c && minX < n.x + nw + c) return true;
      }
      return false;
    };
    if (!collides(y)) return y;
    for (let d = 10; d <= 400; d += 10) {
      if (!collides(y - d)) return y - d;
      if (!collides(y + d)) return y + d;
    }
    return y;
  };

  // --- лейны: регистрация по effective exitX (pierce → его x) ---
  interface SimState {
    curX: number;
    curY: number;
    onBorderVertical: boolean; // стоим на вертикальной границе (y = границе узла)
    onBorderHorizontal: boolean;
  }
  const lanesByCorridor = new Map<string, CorridorRequest[]>();
  const simTrack: { plan: Plan; states: SimState[] }[] = [];

  for (const p of plans) {
    const states: SimState[] = [];
    let curX = 0;
    let curY = 0;
    let onV = false;
    let onH = false;
    for (let i = 0; i < p.steps.length; i++) {
      // состояние ДО шага — его использует генерация пути
      states.push({ curX, curY, onBorderVertical: onV, onBorderHorizontal: onH });
      const s = p.steps[i]!;
      if (s.kind === 'pierce') {
        const along = slotPos.get(`${p.edgeId}|${s.slotNode}|${s.side}`);
        const r = nodeSize(s.slotNode);
        if (isVertical(s.side)) {
          curX = along ?? r.x + r.w / 2;
          const border = nodeSize(s.to);
          curY = s.side === 'south' ? border.y + border.h : border.y;
          onV = true;
          onH = false;
        } else {
          curY = along ?? r.y + r.h / 2;
          const border = nodeSize(s.to);
          curX = s.side === 'east' ? border.x + border.w : border.x;
          onV = false;
          onH = true;
        }
      } else {
        const fromR = nodeSize(s.from);
        const toR = nodeSize(s.to);
        const bus = busGroupOfEdge.get(p.edgeId);
        if (isVertical(s.fromSide)) {
          const exitY = s.fromSide === 'south' ? fromR.y + fromR.h : fromR.y;
          const entryY = s.toSide === 'south' ? toR.y + toR.h : toR.y;
          // жгут: выход по общему стволу на точке слияния
          const busTrunk =
            bus && s.from === bus.owner && s.fromSide === bus.side
              ? slotPos.get(`${bus.key}|${bus.owner}|${bus.side}`)
              : undefined;
          const exitX =
            busTrunk ??
            (onV
              ? curX
              : (slotPos.get(`${p.edgeId}|${s.from}|${s.fromSide}`) ?? fromR.x + fromR.w / 2));
          const entryX = slotPos.get(`${p.edgeId}|${s.to}|${s.toSide}`) ?? toR.x + toR.w / 2;
          const down = s.fromSide === 'south';
          const levelId = layout.levelOf.get(s.from) ?? '__root__';
          const viaMap = layout.via.get(levelId)?.get(p.edgeId);
          const pitch = layout.pitchByLevel.get(levelId) ?? 300;
          /**
           * via с прилипанием к колонке выхода/входа — НО только если якорь
           * свободен в промежуточном ряду; иначе остаётся канал (без входа сквозь узел)
           */
          const snapViaSafe = (
            raw: number | undefined,
            anchor: number,
            layerIdx: number,
          ): number => {
            if (raw === undefined) return anchor;
            // y-диапазон промежуточного ряда: между коридорами (row span)
            const above = layout.corridors.find(
              (c) => c.levelId === levelId && c.bandTo === layerIdx,
            );
            const below = layout.corridors.find(
              (c) => c.levelId === levelId && c.bandFrom === layerIdx,
            );
            const y0 = above ? above.yBottom : -Infinity;
            const y1 = below ? below.yTop : Infinity;
            const anchorClear = !collidesAt(levelId, anchor, y0, y1, s.from, s.to);
            if (Math.abs(raw - anchor) < pitch / 3 && anchorClear) return anchor;
            const rawClear = !collidesAt(levelId, raw, y0, y1, s.from, s.to);
            if (rawClear) return raw;
            if (anchorClear) return anchor;
            // оба заняты — ближайший свободный канал
            return clearVertical(levelId, anchor, y0, y1, s.from, s.to);
          };
          let prevX = exitX;
          s.corridors.forEach((c, ci) => {
            // фактические x входа/выхода на этом коридоре (via-снап с проверкой
            // свободности промежуточного ряда); вход продолжает выход предыдущего
            // промежуточный слой = общий band соседних коридоров (для восходящих
            // цепочек это bandFrom, для нисходящих — bandTo)
            const sharedBand = (prev?: { bandFrom: number; bandTo: number }, cur?: { bandFrom: number; bandTo: number }): number | undefined => {
              if (!prev || !cur) return undefined;
              if (prev.bandFrom === cur.bandTo) return prev.bandFrom;
              if (prev.bandTo === cur.bandFrom) return prev.bandTo;
              return prev.bandTo;
            };
            const viaBandIn = ci === 0 ? undefined : sharedBand(s.corridors[ci - 1]!, c);
            const viaBandOut =
              ci === s.corridors.length - 1 ? undefined : sharedBand(c, s.corridors[ci + 1]!);
            const xIn =
              ci === 0
                ? exitX
                : snapViaSafe(
                    viaBandIn === undefined ? undefined : viaMap?.get(viaBandIn),
                    prevX,
                    viaBandIn ?? s.corridors[ci - 1]!.bandTo,
                  );
            const xOut =
              viaBandOut === undefined
                ? entryX
                : snapViaSafe(viaMap?.get(viaBandOut), entryX, viaBandOut);
            prevX = xOut;
            const req: CorridorRequest = {
              key: c.key,
              edgeId: p.edgeId,
              exitX: xIn,
              entryX: xOut,
              down,
            };
            (lanesByCorridor.get(c.key) ?? lanesByCorridor.set(c.key, []).get(c.key)!).push(req);
          });
          // объезд одного ряда (между узлами есть элементы): лейн в коридоре
          // ниже слоя, иначе выше — линия не блуждает у края ряда
          if (s.corridors.length === 0 && Math.abs(exitY - entryY) > 2) {
            const lIdx = layout.bandOf.get(s.from) ?? 0;
            const lvl = layout.levelOf.get(s.from) ?? '__root__';
            const below = layout.corridors.find(
              (c) => c.levelId === lvl && c.bandFrom === lIdx,
            );
            const above = layout.corridors.find(
              (c) => c.levelId === lvl && c.bandTo === lIdx,
            );
            const detour = below ?? above;
            if (detour) {
              const key = `${lvl}#${detour.bandFrom}->${detour.bandTo}`;
              (lanesByCorridor.get(key) ?? lanesByCorridor.set(key, []).get(key)!).push({
                key,
                edgeId: p.edgeId,
                exitX,
                entryX,
                down: exitY < entryY,
              });
            }
          }
          curX = entryX;
          curY = entryY;
          onV = true;
          onH = false;
        } else {
          const exitY = onH ? curY : slotPos.get(`${p.edgeId}|${s.from}|${s.fromSide}`) ?? fromR.y + fromR.h / 2;
          const entryY = slotPos.get(`${p.edgeId}|${s.to}|${s.toSide}`) ?? toR.y + toR.h / 2;
          curX = s.toSide === 'east' ? toR.x + toR.w : toR.x;
          curY = entryY;
          onV = false;
          onH = true;
        }
      }
    }
    simTrack.push({ plan: p, states });
  }

  const laneY = new Map<string, number>(); // `edgeId|corridorKey` → y
  for (const [key, reqs] of lanesByCorridor) {
    const corridor = layout.corridors.find((c) => `${c.levelId}#${c.bandFrom}->${c.bandTo}` === key);
    if (!corridor) continue;
    // направление: вниз — лейны от низа коридора (цели ниже), вверх — от верха
    const down = reqs.filter((r) => r.down);
    const up = reqs.filter((r) => !r.down);
    const assign = (reqGroup: CorridorRequest[], fromTop: boolean) => {
      // жгуты: вся группа получает ОДИН общий лейн (ствол + общий хребет),
      // отдельные рёбра — по одному лейну
      interface SortItem {
        sortExit: number;
        sortEntry: number;
        reqs: CorridorRequest[];
      }
      const items: SortItem[] = [];
      const seen = new Set<string>();
      for (const r of reqGroup) {
        if (seen.has(r.edgeId)) continue;
        const bus = busGroupOfEdge.get(r.edgeId);
        const members = bus
          ? reqGroup.filter((rr) => busGroupOfEdge.get(rr.edgeId) === bus)
          : [r];
        for (const m of members) seen.add(m.edgeId);
        const entries = members.map((m) => m.entryX).sort((a, b) => a - b);
        items.push({
          sortExit: members[0]!.exitX,
          sortEntry: entries[Math.floor(entries.length / 2)]!,
          reqs: members,
        });
      }
      items.sort(
        (p, q) => p.sortExit - q.sortExit || p.sortEntry - q.sortEntry ||
          (p.reqs[0]!.edgeId < q.reqs[0]!.edgeId ? -1 : 1),
      );
      const K = items.length;
      // отступ лейнов от рядов: крайний лейн не ближе clearance (+2 на округление)
      const laneInset = opts.clearance + 2;
      const usable = Math.max(opts.edgeSpacing, corridor.yBottom - corridor.yTop - 2 * laneInset);
      items.forEach((item, i) => {
        const y = fromTop
          ? corridor.yTop + laneInset + ((i + 0.5) * usable) / K
          : corridor.yBottom - laneInset - ((i + 0.5) * usable) / K;
        for (const r of item.reqs) laneY.set(`${r.edgeId}|${key}`, y);
      });
    };
    assign(down, false);
    assign(up, true);
  }

  // --- nudge вертикалей: кандидаты — зазоры между узлами ряда (сетка), затем ±10 ---
  /** прямоугольники-препятствия уровня в y-диапазоне */
  // --- гарантия зазора: финальный сдвиг внутренних сегментов с нарушениями ---
  // (джоги вдоль рядов, соединения у краёв — всё, что не покрыто каналами)
  const edgeById = new Map(graph.edges.map((e) => [e.id, e]));
  const CLR_FIX = opts.clearance + 1;
  const leafRects: { id: string; x: number; y: number; w: number; h: number }[] = [];
  for (const n of graph.nodes.values()) {
    if (n.kind === 'boundary') continue;
    const sz = layout.sizes.get(n.id);
    leafRects.push({ id: n.id, x: n.x, y: n.y, w: sz?.w ?? n.w, h: sz?.h ?? n.h });
  }
  // полоса заголовка границы — запретная зона для линий и подписей;
  // id = id границы: рёбра, кончающиеся на самой границе, входят через неё
  for (const n of graph.nodes.values()) {
    if (n.kind !== 'boundary') continue;
    const sz = layout.sizes.get(n.id);
    if (!sz) continue;
    const stripH = Math.max(28, opts.titleStrip);
    const onBottom = n.cell.style.entries.get('verticalAlign') === 'bottom';
    // полоса — только под сам текст заголовка (по центру), не на всю ширину:
    // вертикали могут входить в границу слева/справа от заголовка
    const title = labelOf(n.cell);
    const textW = Math.min(sz.w, Math.max(200, title.length * 9 + 60));
    leafRects.push({
      id: n.id,
      x: n.x + (sz.w - textW) / 2,
      y: onBottom ? n.y + sz.h - stripH : n.y,
      w: textW,
      h: stripH,
    });
  }
  /** ортогональный сегмент против раздутых прямоугольников листьев */
  const segHitsLeaf = (
    horiz: boolean,
    at: number,
    from: number,
    to: number,
    avoid: Set<string>,
  ): boolean => {
    for (const rc of leafRects) {
      if (avoid.has(rc.id)) continue;
      if (horiz) {
        if (
          to > rc.x - CLR_FIX &&
          from < rc.x + rc.w + CLR_FIX &&
          at > rc.y - CLR_FIX &&
          at < rc.y + rc.h + CLR_FIX
        ) {
          return true;
        }
      } else if (
        at > rc.x - CLR_FIX &&
        at < rc.x + rc.w + CLR_FIX &&
        to > rc.y - CLR_FIX &&
        from < rc.y + rc.h + CLR_FIX
      ) {
        return true;
      }
    }
    return false;
  };
  /**
   * Терминальный сегмент должен входить в свой узел с ближней стороны:
   * если сегмент идёт с противоположной стороны (пересекает тело узла),
   * конечная точка переносится на границу подхода. Пин в write.ts
   * вычисляется по последней точке — сторона подставится автоматически.
   */
  const trimTerminal = (
    pts: Pt[],
    rect: { x: number; y: number; w: number; h: number } | null,
    isTarget: boolean,
  ): void => {
    if (!rect || pts.length < 2) return;
    const idx = isTarget ? pts.length - 1 : 0;
    const prevIdx = isTarget ? pts.length - 2 : 1;
    const term = pts[idx]!;
    const prev = pts[prevIdx]!;
    const vert = Math.abs(term.x - prev.x) < 2;
    const horiz = Math.abs(term.y - prev.y) < 2;
    if (!vert && !horiz) return;
    if (vert) {
      // терминал на верхней/нижней границе; подход снизу/сверху?
      if (term.x < rect.x - 1 || term.x > rect.x + rect.w + 1) return;
      const fromBelow = prev.y > term.y;
      const top = rect.y;
      const bottom = rect.y + rect.h;
      const onTop = Math.abs(term.y - top) < 2;
      const onBottom = Math.abs(term.y - bottom) < 2;
      if (onTop && fromBelow && prev.y > bottom) {
        // подходит снизу к верхней границе → вход через нижнюю
        pts[idx] = { x: term.x, y: bottom };
      } else if (onBottom && !fromBelow && prev.y < top) {
        pts[idx] = { x: term.x, y: top };
      }
    } else {
      if (term.y < rect.y - 1 || term.y > rect.y + rect.h + 1) return;
      const fromRight = prev.x > term.x;
      const left = rect.x;
      const right = rect.x + rect.w;
      const onLeft = Math.abs(term.x - left) < 2;
      const onRight = Math.abs(term.x - right) < 2;
      if (onLeft && fromRight && prev.x > right) {
        pts[idx] = { x: right, y: term.y };
      } else if (onRight && !fromRight && prev.x < left) {
        pts[idx] = { x: left, y: term.y };
      }
    }
  };

  const enforceClearance = (
    ptsIn: Pt[],
    edge: { sourceId: string; targetId: string } | undefined,
    protectX?: number,
  ): Pt[] => {
    if (!edge || ptsIn.length < 3) return ptsIn;
    const avoid = new Set([edge.sourceId, edge.targetId]);
    const onProtect = (p: Pt): boolean =>
      protectX !== undefined && Math.abs(p.x - protectX) < 2;
    let pts = ptsIn.slice();
    for (let pass = 0; pass < 3; pass++) {
      let moved = false;
      for (let i = 1; i + 1 < pts.length - 1; i++) {
        const a = pts[i]!;
        const b = pts[i + 1]!;
        const horiz = Math.abs(a.y - b.y) < 2 && Math.abs(a.x - b.x) >= 2;
        const vert = Math.abs(a.x - b.x) < 2 && Math.abs(a.y - b.y) >= 2;
        if (!horiz && !vert) continue;
        // точки ствола жгута не двигаем (общий ствол всех рёбер группы)
        if (onProtect(a) || onProtect(b)) continue;
        const at = horiz ? a.y : a.x;
        const from = horiz ? Math.min(a.x, b.x) : Math.min(a.y, b.y);
        const to = horiz ? Math.max(a.x, b.x) : Math.max(a.y, b.y);
        if (!segHitsLeaf(horiz, at, from, to, avoid)) continue;
        // соседи обязаны быть перпендикулярны — иначе сдвиг сломает ортогональность
        const prev = pts[i - 1]!;
        const next = pts[i + 2]!;
        const perpOk = horiz
          ? Math.abs(prev.x - a.x) < 2 && Math.abs(next.x - b.x) < 2
          : Math.abs(prev.y - a.y) < 2 && Math.abs(next.y - b.y) < 2;
        if (!perpOk) continue;
        let found: number | null = null;
        for (let d = 10; d <= 300; d += 10) {
          if (!segHitsLeaf(horiz, at - d, from, to, avoid)) {
            found = at - d;
            break;
          }
          if (!segHitsLeaf(horiz, at + d, from, to, avoid)) {
            found = at + d;
            break;
          }
        }
        if (found === null) continue;
        if (horiz) {
          pts[i] = { x: a.x, y: found };
          pts[i + 1] = { x: b.x, y: found };
        } else {
          pts[i] = { x: found, y: a.y };
          pts[i + 1] = { x: found, y: b.y };
        }
        moved = true;
      }
      if (!moved) break;
    }
    return pts;
  };

  // --- генерация путей ---
  const paths = new Map<string, Pt[]>();
  for (const { plan: p, states } of simTrack) {
    const pts: Pt[] = [];
    let cur: Pt | null = null;
    /** x ствола жгута (если ребро в жгуте): его точки не сглаживаем/не сдвигаем */
    let protectX: number | undefined;
    for (let i = 0; i < p.steps.length; i++) {
      const s = p.steps[i]!;
      const st = states[i]!;
      if (s.kind === 'pierce') {
        const fromR = nodeSize(s.from);
        const toR = nodeSize(s.to);
        const slotR = nodeSize(s.slotNode);
        if (isVertical(s.side)) {
          // выход/вход всегда по слоту узла (пин попадает в границу узла,
          // а не в зажатый угол) — как в симуляции состояний выше
          const slotX: number =
            slotPos.get(`${p.edgeId}|${s.slotNode}|${s.side}`) ?? slotR.x + slotR.w / 2;
          const xStart: number = slotX;
          const yFrom = s.side === 'south' ? fromR.y + fromR.h : fromR.y;
          const yTo = s.side === 'south' ? toR.y + toR.h : toR.y;
          // внутренний уровень = сам контейнер (from внутри to → уровень to; иначе from)
          const innerLevel =
            nodeById(s.from).parentId === s.to ? s.to : s.from;
          const lo2 = Math.min(yFrom, yTo);
          const hi2 = Math.max(yFrom, yTo);
          // прямой прокол одним каналом по слоту
          if (!collidesAt(innerLevel, xStart, lo2, hi2, s.from, s.to, s.slotNode)) {
            pts.push({ x: xStart, y: yFrom }, { x: xStart, y: yTo });
            cur = { x: xStart, y: yTo };
            continue;
          }
          // посегментный обход: разрез по серединам внутренних коридоров уровня,
          // каждый сегмент чистится отдельно; крайние сегменты держатся на слоте
          // (пин!), промежуточные уходят в свободные каналы.
          // ВАЖНО: коридор, прилегающий к ряду источника/цели, учитываем и тогда,
          // когда его край совпадает с границей узла (узел — самый высокий в ряду),
          // иначе крайний сегмент превратится в один длинный сквозной пролёт.
          const mids = layout.corridors
            .filter((c) => {
              if (c.levelId !== innerLevel) return false;
              const mid = (c.yTop + c.yBottom) / 2;
              return mid > lo2 + 1 && mid < hi2 - 1;
            })
            .map((c) => (c.yTop + c.yBottom) / 2)
            .sort((a, b) => a - b);
          // разрезы идут в направлении пролёта (прокол вверх — mids по убыванию),
          // иначе путь зигзагает вверх-вниз по рядам
          if (yFrom > yTo) mids.reverse();
          const splitYs = [yFrom, ...mids, yTo];
          const entering = s.slotNode === s.to;
          let curX2: number = xStart;
          for (let si = 0; si + 1 < splitYs.length; si++) {
            const ya = splitYs[si]!;
            const yb = splitYs[si + 1]!;
            const pinned =
              (si === 0 && !entering) || (si + 2 === splitYs.length && entering);
            const xClr = pinned
              ? xStart
              : clearVertical(innerLevel, curX2, ya, yb, s.from, s.to, s.slotNode);
            pts.push({ x: xClr, y: ya }, { x: xClr, y: yb });
            curX2 = xClr;
          }
          cur = { x: curX2, y: yTo };
        } else {
          const alongY: number = slotPos.get(`${p.edgeId}|${s.slotNode}|${s.side}`) ?? slotR.y + slotR.h / 2;
          const y: number = cur ? cur.y : alongY;
          const xFrom = s.side === 'east' ? fromR.x + fromR.w : fromR.x;
          const xTo = s.side === 'east' ? toR.x + toR.w : toR.x;
          pts.push({ x: xFrom, y }, { x: xTo, y });
          cur = { x: xTo, y };
        }
      } else {
        const fromR = nodeSize(s.from);
        const toR = nodeSize(s.to);
        const busEm = busGroupOfEdge.get(p.edgeId);
        if (isVertical(s.fromSide)) {
          const exitY = s.fromSide === 'south' ? fromR.y + fromR.h : fromR.y;
          const entryY = s.toSide === 'south' ? toR.y + toR.h : toR.y;
          const onBorder = st.onBorderVertical && cur !== null && Math.abs(cur.y - exitY) < 2;
          const busTrunk =
            busEm && s.from === busEm.owner && s.fromSide === busEm.side
              ? slotPos.get(`${busEm.key}|${busEm.owner}|${busEm.side}`)
              : undefined;
          if (busTrunk !== undefined && protectX === undefined) protectX = busTrunk;
          const exitX =
            busTrunk ??
            (onBorder
              ? st.curX
              : (slotPos.get(`${p.edgeId}|${s.from}|${s.fromSide}`) ?? fromR.x + fromR.w / 2));
          const entryX = slotPos.get(`${p.edgeId}|${s.to}|${s.toSide}`) ?? toR.x + toR.w / 2;
          // jog к стволу (в т.ч. вдоль бортика границы для onBorder)
          if (cur && Math.abs(cur.x - exitX) > 2) {
            pts.push({ x: cur.x, y: exitY }, { x: exitX, y: exitY });
          } else if (!cur) {
            pts.push({ x: exitX, y: exitY });
          }
          if (s.corridors.length === 0) {
            // объезд одного ряда: лейн в ближайшем коридоре (ниже/выше слоя)
            const lIdx2 = layout.bandOf.get(s.from) ?? 0;
            const lvl2 = layout.levelOf.get(s.from) ?? '__root__';
            const detour2 =
              layout.corridors.find((c) => c.levelId === lvl2 && c.bandFrom === lIdx2) ??
              layout.corridors.find((c) => c.levelId === lvl2 && c.bandTo === lIdx2);
            let midY = (exitY + entryY) / 2;
            if (detour2) {
              const key2 = `${lvl2}#${detour2.bandFrom}->${detour2.bandTo}`;
              midY = laneY.get(`${p.edgeId}|${key2}`) ?? midY;
            }
            midY = clearHorizontal(lvl2, midY, exitX, entryX, s.from, s.to);
            pts.push({ x: exitX, y: midY }, { x: entryX, y: midY });
          }
          // via-опоры длинного ребра: снап к колонкам только если промежуточный
          // ряд свободен на месте якоря (иначе канал) — линия не входит сквозь узел
          const levelIdEm = layout.levelOf.get(s.from) ?? '__root__';
          const viaMap = layout.via.get(levelIdEm)?.get(p.edgeId);
          const pitchEm = layout.pitchByLevel.get(levelIdEm) ?? 300;
          const snapViaSafeEm = (
            raw: number | undefined,
            anchor: number,
            layerIdx: number,
          ): number => {
            if (raw === undefined) return anchor;
            const above = layout.corridors.find(
              (c) => c.levelId === levelIdEm && c.bandTo === layerIdx,
            );
            const below = layout.corridors.find(
              (c) => c.levelId === levelIdEm && c.bandFrom === layerIdx,
            );
            const y0 = above ? above.yBottom : -Infinity;
            const y1 = below ? below.yTop : Infinity;
            const anchorClear = !collidesAt(levelIdEm, anchor, y0, y1, s.from, s.to);
            if (Math.abs(raw - anchor) < pitchEm / 3 && anchorClear) return anchor;
            const rawClear = !collidesAt(levelIdEm, raw, y0, y1, s.from, s.to);
            if (rawClear) return raw;
            if (anchorClear) return anchor;
            return clearVertical(levelIdEm, anchor, y0, y1, s.from, s.to);
          };
          let prevXEm: number = exitX;
          for (let ci = 0; ci < s.corridors.length; ci++) {
            const c = s.corridors[ci]!;
            const corridor = layout.corridors.find(
              (cc) => `${cc.levelId}#${cc.bandFrom}->${cc.bandTo}` === c.key,
            );
            const ly =
              laneY.get(`${p.edgeId}|${c.key}`) ??
              (corridor ? (corridor.yTop + corridor.yBottom) / 2 : exitY + 40);
            // промежуточный слой = общий band соседних коридоров
            const sharedBandEm = (
              prev: { bandFrom: number; bandTo: number } | undefined,
              cur: { bandFrom: number; bandTo: number } | undefined,
            ): number | undefined => {
              if (!prev || !cur) return undefined;
              if (prev.bandFrom === cur.bandTo) return prev.bandFrom;
              if (prev.bandTo === cur.bandFrom) return prev.bandTo;
              return prev.bandTo;
            };
            const viaBandInEm = ci === 0 ? undefined : sharedBandEm(s.corridors[ci - 1]!, c);
            const viaBandOutEm =
              ci === s.corridors.length - 1
                ? undefined
                : sharedBandEm(c, s.corridors[ci + 1]!);
            const xOnLane =
              ci === 0
                ? exitX
                : snapViaSafeEm(
                    viaBandInEm === undefined ? undefined : viaMap?.get(viaBandInEm),
                    prevXEm,
                    viaBandInEm ?? s.corridors[ci - 1]!.bandTo,
                  );
            const xOffLane =
              viaBandOutEm === undefined
                ? entryX
                : snapViaSafeEm(viaMap?.get(viaBandOutEm), entryX, viaBandOutEm);
            prevXEm = xOffLane;
            pts.push({ x: xOnLane, y: ly });
            if (Math.abs(xOffLane - xOnLane) > 2) {
              pts.push({ x: xOffLane, y: ly });
            }
          }
          pts.push({ x: entryX, y: entryY });
          cur = { x: entryX, y: entryY };
        } else {
          const exitX = s.fromSide === 'east' ? fromR.x + fromR.w : fromR.x;
          const entryX = s.toSide === 'east' ? toR.x + toR.w : toR.x;
          const onBorder = st.onBorderHorizontal && cur !== null && Math.abs(cur.x - exitX) < 2;
          const exitY = onBorder ? st.curY : slotPos.get(`${p.edgeId}|${s.from}|${s.fromSide}`) ?? fromR.y + fromR.h / 2;
          const entryY = slotPos.get(`${p.edgeId}|${s.to}|${s.toSide}`) ?? toR.y + toR.h / 2;
          if (!onBorder) {
            pts.push({ x: exitX, y: exitY });
          }
          const laneX = (exitX + entryX) / 2;
          pts.push({ x: laneX, y: exitY }, { x: laneX, y: entryY }, { x: entryX, y: entryY });
          cur = { x: entryX, y: entryY };
        }
      }
    }
    const edgeEm = edgeById.get(p.edgeId);
    const avoidEm = new Set<string>(
      edgeEm ? [edgeEm.sourceId, edgeEm.targetId] : [],
    );
    // терминалы подходят к СВОЕМУ узлу с ближней стороны: сегмент, идущий
    // с противоположной стороны, обрезаем по границе подхода (не сквозь тело)
    trimTerminal(pts, edgeEm ? nodeSize(edgeEm.sourceId) : null, false);
    trimTerminal(pts, edgeEm ? nodeSize(edgeEm.targetId) : null, true);
    const finalPts = enforceClearance(
      dedupe(
        smoothMicroJogs(
          pts,
          36,
          (horiz, at, from, to) => !segHitsLeaf(horiz, at, from, to, avoidEm),
          protectX,
        ),
      ),
      edgeEm,
      protectX,
    );
    paths.set(p.edgeId, finalPts);
    // регистрируем вертикальные сегменты — следующие рёбра разойдутся с ними
    for (let i = 0; i + 1 < finalPts.length; i++) {
      const a = finalPts[i]!;
      const b = finalPts[i + 1]!;
      if (Math.abs(a.x - b.x) < 2 && Math.abs(a.y - b.y) > 8) {
        routedVerts.push({ x: a.x, y0: Math.min(a.y, b.y), y1: Math.max(a.y, b.y) });
      }
    }
  }

  // --- позиции подписей: безколлизионный подбор для КАЖДОГО ребра ---
  // подпись = рамка ~130x14 на точке пути; ищем долю f, где рамка не задевает
  // ни одну фигуру. Жгутные — тяготеют к цели (индивидуальный участок),
  // обычные — от центра пути. Куда бы ни встала — не на элементах.
  const nodeRectsAll: { id: string; x: number; y: number; w: number; h: number }[] = [];
  for (const n of graph.nodes.values()) {
    // границы-контейнеры — фон, но их полоса заголовка — препятствие
    if (layout.sizes.has(n.id)) {
      const sz = layout.sizes.get(n.id)!;
      const stripH = Math.max(28, opts.titleStrip);
      const onBottom = n.cell.style.entries.get('verticalAlign') === 'bottom';
      const title = labelOf(n.cell);
      const textW = Math.min(sz.w, Math.max(200, title.length * 9 + 60));
      nodeRectsAll.push({
        id: `__title_${n.id}`,
        x: n.x + (sz.w - textW) / 2,
        y: onBottom ? n.y + sz.h - stripH : n.y,
        w: textW,
        h: stripH,
      });
      continue;
    }
    nodeRectsAll.push({ id: n.id, x: n.x, y: n.y, w: n.w, h: n.h });
  }

  /** подпись против ЧУЖИХ линий: сегмент × рамка подписи (с запасом 3px) */
  const labelHitsLine = (cx: number, cy: number, w: number, h: number, ownId: string): boolean => {
    const l = cx - w / 2 - 3;
    const r = cx + w / 2 + 3;
    const t = cy - h / 2 - 3;
    const b = cy + h / 2 + 3;
    for (const e of graph.edges) {
      if (e.id === ownId) continue;
      const pts = paths.get(e.id);
      if (!pts) continue;
      for (let i = 0; i + 1 < pts.length; i++) {
        const a = pts[i]!;
        const c = pts[i + 1]!;
        if (Math.abs(a.x - c.x) < 2) {
          // вертикальный
          if (a.x > l && a.x < r && Math.max(a.y, c.y) > t && Math.min(a.y, c.y) < b) {
            return true;
          }
        } else if (Math.abs(a.y - c.y) < 2) {
          if (a.y > t && a.y < b && Math.max(a.x, c.x) > l && Math.min(a.x, c.x) < r) {
            return true;
          }
        }
      }
    }
    return false;
  };
  const LABEL_H = 14;
  const LABEL_PAD = 6;
  /** подпись: строки (описание по \n + технология) → размеры рамки */
  const labelLinesOf = (attrs: Record<string, string>): string[] => {
    const desc = (attrs['c4Description'] ?? attrs['desc'] ?? '')
      .replace(/&#xA;/g, '\n')
      .replace(/&amp;#xA;/g, '\n');
    const tech = attrs['c4Technology'] ?? '';
    const lines = desc
      .split('\n')
      .map((s) => s.trim())
      .filter((s) => s.length > 0);
    if (tech.trim().length > 0) lines.push(tech.trim());
    return lines;
  };
  const labelWidthOf = (lines: string[]): number => {
    if (lines.length === 0) return 130;
    const longest = Math.max(...lines.map((l) => l.length));
    return Math.max(60, Math.min(280, longest * 6));
  };
  const labelHeightOf = (lines: string[]): number =>
    Math.max(LABEL_H, lines.length * 13 + 4);

  // уже поставленные подписи: новые не должны наезжать на них
  const placedLabels: { x0: number; y0: number; x1: number; y1: number }[] = [];
  const labelHitsLabel = (cx: number, cy: number, w: number, h: number): boolean => {
    const l = cx - w / 2 - 4;
    const r = cx + w / 2 + 4;
    const t = cy - h / 2 - 4;
    const b = cy + h / 2 + 4;
    return placedLabels.some((p) => r > p.x0 && l < p.x1 && b > p.y0 && t < p.y1);
  };
  const labelHitsNode = (cx: number, cy: number, w: number, h: number): boolean => {
    const l = cx - w / 2 - LABEL_PAD;
    const r = cx + w / 2 + LABEL_PAD;
    const t = cy - h / 2 - LABEL_PAD;
    const b = cy + h / 2 + LABEL_PAD;
    return nodeRectsAll.some(
      (rc) => r > rc.x && l < rc.x + rc.w && b > rc.y && t < rc.y + rc.h,
    );
  };
  const pointAt = (pts: Pt[], f: number): Pt | null => {
    if (pts.length < 2) return null;
    const lens: number[] = [];
    let total = 0;
    for (let i = 0; i + 1 < pts.length; i++) {
      const l = Math.hypot(pts[i + 1]!.x - pts[i]!.x, pts[i + 1]!.y - pts[i]!.y);
      lens.push(l);
      total += l;
    }
    if (total < 1) return pts[0]!;
    let target = Math.max(0, Math.min(1, f)) * total;
    for (let i = 0; i < lens.length; i++) {
      if (target <= lens[i]!) {
        const t = lens[i]! === 0 ? 0 : target / lens[i]!;
        return {
          x: pts[i]!.x + t * (pts[i + 1]!.x - pts[i]!.x),
          y: pts[i]!.y + t * (pts[i + 1]!.y - pts[i]!.y),
        };
      }
      target -= lens[i]!;
    }
    return pts[pts.length - 1]!;
  };

  const labelPos = new Map<string, number>(); // edgeId → drawio geometry x ∈ [-1,1]
  const assignLabel = (edgeId: string, preferTail: boolean) => {
    const pts = paths.get(edgeId);
    if (!pts || pts.length < 2) return;
    const edge = graph.edges.find((e) => e.id === edgeId);
    const lines = edge ? labelLinesOf(edge.cell.attrs) : [];
    const w = labelWidthOf(lines);
    const h = labelHeightOf(lines);
    if (lines.length === 0) return; // без подписи — не позиционируем
    // кандидаты: жгутные — от 0.96 вниз до 0.5; обычные — от 0.5 в стороны
    const cands: number[] = [];
    if (preferTail) {
      for (let f = 0.96; f >= 0.5; f -= 0.02) cands.push(f);
    } else {
      for (let d = 0; d <= 0.45; d += 0.02) {
        cands.push(0.5 + d);
        if (d > 0) cands.push(0.5 - d);
      }
    }
    const eps = 0.004;
    let bestF: number | null = null;
    let bestScore = Infinity;
    for (const f of cands) {
      // проверяем с запасом ±eps: округление не должно заносить на узел
      const p1 = pointAt(pts, Math.max(0, f - eps));
      const p2 = pointAt(pts, Math.min(1, f + eps));
      const pt = pointAt(pts, f);
      if (!pt || !p1 || !p2) break;
      const nodeHit =
        labelHitsNode(pt.x, pt.y, w, h) ||
        labelHitsNode(p1.x, p1.y, w, h) ||
        labelHitsNode(p2.x, p2.y, w, h);
      const labelHit = labelHitsLabel(pt.x, pt.y, w, h);
      const lineHit = labelHitsLine(pt.x, pt.y, w, h, edgeId);
      if (!nodeHit && !labelHit && !lineHit) {
        bestF = f;
        break; // первый чистый кандидат (порядок уже по предпочтению)
      }
      // счёт вреда: узлы дороже линий, линии дороже подписей
      const score = (nodeHit ? 100 : 0) + (lineHit ? 20 : 0) + (labelHit ? 10 : 0);
      if (score < bestScore) {
        bestScore = score;
        bestF = f;
      }
    }
    const fChosen = bestF ?? (preferTail ? 0.95 : 0.5);
    const x = Math.max(-0.95, Math.min(0.95, 2 * fChosen - 1));
    labelPos.set(edgeId, Math.round(x * 1000) / 1000);
    // регистрируем занятую площадь
    const anchor = pointAt(pts, fChosen);
    if (anchor) {
      placedLabels.push({
        x0: anchor.x - w / 2 - 4,
        y0: anchor.y - h / 2 - 4,
        x1: anchor.x + w / 2 + 4,
        y1: anchor.y + h / 2 + 4,
      });
    }
  };
  for (const p of plans) {
    assignLabel(p.edgeId, busGroupOfEdge.has(p.edgeId));
  }

  const busGroups = new Map<string, string[]>();
  for (const g of buses) busGroups.set(g.key, g.edgeIds);

  return { paths, busGroups, labelPos };
}

/**
 * Сглаживание внутренних микрозигзагов: «вверх-чуть-вбок-вверх», окружённый
 * горизонтальями с обеих сторон (иначе срежется угол у якоря/узла).
 * clear (опционально): проверка «сегмент не задевает элементы» — сливать
 * зигзаг в одну линию можно только если новая линия чиста (зазор от вершин).
 * protectX (опционально): x ствола жгута — точки на нём не сглаживаются
 * (общий ствол группы обязан оставаться общей точкой всех рёбер жгута).
 */
export function smoothMicroJogs(
  ptsIn: Pt[],
  tol: number,
  clear?: (horiz: boolean, at: number, from: number, to: number) => boolean,
  protectX?: number,
): Pt[] {
  const ok = (horiz: boolean, at: number, from: number, to: number): boolean =>
    clear ? clear(horiz, at, from, to) : true;
  const onProtect = (...ps: Pt[]): boolean =>
    protectX !== undefined && ps.some((q) => Math.abs(q.x - protectX) < 2);
  const pts = ptsIn.slice();
  let changed = true;
  let guard = 0;
  while (changed && guard++ < 10) {
    changed = false;
    for (let i = 2; i + 3 < pts.length + 1; i++) {
      if (i + 2 >= pts.length) break;
      const a = pts[i - 1]!;
      const b = pts[i]!;
      const c = pts[i + 1]!;
      const d = pts[i + 2]!;
      const v1 = Math.abs(a.x - b.x) < 2;
      const h = Math.abs(b.y - c.y) < 2;
      const v2 = Math.abs(c.x - d.x) < 2;
      if (!v1 || !h || !v2) continue;
      if (Math.abs(a.x - c.x) >= tol) continue;
      // только внутренний зигзаг: слева в `a` приходит горизонталь,
      // справа из `d` уходит горизонталь (иначе трогаем якорные точки)
      const before = pts[i - 2];
      const after = pts[i + 3];
      if (!before || Math.abs(before.y - a.y) >= 2) continue;
      if (!after || Math.abs(after.y - d.y) >= 2) continue;
      const x = (a.x + c.x) / 2;
      // точки ствола жгута не двигаем
      if (onProtect(a, b, c, d)) continue;
      // новый прямой прогон не должен касаться элементов (исходные каналы чисты,
      // но их средина может проходить сквозь чужую коробку)
      const yLo = Math.min(a.y, d.y);
      const yHi = Math.max(a.y, d.y);
      if (
        !ok(false, x, yLo, yHi) ||
        !ok(true, a.y, Math.min(before.x, x), Math.max(before.x, x)) ||
        !ok(true, d.y, Math.min(after.x, x), Math.max(after.x, x))
      ) {
        continue;
      }
      pts.splice(i - 1, 4, { x, y: a.y }, { x, y: d.y });
      changed = true;
      break;
    }
  }
  // аналогично для горизонтального направления
  changed = true;
  guard = 0;
  while (changed && guard++ < 10) {
    changed = false;
    for (let i = 2; i + 2 < pts.length; i++) {
      const a = pts[i - 1]!;
      const b = pts[i]!;
      const c = pts[i + 1]!;
      const d = pts[i + 2]!;
      const h1 = Math.abs(a.y - b.y) < 2;
      const v = Math.abs(b.x - c.x) < 2;
      const h2 = Math.abs(c.y - d.y) < 2;
      if (!h1 || !v || !h2) continue;
      if (Math.abs(a.y - c.y) >= tol) continue;
      const before = pts[i - 2];
      const after = pts[i + 3];
      if (!before || Math.abs(before.x - a.x) >= 2) continue;
      if (!after || Math.abs(after.x - d.x) >= 2) continue;
      const y = (a.y + c.y) / 2;
      // точки ствола жгута не двигаем
      if (onProtect(a, b, c, d)) continue;
      const xLo = Math.min(a.x, d.x);
      const xHi = Math.max(a.x, d.x);
      if (
        !ok(true, y, xLo, xHi) ||
        !ok(false, a.x, Math.min(before.y, y), Math.max(before.y, y)) ||
        !ok(false, d.x, Math.min(after.y, y), Math.max(after.y, y))
      ) {
        continue;
      }
      pts.splice(i - 1, 4, { x: a.x, y }, { x: d.x, y });
      changed = true;
      break;
    }
  }
  return pts;
}

function dedupe(pts: Pt[]): Pt[] {
  const out: Pt[] = [];
  for (const p of pts) {
    const prev = out[out.length - 1];
    if (prev && Math.abs(prev.x - p.x) < 2 && Math.abs(prev.y - p.y) < 2) continue;
    out.push(p);
  }
  const cleaned: Pt[] = [];
  for (const p of out) {
    while (cleaned.length >= 2) {
      const a = cleaned[cleaned.length - 2]!;
      const b = cleaned[cleaned.length - 1]!;
      const collinear =
        (Math.abs(a.x - b.x) < 2 && Math.abs(b.x - p.x) < 2) ||
        (Math.abs(a.y - b.y) < 2 && Math.abs(b.y - p.y) < 2);
      if (collinear) cleaned.pop();
      else break;
    }
    cleaned.push(p);
  }
  return cleaned;
}
