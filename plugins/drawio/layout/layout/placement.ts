import {graphRanks} from './ranks.js';
import type { LayoutGraph, LNode } from '../graph.js';
import type { NodeKind } from '../classify.js';
import { mulberry32 } from '../geometry.js';

export interface LayoutOptions {
  seed: number;
  nodeGap: number;
  bandGap: number;
  edgeSpacing: number;
  boundaryPadding: number;
  titleStrip: number;
  multiStart: number;
  /** максимальная ширина строки полосы — узлы переносятся на новую строку */
  maxRowWidth: number;
  rowGap: number;
  /** минимум рёбер из одного элемента в одну сторону для объединения в жгут */
  busThreshold: number;
  /**
   * Минимальный зазор сегментов рёбер от прямоугольников чужих вершин.
   * Единая константа: по ней работает солвер и по умолчанию scripts/check-clearance.ts.
   */
  clearance: number;
}

/** Зазор «линия не касается элемента»: значение по умолчанию для солвера и проверщика. */
export const DEFAULT_CLEARANCE = 12;

export const DEFAULT_OPTIONS: LayoutOptions = {
  seed: 42,
  nodeGap: 60,
  bandGap: 120,
  edgeSpacing: 16,
  boundaryPadding: 50,
  titleStrip: 46,
  multiStart: 6,
  maxRowWidth: 3600,
  rowGap: 70,
  busThreshold: 4,
  clearance: DEFAULT_CLEARANCE,
};

export interface Corridor {
  levelId: string;
  bandFrom: number;
  bandTo: number;
  /** абсолютные y-границы коридора */
  yTop: number;
  yBottom: number;
}

export interface LayoutResult {
  /** абсолютные левые-верхние координаты вершин после раскладки */
  positions: Map<string, { x: number; y: number }>;
  /** новые размеры границ */
  sizes: Map<string, { w: number; h: number }>;
  /** коридоры для трассировки */
  corridors: Corridor[];
  /** уровень (boundary id или '__root__') каждой вершины */
  levelOf: Map<string, string>;
  /** индекс полосы вершины внутри её уровня */
  bandOf: Map<string, number>;
  /**
   * Опорные x для длинных рёбер (через ≥2 слоя): levelId → edgeKey → layerIndex → x.
   * Гарантированные зазоры между узлами промежуточных строк (dummy-узлы Sugiyama).
   */
  via: Map<string, Map<string, Map<number, number>>>;
  /** шаг сетки колонок по уровням (для снаппинга трасс) */
  pitchByLevel: Map<string, number>;
}

interface Banded {
  id: string;
  kind: NodeKind;
  w: number;
  h: number;
  /** стартовый порядок: из текущей раскладки файла */
  x0: number;
  band: number;
}

interface LevelResult {
  levelId: string;
  /** локальные координаты содержимого уровня (относительно (0,0) контента) */
  positions: Map<string, { x: number; y: number }>;
  /** размеры границ-членов уровня (границы с собственным уровнем) */
  childSizes: Map<string, { w: number; h: number }>;
  /** коридоры в локальных координатах */
  corridors: Omit<Corridor, 'levelId'>[];
  bandOf: Map<string, number>;
  /** опорные x длинных рёбер: edgeKey → layerIndex → x */
  edgeVia: Map<string, Map<number, number>>;
  /** шаг сетки колонок уровня */
  pitch: number;
  contentW: number;
  contentH: number;
}

/** Семантический индекс полосы: меньше — выше на схеме. */
function bandIndex(kind: NodeKind, isRoot: boolean): number {
  switch (kind) {
    case 'person':
      return 0;
    case 'ui':
      return isRoot ? 1 : 0;
    case 'db':
      return 2;
    case 'mts':
      // корпоративные системы — между продуктом и внешним миром
      return isRoot ? 2 : 2;
    case 'external':
      return isRoot ? 3 : 3;
    default:
      return 1;
  }
}

function segmentsCross(
  p1: { x: number; y: number },
  p2: { x: number; y: number },
  p3: { x: number; y: number },
  p4: { x: number; y: number },
): boolean {
  const d = (a: { x: number; y: number }, b: { x: number; y: number }, c: { x: number; y: number }) =>
    (b.x - a.x) * (c.y - a.y) - (b.y - a.y) * (c.x - a.x);
  const d1 = d(p1, p2, p3);
  const d2 = d(p1, p2, p4);
  const d3 = d(p3, p4, p1);
  const d4 = d(p3, p4, p2);
  return ((d1 > 0 && d2 < 0) || (d1 < 0 && d2 > 0)) && ((d3 > 0 && d4 < 0) || (d3 < 0 && d4 > 0));
}

