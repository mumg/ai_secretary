import type { ModelDoc } from './xml.js';

/**
 * Парсер drawio mxGraphModel в типизированную модель.
 * Поддерживает обе формы представления ячеек:
 *  - «архопсовая»: <object id=... type=... label=...><mxCell style=... parent=.../>...</object>
 *  - «hand-made»: <mxCell id=... value=... style=.../>
 * Координаты geometry детей — относительно родителя (конвенция drawio).
 */

export type StyleMap = {
  /** k=v пары */
  entries: Map<string, string>;
  /** одиночные флаги (токены без '=') */
  flags: Set<string>;
};

export function parseStyle(raw: string): StyleMap {
  const entries = new Map<string, string>();
  const flags = new Set<string>();
  // split по ';' на нулевой глубине {} и [] — защита metaData={...} и points=[[..],..]
  let depth = 0;
  let token = '';
  const tokens: string[] = [];
  for (const ch of raw) {
    if (ch === '{' || ch === '[') depth++;
    if (ch === '}' || ch === ']') depth--;
    if (ch === ';' && depth === 0) {
      tokens.push(token);
      token = '';
      continue;
    }
    token += ch;
  }
  if (token.length > 0) tokens.push(token);

  for (const t of tokens) {
    const trimmed = t.trim();
    if (trimmed.length === 0) continue;
    const eq = trimmed.indexOf('=');
    if (eq === -1) {
      flags.add(trimmed);
    } else {
      entries.set(trimmed.slice(0, eq), trimmed.slice(eq + 1));
    }
  }
  return { entries, flags };
}

export function styleGet(style: StyleMap, key: string): string | undefined {
  return style.entries.get(key);
}

export interface MXPoint {
  x: number;
  y: number;
}

export interface DGeometry {
  x: number;
  y: number;
  width: number;
  height: number;
  relative: boolean;
  /** waypoints ребра <Array as="points"> */
  points: MXPoint[];
  sourcePoint: MXPoint | null;
  targetPoint: MXPoint | null;
  offset: MXPoint | null;
  /** ссылка на элемент geometry для записи */
  el: Element | null;
}

export interface DCell {
  id: string;
  value: string;
  /** атрибуты object-обёртки (type, c4Name, is_external, ...) */
  attrs: Record<string, string>;
  styleRaw: string;
  style: StyleMap;
  parent: string;
  isVertex: boolean;
  isEdge: boolean;
  source: string | null;
  target: string | null;
  geometry: DGeometry | null;
  /** element mxCell — точка записи geometry/style */
  el: Element;
  /** element object-обёртки, если есть */
  wrapperEl: Element | null;
  /** ссылка на родительскую ячейку (заполняется при построении дерева) */
  parentCell: DCell | null;
  children: DCell[];
}

export interface DiagramModel {
  cells: DCell[];
  byId: Map<string, DCell>;
}

function num(v: string | null | undefined, dflt = 0): number {
  if (v == null || v === '') return dflt;
  const n = Number(v);
  return Number.isFinite(n) ? n : dflt;
}

function parseGeometry(cellEl: Element): DGeometry | null {
  const geoEls = cellEl.getElementsByTagName('mxGeometry');
  if (geoEls.length === 0) return null;
  const g = geoEls[0]!;
  const geo: DGeometry = {
    x: num(g.getAttribute('x')),
    y: num(g.getAttribute('y')),
    width: num(g.getAttribute('width')),
    height: num(g.getAttribute('height')),
    relative: g.getAttribute('relative') === '1',
    points: [],
    sourcePoint: null,
    targetPoint: null,
    offset: null,
    el: g,
  };
  for (let i = 0; i < g.childNodes.length; i++) {
    const child = g.childNodes[i];
    if (!child || child.nodeType !== 1) continue;
    const el = child as Element;
    const as = el.getAttribute('as');
    if (el.tagName === 'Array' && as === 'points') {
      for (let j = 0; j < el.childNodes.length; j++) {
        const p = el.childNodes[j];
        if (!p || p.nodeType !== 1) continue;
        const pe = p as Element;
        if (pe.tagName === 'mxPoint') {
          geo.points.push({ x: num(pe.getAttribute('x')), y: num(pe.getAttribute('y')) });
        }
      }
    } else if (el.tagName === 'mxPoint' && as === 'sourcePoint') {
      geo.sourcePoint = { x: num(el.getAttribute('x')), y: num(el.getAttribute('y')) };
    } else if (el.tagName === 'mxPoint' && as === 'targetPoint') {
      geo.targetPoint = { x: num(el.getAttribute('x')), y: num(el.getAttribute('y')) };
    } else if (el.tagName === 'mxPoint' && as === 'offset') {
      geo.offset = { x: num(el.getAttribute('x')), y: num(el.getAttribute('y')) };
    }
  }
  return geo;
}

function cellFromElements(wrapper: Element | null, cellEl: Element, fallbackId: string): DCell {
  const wrapperAttrs: Record<string, string> = {};
  if (wrapper) {
    for (let i = 0; i < wrapper.attributes.length; i++) {
      const a = wrapper.attributes[i]!;
      if (a.name === 'id') continue;
      wrapperAttrs[a.name] = a.value;
    }
  }
  const id = wrapper?.getAttribute('id') ?? cellEl.getAttribute('id') ?? fallbackId;
  const styleRaw = cellEl.getAttribute('style') ?? '';
  return {
    id,
    value: wrapper?.getAttribute('label') ?? cellEl.getAttribute('value') ?? '',
    attrs: wrapperAttrs,
    styleRaw,
    style: parseStyle(styleRaw),
    parent: cellEl.getAttribute('parent') ?? '',
    isVertex: cellEl.getAttribute('vertex') === '1',
    isEdge: cellEl.getAttribute('edge') === '1',
    source: cellEl.getAttribute('source'),
    target: cellEl.getAttribute('target'),
    geometry: parseGeometry(cellEl),
    el: cellEl,
    wrapperEl: wrapper,
    parentCell: null,
    children: [],
  };
}

export function parseDiagramModel(modelDoc: ModelDoc): DiagramModel {
  const cells: DCell[] = [];
  const byId = new Map<string, DCell>();

  const rootEls = modelDoc.getElementsByTagName('root');
  if (rootEls.length === 0) return { cells, byId };
  const root = rootEls[0]!;

  const addCell = (c: DCell) => {
    if (byId.has(c.id)) {
      // дубликат id (бывает в битых файлах) — первый выигрывает
      return;
    }
    byId.set(c.id, c);
    cells.push(c);
  };

  let anon = 0;
  const walk = (parentEl: Element) => {
    for (let i = 0; i < parentEl.childNodes.length; i++) {
      const node = parentEl.childNodes[i];
      if (!node || node.nodeType !== 1) continue;
      const el = node as Element;
      if ((el.tagName === 'object' || el.tagName === 'UserObject')) {
        const inner = el.getElementsByTagName('mxCell');
        if (inner.length > 0) {
          addCell(cellFromElements(el, inner[0]!, `__anon_${anon++}`));
        }
      } else if (el.tagName === 'mxCell') {
        addCell(cellFromElements(null, el, `__anon_${anon++}`));
      }
    }
  };
  walk(root);

  // построить дерево детей
  for (const c of cells) {
    if (c.parent && c.parent !== c.id) {
      const p = byId.get(c.parent);
      if (p) {
        p.children.push(c);
        c.parentCell = p;
      }
    }
  }

  return { cells, byId };
}

/** Абсолютные координаты вершины (дети в drawio хранятся относительно родителя). */
export function absoluteRect(c: DCell): { x: number; y: number; width: number; height: number } {
  let x = c.geometry?.x ?? 0;
  let y = c.geometry?.y ?? 0;
  let cur = c;
  const guard = new Set<string>();
  while (cur.parentCell) {
    if (guard.has(cur.id)) break; // защита от циклов в битых файлах
    guard.add(cur.id);
    const p = cur.parentCell;
    x += p.geometry?.x ?? 0;
    y += p.geometry?.y ?? 0;
    cur = p;
    if (cur.id === '1' || cur.id === '0') break;
  }
  return { x, y, width: c.geometry?.width ?? 0, height: c.geometry?.height ?? 0 };
}

/** Корневой контейнер верхнего уровня, в котором лежит ячейка ('1' → сама вершина). */
export function topLevelAncestor(c: DCell): DCell {
  let cur = c;
  const guard = new Set<string>();
  while (
    cur.parentCell &&
    cur.parentCell.id !== '1' &&
    cur.parentCell.id !== '0' &&
    !guard.has(cur.id)
  ) {
    guard.add(cur.id);
    cur = cur.parentCell;
  }
  return cur;
}