function pack1D(items: { id: string; size: number; pos: number }[], gap: number): Map<string, number> {
  const sorted = [...items].sort((p, q) => p.pos - q.pos || (p.id < q.id ? -1 : 1));
  const out = new Map<string, number>();
  let cursor = 0;
  for (const it of sorted) {
    const center = Math.max(it.pos, cursor + it.size / 2);
    out.set(it.id, center);
    cursor = center + it.size / 2 + gap;
  }
  return out;
}

/**
 * Раскладка одного уровня: полосы → порядок (barycenter multi-start) → координаты
 * (упаковка + median-sweeps); коридоры между слоями расширяются под число
 * пересекающих их рёбер (анти-жгут); длинные рёбра получают dummy-опоры.
 */
function layoutSingleLevel(
  levelId: string,
  members: LNode[],
  /** уникальные пары — для минимизации пересечений */
  orderEdges: { s: string; t: string }[],
  /** полные рёбра с id — для лейнов и via-опор */
  laneEdges: { s: string; t: string; id: string; labeled: boolean }[],
  childSizes: Map<string, { w: number; h: number }>,
  opts: LayoutOptions,
  /** сид порядка: медиана x соседей внутри вложенных границ (иначе m.x) */
  seedX: Map<string, number> = new Map(),
  /**
   * Глубокие x концов рёбер: collapsed-пара → { sx, tx } — реальные x источников
   * внутри вложенных границ. Без этого objective слеп к рёбрам сквозь границу.
   */
  deepXByPair: Map<string, { sx?: number; tx?: number }> = new Map(),
): LevelResult {
  const isRoot = levelId === '__root__';
  const semantic = members.some(n => n.cell.attrs.c4Type || ['product','systemboundary','role','container','external'].includes((n.cell.attrs.type||'').toLowerCase()));
  const ranks = semantic ? null : graphRanks(members.map(n=>n.id),orderEdges);
  const banded: Banded[] = members.map((m) => ({
    id: m.id,
    kind: m.kind,
    w: childSizes.get(m.id)?.w ?? m.w,
    h: childSizes.get(m.id)?.h ?? m.h,
    x0: seedX.get(m.id) ?? m.x,
    band: ranks?.get(m.id) ?? bandIndex(m.kind, isRoot),
  }));

  // группировка по полосам
  const bands = new Map<number, Banded[]>();
  for (const n of banded) {
    const arr = bands.get(n.band) ?? [];
    arr.push(n);
    bands.set(n.band, arr);
  }
  const bandOrder = [...bands.keys()].sort((a, b) => a - b);
  const byId = new Map(banded.map((n) => [n.id, n]));

  // соседства
  const neighbors = new Map<string, Set<string>>();
  for (const e of orderEdges) {
    if (!byId.has(e.s) || !byId.has(e.t)) continue;
    (neighbors.get(e.s) ?? neighbors.set(e.s, new Set()).get(e.s)!).add(e.t);
    (neighbors.get(e.t) ?? neighbors.set(e.t, new Set()).get(e.t)!).add(e.s);
  }

  /** глубокий x соседа `other` (где ребро пересекает вложенную границу-соседа) */
  const deepNeighborX = (self: string, other: string): number | undefined => {
    // пара (self, other): other — t-сторона
    const asS = deepXByPair.get(`${self}\u0000${other}`);
    if (asS && asS.tx !== undefined) return asS.tx;
    // пара (other, self): other — s-сторона
    const asT = deepXByPair.get(`${other}\u0000${self}`);
    if (asT && asT.sx !== undefined) return asT.sx;
    return undefined;
  };

  const seqIndex = (order: Map<number, Banded[]>): Map<string, number> => {
    const x = new Map<string, number>();
    let i = 0;
    for (const b of bandOrder) {
      for (const n of order.get(b) ?? []) x.set(n.id, i++);
    }
    return x;
  };

  // примерная ширина слота для сопоставимости индексов и пиксельных deep-x
  const SLOT_PX = 300;
  /** оценка x конца ребра: deep-x (реальный источник внутри границы) либо индекс*300 */
  const exPos = (x: Map<string, number>, nodeId: string, deep?: number): number =>
    deep !== undefined ? deep : (x.get(nodeId) ?? 0) * SLOT_PX;

  const countCross = (order: Map<number, Banded[]>): number => {
    const x = seqIndex(order);
    let c = 0;
    for (let i = 0; i < orderEdges.length; i++) {
      for (let j = i + 1; j < orderEdges.length; j++) {
        const e1 = orderEdges[i]!;
        const e2 = orderEdges[j]!;
        if (e1.s === e2.s || e1.s === e2.t || e1.t === e2.s || e1.t === e2.t) continue;
        const d1 = deepXByPair.get(`${e1.s}\u0000${e1.t}`) ?? {};
        const d2 = deepXByPair.get(`${e2.s}\u0000${e2.t}`) ?? {};
        const b1s = byId.get(e1.s)?.band ?? 0;
        const b1t = byId.get(e1.t)?.band ?? 0;
        const b2s = byId.get(e2.s)?.band ?? 0;
        const b2t = byId.get(e2.t)?.band ?? 0;
        const cross = segmentsCross(
          { x: exPos(x, e1.s, d1.sx), y: b1s * 100 },
          { x: exPos(x, e1.t, d1.tx), y: b1t * 100 },
          { x: exPos(x, e2.s, d2.sx), y: b2s * 100 },
          { x: exPos(x, e2.t, d2.tx), y: b2t * 100 },
        );
        if (cross) c++;
      }
    }
    return c;
  };

  const sumLen = (order: Map<number, Banded[]>): number => {
    const x = seqIndex(order);
    let s = 0;
    for (const e of orderEdges) {
      const d = deepXByPair.get(`${e.s}\u0000${e.t}`) ?? {};
      s += Math.abs(exPos(x, e.s, d.sx) - exPos(x, e.t, d.tx));
    }
    return s;
  };

  const initFromX = (): Map<number, Banded[]> => {
    const o = new Map<number, Banded[]>();
    for (const b of bandOrder) {
      o.set(b, (bands.get(b) ?? []).slice().sort((p, q) => p.x0 - q.x0 || (p.id < q.id ? -1 : 1)));
    }
    return o;
  };
  const initFromId = (): Map<number, Banded[]> => {
    const o = new Map<number, Banded[]>();
    for (const b of bandOrder) {
      o.set(b, (bands.get(b) ?? []).slice().sort((p, q) => (p.id < q.id ? -1 : 1)));
    }
    return o;
  };

  const barySweeps = (order: Map<number, Banded[]>): Map<number, Banded[]> => {
    const o = new Map<number, Banded[]>();
    for (const [b, arr] of order) o.set(b, arr.slice());
    for (let iter = 0; iter < 8; iter++) {
      let changed = false;
      const seq = iter % 2 === 0 ? bandOrder : [...bandOrder].reverse();
      for (const b of seq) {
        const arr = o.get(b) ?? [];
        const selfIdx = new Map<string, number>();
        arr.forEach((n, i) => selfIdx.set(n.id, i));
        const bc = arr.map((n) => {
          const nb = neighbors.get(n.id);
          if (!nb || nb.size === 0) return selfIdx.get(n.id) ?? 0;
          let sum = 0;
          let cnt = 0;
          for (const other of nb) {
            const otherNode = byId.get(other);
            if (!otherNode || otherNode.band === b) continue;
            // глубокий x (для соседа-границы с рёбрами изнутри) приоритетнее индекса
            const deep = deepNeighborX(n.id, other);
            if (deep !== undefined) {
              sum += deep / SLOT_PX;
              cnt++;
              continue;
            }
            const oi = (o.get(otherNode.band) ?? []).findIndex((m) => m.id === other);
            if (oi >= 0) {
              sum += oi;
              cnt++;
            }
          }
          return cnt > 0 ? sum / cnt : selfIdx.get(n.id) ?? 0;
        });
        const paired = arr.map((n, i) => ({ n, bc: bc[i] ?? 0 }));
        paired.sort((p, q) => p.bc - q.bc || (p.n.id < q.n.id ? -1 : 1));
        const newArr = paired.map((p) => p.n);
        if (newArr.some((n, i) => arr[i] !== n)) changed = true;
        o.set(b, newArr);
      }
      if (!changed) break;
    }
    return o;
  };

  // multi-start: исходный порядок файла, по id, псевдослучайные с фиксированным seed
  const rnd = mulberry32(opts.seed);
  const candidates: Map<number, Banded[]>[] = [initFromX(), initFromId()];
  for (let s = 0; s < opts.multiStart; s++) {
    const o = initFromId();
    for (const b of bandOrder) {
      const arr = o.get(b) ?? [];
      for (let i = arr.length - 1; i > 0; i--) {
        const j = Math.floor(rnd() * (i + 1));
        [arr[i], arr[j]] = [arr[j]!, arr[i]!];
      }
    }
    candidates.push(o);
  }
  const scored = candidates.map((o) => {
    const swept = barySweeps(o);
    return { order: swept, cross: countCross(swept), len: sumLen(swept), flat: seqIndex(swept) };
  });
  scored.sort(
    (p, q) =>
      p.cross - q.cross ||
      p.len - q.len ||
      (p.flat.size === q.flat.size ? tieBreak(p.flat, q.flat) : p.flat.size - q.flat.size),
  );
  const best = scored[0]!.order;

  function tieBreak(
    a: Map<string, number>,
    b: Map<string, number>,
  ): number {
    const keys = [...a.keys()].sort();
    for (const k of keys) {
      const av = a.get(k) ?? 0;
      const bv = b.get(k) ?? 0;
      if (av !== bv) return av - bv;
    }
    return 0;
  }

  // --- слои: строки полос = полноценные слои с коридорами между ними ---
  const layerList: Banded[][] = [];
  const layerIndexOf = new Map<string, number>();
  for (const b of bandOrder) {
    const arr = best.get(b) ?? [];
    // сбалансированные строки: число строк по суммарной ширине, квота на строку
    const totalW = arr.reduce((s, n) => s + n.w + opts.nodeGap, 0);
    const rows = Math.max(1, Math.ceil(totalW / opts.maxRowWidth));
    const quota = totalW / rows;
    let chunk: Banded[] = [];
    let rowW = 0;
    let rowIdx = 0;
    for (const n of arr) {
      chunk.push(n);
      rowW += n.w + opts.nodeGap;
      if (rowIdx < rows - 1 && rowW >= quota) {
        layerList.push(chunk);
        chunk = [];
        rowW = 0;
        rowIdx++;
      }
    }
    if (chunk.length > 0) layerList.push(chunk);
  }
  layerList.forEach((layer, li) => {
    for (const n of layer) layerIndexOf.set(n.id, li);
  });
  const layerCount = layerList.length;

  // --- dummy-узлы для длинных рёбер (Sugiyama): вертикаль получает зазор в промежуточных слоях ---
  const DUMMY_W = Math.max(24, opts.edgeSpacing * 2);
  const dummyOf = new Map<string, { edgeId: string; layer: number }>(); // dummyId → инфо
  const longEdgeIds: string[] = [];
  for (const e of laneEdges) {
    const a = layerIndexOf.get(e.s);
    const b = layerIndexOf.get(e.t);
    if (a === undefined || b === undefined) continue;
    if (Math.abs(b - a) <= 1) continue;
    longEdgeIds.push(e.id);
    const lo = Math.min(a, b);
    const hi = Math.max(a, b);
    for (let l = lo + 1; l < hi; l++) {
      const id = `__dummy_${e.id}_${l}`;
      layerList[l]!.push({ id, kind: 'marker', w: DUMMY_W, h: 0, x0: 0, band: l });
      layerIndexOf.set(id, l);
      dummyOf.set(id, { edgeId: e.id, layer: l });
      // dummy связывается с обоими концами — участвует в barycenter/median
      (neighbors.get(e.s) ?? neighbors.set(e.s, new Set()).get(e.s)!).add(id);
      (neighbors.get(e.t) ?? neighbors.set(e.t, new Set()).get(e.t)!).add(id);
      (neighbors.get(id) ?? neighbors.set(id, new Set()).get(id)!).add(e.s);
      (neighbors.get(id) ?? neighbors.get(id)!).add(e.t);
    }
  }

  // сколько рёбер пересекает каждый коридор между соседними слоями (по ВСЕМ рёбрам, с дублями)
  const laneCounts = new Map<string, number>();
  const labeledLaneCounts = new Map<string, number>();
  for (const e of laneEdges) {
    const a = layerIndexOf.get(e.s);
    const b = layerIndexOf.get(e.t);
    if (a === undefined || b === undefined || a === b) continue;
    const from = Math.min(a, b);
    const to = Math.max(a, b);
    for (let l = from; l < to; l++) {
      const k = `${l}->${l + 1}`;
      laneCounts.set(k, (laneCounts.get(k) ?? 0) + 1);
      if (e.labeled) labeledLaneCounts.set(k, (labeledLaneCounts.get(k) ?? 0) + 1);
    }
  }

  // Y по слоям
  const layerH: number[] = layerList.map((layer) =>
    layer.reduce((m, n) => Math.max(m, n.h), 0),
  );
  const layerY: { top: number; bottom: number }[] = [];
  let y = 0;
  for (let l = 0; l < layerCount; l++) {
    layerY.push({ top: y, bottom: y + layerH[l]! });
    y += layerH[l]!;
    if (l + 1 < layerCount) {
      const k = `${l}->${l + 1}`;
      const lanes = laneCounts.get(k) ?? 0;
      const labeled = labeledLaneCounts.get(k) ?? 0;
      // резерв: лейны + отступ лейнов от рядов (clearance) + полоса подписей;
      // плотные подписи требуют больше места, но не 44px на каждую —
      // по горизонтали они разнесены (cap на рост)
      const need =
        lanes * opts.edgeSpacing +
        2 * (opts.clearance + 2) +
        36 +
        Math.min(240, Math.round(labeled * 6));
      y += Math.max(opts.bandGap, lanes > 0 ? need : 0);
    }
  }
  const contentH = y;

  // --- координаты: регулярная сетка колонок (выровненная матрица) ---
  // шаг сетки — по «обычным» узлам (без границ-контейнеров, медианный фильтр);
  // широкие узлы (границы) занимают несколько колонок (colspan)
  const isDummy = (n: Banded) => dummyOf.has(n.id);
  const widths: number[] = [];
  for (const layer of layerList) {
    for (const n of layer) {
      if (!isDummy(n) && !childSizes.has(n.id)) widths.push(n.w);
    }
  }
  widths.sort((a, b) => a - b);
  const medW = widths.length > 0 ? widths[Math.floor(widths.length / 2)]! : 240;
  const regularMax = widths.filter((w) => w <= medW * 1.5);
  const maxW = regularMax.length > 0 ? Math.max(...regularMax) : medW;
  const pitch = maxW + opts.nodeGap;
  const cellContent = pitch - opts.nodeGap; // полезная ширина колонки
  const spanOf = (n: Banded): number => Math.max(1, Math.ceil(n.w / cellContent));

  const realsOf = (l: number): Banded[] => layerList[l]!.filter((n) => !isDummy(n));
  const centerOf = (n: Banded): number => {
    const x = xPos.get(n.id) ?? 0;
    return isDummy(n) ? x : x + n.w / 2;
  };

  // назначить колонки по текущему желанию (сортировка по xPos), левый край;
  // широкие узлы сдвигают курсор на colspan; spreadExtra — «раздвижка»
  // промежутков, где идут помеченные рёбра одного ряда (место под подписи)
  const layerCols = new Map<number, number>();
  const colStartOf = new Map<string, number>();
  const spreadExtra = new Map<number, Map<number, number>>(); // layer → gapK → extra
  const gridAssign = (l: number) => {
    const reals = realsOf(l);
    reals.sort((p, q) => (xPos.get(p.id) ?? 0) - (xPos.get(q.id) ?? 0) || (p.id < q.id ? -1 : 1));
    const extras = spreadExtra.get(l);
    let col = 0;
    let acc = 0; // накопленный extra
    for (const n of reals) {
      // учёт раздвижек всех промежутков до текущей колонки
      if (extras) {
        acc = 0;
        for (let k = 0; k < col; k++) acc += extras.get(k) ?? 0;
      }
      xPos.set(n.id, col * pitch + acc + Math.max(0, (Math.min(cellContent * spanOf(n), n.w + cellContent) - n.w) / 2));
      colStartOf.set(n.id, col);
      col += spanOf(n);
    }
    layerCols.set(l, col);
  };

  /** раздвижка промежутков ряда: рёбра между узлами одного слоя получают
   *  зазор под подпись (правило «если нужно провести линию — раздвинуть») */
  const LABEL_SPREAD = 90;
  const computeSpreads = () => {
    for (let l = 0; l < layerCount; l++) {
      const extras = new Map<number, number>();
      for (const e of laneEdges) {
        const a = layerList[l]!.find((n) => n.id === e.s);
        const b = layerList[l]!.find((n) => n.id === e.t);
        if (!a || !b) continue;
        const ca = colStartOf.get(a.id) ?? 0;
        const cb = colStartOf.get(b.id) ?? 0;
        const aEnd = ca + spanOf(a);
        const bEnd = cb + spanOf(b);
        const lo = Math.min(aEnd, bEnd);
        const hi = Math.max(ca, cb);
        for (let k = lo; k <= hi && k > 0; k++) {
          extras.set(k, Math.max(extras.get(k) ?? 0, LABEL_SPREAD));
        }
      }
      if (extras.size > 0) spreadExtra.set(l, extras);
    }
  };

  const xPos = new Map<string, number>();
  const yPos = new Map<string, number>();
  for (let l = 0; l < layerCount; l++) {
    realsOf(l).forEach((n, i) => {
      xPos.set(n.id, i * pitch);
      yPos.set(n.id, (layerY[l]!.top + layerY[l]!.bottom) / 2);
    });
    for (const n of layerList[l]!) {
      if (!isDummy(n)) continue;
      // стартовая позиция dummy — между центрами своих концов
      const info = dummyOf.get(n.id)!;
      const le = laneEdges.find((e) => e.id === info.edgeId)!;
      const sNode = byId.get(le.s);
      const tNode = byId.get(le.t);
      const mid =
        sNode && tNode
          ? (centerOf(sNode) + centerOf(tNode)) / 2
          : (xPos.get(le.s) ?? 0);
      xPos.set(n.id, mid);
    }
    gridAssign(l);
  }

  // median sweeps по колонкам: желаемая колонка = медиана соседей
  for (let sweep = 0; sweep < 4; sweep++) {
    const seq =
      sweep % 2 === 0
        ? [...Array(layerCount).keys()]
        : [...Array(layerCount).keys()].reverse();
    for (const l of seq) {
      for (const n of layerList[l]!) {
        const set = neighbors.get(n.id);
        if (!set || set.size === 0) continue;
        const cs: number[] = [];
        for (const other of set) {
          const ol = layerIndexOf.get(other);
          if (ol === undefined || ol === l) continue;
          const on = layerList[ol]!.find((m) => m.id === other);
          if (on) cs.push(centerOf(on));
        }
        if (cs.length === 0) continue;
        cs.sort((p, q) => p - q);
        const median = cs[Math.floor(cs.length / 2)]!;
        // желаемый левый край: центрируем узел на медиане
        xPos.set(n.id, median - n.w / 2);
      }
      gridAssign(l);
    }
  }

  // после стабилизации порядка — раздвижка промежутков под подписи
  computeSpreads();
  for (let l = 0; l < layerCount; l++) gridAssign(l);

  // dummy → каналы между колонками (центры промежутков), без столкновений
  for (let l = 0; l < layerCount; l++) {
    const cols = layerCols.get(l) ?? realsOf(l).length;
    const occupied: number[] = [];
    const dummies = layerList[l]!.filter(isDummy);
    dummies.sort(
      (p, q) => (xPos.get(p.id) ?? 0) - (xPos.get(q.id) ?? 0) || p.id.localeCompare(q.id),
    );
    for (const d of dummies) {
      const want = xPos.get(d.id) ?? 0;
      const k0 = Math.max(0, Math.min(cols, Math.round(want / pitch)));
      let placed = false;
      for (let dk = 0; dk <= cols + 1 && !placed; dk++) {
        for (const kk of dk === 0 ? [k0] : [k0 - dk, k0 + dk]) {
          if (kk < 0 || kk > cols) continue;
          const chx = kk * pitch - opts.nodeGap / 2;
          if (occupied.every((o) => Math.abs(o - chx) >= opts.edgeSpacing - 2)) {
            occupied.push(chx);
            xPos.set(d.id, chx);
            placed = true;
            break;
          }
        }
      }
      if (!placed) xPos.set(d.id, want);
    }
  }

  // --- симметрия: каждый слой центрируется относительно общей вертикальной оси ---
  const layerWidth = new Map<number, number>();
  let maxLayerW = 0;
  for (let l = 0; l < layerCount; l++) {
    let right = 0;
    for (const n of realsOf(l)) {
      right = Math.max(right, (xPos.get(n.id) ?? 0) + n.w);
    }
    layerWidth.set(l, right);
    maxLayerW = Math.max(maxLayerW, right);
  }
  const layerOffset = new Map<number, number>();
  for (let l = 0; l < layerCount; l++) {
    layerOffset.set(l, (maxLayerW - (layerWidth.get(l) ?? 0)) / 2);
  }

  // сдвиг содержимого к 0 + центрирование слоёв
  let minX = Infinity;
  for (const n of banded) {
    minX = Math.min(minX, xPos.get(n.id) ?? Infinity);
  }
  const shift = minX === Infinity ? 0 : minX;
  const positions = new Map<string, { x: number; y: number }>();
  for (const n of banded) {
    const off = layerOffset.get(layerIndexOf.get(n.id) ?? 0) ?? 0;
    positions.set(n.id, {
      x: (xPos.get(n.id) ?? 0) - shift + off,
      y: (yPos.get(n.id) ?? 0) - n.h / 2,
    });
  }

  // опорные x длинных рёбер (в локальных координатах контента, с центрированием)
  const edgeVia = new Map<string, Map<number, number>>();
  for (const edgeId of longEdgeIds) {
    const via = new Map<number, number>();
    for (const [dummyId, info] of dummyOf) {
      if (info.edgeId !== edgeId) continue;
      const off = layerOffset.get(info.layer) ?? 0;
      via.set(info.layer, (xPos.get(dummyId) ?? 0) - shift + off);
    }
    edgeVia.set(edgeId, via);
  }

  const corridors: Omit<Corridor, 'levelId'>[] = [];
  for (let l = 0; l + 1 < layerCount; l++) {
    corridors.push({
      bandFrom: l,
      bandTo: l + 1,
      yTop: layerY[l]!.bottom,
      yBottom: layerY[l + 1]!.top,
    });
  }

  const bandOf = layerIndexOf;

  const contentW = Math.max(
    0,
    ...banded.map((n) => (positions.get(n.id)?.x ?? 0) + n.w),
  );

  return { levelId, positions, childSizes, corridors, bandOf, edgeVia, pitch, contentW, contentH };
}

/**
 * Полная раскладка: рекурсивно по containment-дереву (сначала содержимое границ),
 * затем resolve абсолютных координат сверху вниз.
 */
export function computeLayout(graph: LayoutGraph, opts: LayoutOptions = DEFAULT_OPTIONS): LayoutResult {
  // группировка вершин по уровням
  const levelMembers = new Map<string, LNode[]>();
  for (const n of graph.nodes.values()) {
    const lvl = n.parentId ?? '__root__';
    (levelMembers.get(lvl) ?? levelMembers.set(lvl, []).get(lvl)!).push(n);
  }

  const levelResults = new Map<string, LevelResult>();

  const layoutRec = (levelId: string): LevelResult => {
    const cached = levelResults.get(levelId);
    if (cached) return cached;

    const members = levelMembers.get(levelId) ?? [];
    const memberIds = new Set(members.map((m) => m.id));

    // вложенные границы — сначала их уровни
    const childSizes = new Map<string, { w: number; h: number }>();
    for (const m of members) {
      if (levelMembers.has(m.id)) {
        const inner = layoutRec(m.id);
        childSizes.set(m.id, {
          w: inner.contentW + 2 * opts.boundaryPadding,
          h: inner.contentH + 2 * opts.boundaryPadding + opts.titleStrip,
        });
      }
    }

    // рёбра уровня: конечные схлопываются до члена уровня
    const eff = (id: string): string | null => {
      let cur = graph.nodes.get(id);
      const guard = new Set<string>();
      while (cur && !guard.has(cur.id)) {
        guard.add(cur.id);
        if (memberIds.has(cur.id)) return cur.id;
        if (!cur.parentId) return null;
        cur = graph.nodes.get(cur.parentId);
      }
      return null;
    };

    const edgesOfLevel: { s: string; t: string; id: string; labeled: boolean }[] = [];
    const realOf = new Map<string, { sourceId: string; targetId: string }>(); // id → реальные концы
    for (const e of graph.edges) {
      const s = eff(e.sourceId);
      const t = eff(e.targetId);
      if (!s || !t || s === t) continue;
      const labeled =
        (e.cell.attrs['c4Description'] ?? e.cell.attrs['desc'] ?? e.cell.value ?? '').trim().length > 0;
      edgesOfLevel.push({ s, t, id: e.id, labeled });
      realOf.set(e.id, { sourceId: e.sourceId, targetId: e.targetId });
    }
    // уникальные пары для барицентров, полные — для лейнов и via
    const uniq = new Map<string, { s: string; t: string }>();
    for (const e of edgesOfLevel) uniq.set(`${e.s}\u0000${e.t}`, { s: e.s, t: e.t });

    // глубокие x: реальный x источника внутри вложенной границы для коллапсированного конца
    const deepXByPair = new Map<string, { sx?: number; tx?: number }>();
    for (const e of edgesOfLevel) {
      const key = `${e.s}\u0000${e.t}`;
      const real = realOf.get(e.id)!;
      const cur = deepXByPair.get(key) ?? {};
      for (const [side, member, realEnd] of [
        ['sx', e.s, real.sourceId],
        ['tx', e.t, real.targetId],
      ] as const) {
        if (cur[side] !== undefined) continue;
        if (!levelMembers.has(member)) continue; // конец — вложенная граница
        const inner = levelResults.get(member);
        if (!inner) continue;
        // реальный узел (или ближайший его предок) внутри member
        let deep = graph.nodes.get(realEnd);
        const guard = new Set<string>();
        while (deep && !guard.has(deep.id)) {
          guard.add(deep.id);
          if (inner.positions.has(deep.id)) break;
          deep = deep.parentId ? graph.nodes.get(deep.parentId) : undefined;
        }
        const px = deep ? inner.positions.get(deep.id)?.x : undefined;
        if (px !== undefined) {
          cur[side] = px + inner.contentW / 2; // центр границы = contentW/2 в тех же координатах
        }
      }
      if (cur.sx !== undefined || cur.tx !== undefined) deepXByPair.set(key, cur);
    }

    // сид порядка: медиана x внутренних соседей сквозь вложенные границы —
    // externals встают по x своих сервисов-источников, а не по порядку файла
    const seedX = new Map<string, number>();
    const seedLists = new Map<string, number[]>();
    const innerResult = (id: string): LevelResult | undefined => {
      let cur = graph.nodes.get(id);
      const guard = new Set<string>();
      while (cur && !guard.has(cur.id)) {
        guard.add(cur.id);
        const res = levelResults.get(cur.id);
        if (res) return res;
        cur = cur.parentId ? graph.nodes.get(cur.parentId) : undefined;
      }
      return undefined;
    };
    for (const e of edgesOfLevel) {
      for (const [end, other] of [
        [e.s, e.t],
        [e.t, e.s],
      ] as const) {
        if (!memberIds.has(end)) continue;
        if (memberIds.has(other)) continue; // сосед на этом же уровне — барицентр сам разберётся
        const inner = innerResult(other);
        if (!inner) continue;
        const deepX = inner.positions.get(other)?.x;
        if (deepX === undefined) continue;
        (seedLists.get(end) ?? seedLists.set(end, []).get(end)!).push(deepX + inner.contentW / 2);
      }
    }
    for (const [id, xs] of seedLists) {
      xs.sort((a, b) => a - b);
      seedX.set(id, xs[Math.floor(xs.length / 2)]!);
    }

    const res = layoutSingleLevel(
      levelId,
      members,
      [...uniq.values()],
      edgesOfLevel,
      childSizes,
      opts,
      seedX,
      deepXByPair,
    );
    levelResults.set(levelId, res);
    return res;
  };

  const root = layoutRec('__root__');

  // resolve абсолютных координат
  const result: LayoutResult = {
    positions: new Map(),
    sizes: new Map(),
    corridors: [],
    levelOf: new Map(),
    bandOf: new Map(),
    via: new Map(),
    pitchByLevel: new Map(),
  };

  const resolve = (levelId: string, ox: number, oy: number) => {
    const res = levelResults.get(levelId);
    if (!res) return;
    for (const [id, p] of res.positions) {
      result.positions.set(id, { x: p.x + ox, y: p.y + oy });
      result.levelOf.set(id, levelId);
      const b = res.bandOf.get(id);
      if (b !== undefined) result.bandOf.set(id, b);
    }
    for (const c of res.corridors) {
      result.corridors.push({ ...c, levelId, yTop: c.yTop + oy, yBottom: c.yBottom + oy });
    }
    if (res.edgeVia.size > 0) {
      // перевод локальных via-x в абсолютные координаты
      const abs = new Map<string, Map<number, number>>();
      for (const [edgeId, via] of res.edgeVia) {
        const m = new Map<number, number>();
        for (const [layer, x] of via) m.set(layer, x + ox);
        abs.set(edgeId, m);
      }
      result.via.set(levelId, abs);
    }
    result.pitchByLevel.set(levelId, res.pitch);
    const members = levelMembers.get(levelId) ?? [];
    for (const m of members) {
      if (!levelMembers.has(m.id)) continue;
      const p = result.positions.get(m.id)!;
      result.sizes.set(m.id, res.childSizes.get(m.id)!);
      resolve(m.id, p.x + opts.boundaryPadding, p.y + opts.titleStrip + opts.boundaryPadding);
    }
  };
  resolve('__root__', 0, 0);

  return result;
}
