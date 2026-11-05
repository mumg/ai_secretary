import type { DCell, DiagramModel } from './model.js';
import { classifyCell, classifyVertex, type NodeKind } from './classify.js';

export type Side = 'north' | 'south' | 'east' | 'west';

export interface LNode {
  id: string;
  kind: NodeKind;
  /** абсолютные координаты (для метрик «до» и рендера «до») */
  x: number;
  y: number;
  w: number;
  h: number;
  /** узел-граница, внутрь которого вложена вершина (или null для верхнего уровня) */
  parentId: string | null;
  cell: DCell;
  /** порты, приписанные к вершине */
  ports: LPort[];
}

export interface LPort {
  id: string;
  constraint: Side;
  cell: DCell;
}

export interface LEdge {
  id: string;
  sourceId: string;
  targetId: string;
  cell: DCell;
}

export interface LayoutGraph {
  nodes: Map<string, LNode>;
  edges: LEdge[];
  /** легенды, таблицы, текст — не участвуют, но сохраняются в выводе */
  excluded: DCell[];
  /** порты, чей родитель не найден среди узлов */
  orphanPorts: DCell[];
}

const DEFAULT_SIZE: Partial<Record<NodeKind, { w: number; h: number }>> = {
  person: { w: 200, h: 180 },
  system: { w: 240, h: 120 },
  service: { w: 240, h: 120 },
  ui: { w: 240, h: 120 },
  db: { w: 240, h: 120 },
  external: { w: 240, h: 120 },
  boundary: { w: 400, h: 300 },
  marker: { w: 40, h: 40 },
};

function parseSide(v: string | undefined): Side {
  return v === 'south' || v === 'east' || v === 'west' ? v : 'north';
}

/**
 * Строит LayoutGraph из drawio-модели:
 *  - вершины классифицируются, порты приписываются родителям и исключаются из узлов;
 *  - рёбра перепривязываются с портов на их родителей;
 *  - не-графовые ячейки (легенда, текст, таблицы) попадают в excluded.
 */
export function buildLayoutGraph(model: DiagramModel): LayoutGraph {
  const nodes = new Map<string, LNode>();
  const excluded: DCell[] = [];
  const orphanPorts: DCell[] = [];
  const portsByOwner = new Map<string, LPort[]>();

  for (const cell of model.cells) {
    if (cell.id === '0' || cell.id === '1') continue;
    if (!cell.isVertex) continue;
    // Composite shapes (tables, swimlanes with fixed rows, relative ports)
    // travel with their owner; do not scatter their visual internals.
    if (cell.parentCell?.isEdge || (cell.geometry?.relative && cell.attrs.type!=='port') || cell.parentCell?.style.entries.get('shape') === 'table' || cell.parentCell?.style.entries.get('shape') === 'tableRow') {excluded.push(cell); continue;}

    const cls = classifyVertex(cell);

    if (cls.kind === 'excluded' && !model.cells.some(e=>e.isEdge && (e.source===cell.id || e.target===cell.id)) && cell.style.entries.get('shape') !== 'table') {
      excluded.push(cell);
      continue;
    }

    if (cls.kind === 'port') {
      const owner = cell.parentCell;
      if (owner && owner.isVertex && owner.id !== '1') {
        const list = portsByOwner.get(owner.id) ?? [];
        list.push({ id: cell.id, constraint: parseSide(cell.style.entries.get('portConstraint')), cell });
        portsByOwner.set(owner.id, list);
      } else {
        orphanPorts.push(cell);
      }
      continue;
    }

    const geo = cell.geometry;
    const dflt = DEFAULT_SIZE[cls.kind] ?? { w: 240, h: 120 };
    const w = geo && geo.width > 0 ? geo.width : dflt.w ?? 240;
    const h = geo && geo.height > 0 ? geo.height : dflt.h ?? 120;
    const x = geo?.x ?? 0;
    const y = geo?.y ?? 0;

    // абсолютные координаты (вдруг вложена в исключённый контейнер)
    let absX = x;
    let absY = y;
    let anc = cell.parentCell;
    const guard = new Set<string>();
    while (anc && anc.id !== '1' && anc.id !== '0' && !guard.has(anc.id)) {
      guard.add(anc.id);
      absX += anc.geometry?.x ?? 0;
      absY += anc.geometry?.y ?? 0;
      anc = anc.parentCell;
    }

    // containment-родитель: ближайший узел-предок (граница)
    let parentId: string | null = null;
    anc = cell.parentCell;
    guard.clear();
    while (anc && anc.id !== '1' && anc.id !== '0' && !guard.has(anc.id)) {
      guard.add(anc.id);
      const ancCls = classifyVertex(anc);
      if (ancCls.kind !== 'excluded' && ancCls.kind !== 'port') {
        parentId = anc.id;
        break;
      }
      anc = anc.parentCell;
    }

    nodes.set(cell.id, {
      id: cell.id,
      kind: cls.kind === 'excluded' ? 'service' : cell.children.some(c=>c.isVertex&&!c.geometry?.relative) && cell.style.entries.get('shape') !== 'table' ? 'boundary' : cls.kind,
      x: absX,
      y: absY,
      w,
      h,
      parentId,
      cell,
      ports: [],
    });
  }

  // приписываем порты владельцам
  for (const [ownerId, ports] of portsByOwner) {
    const owner = nodes.get(ownerId);
    if (owner) owner.ports = ports;
    else orphanPorts.push(...ports.map((p) => p.cell));
  }

  // рёбра: перепривязка портов → родитель
  const edges: LEdge[] = [];
  const resolveEndpoint = (id: string | null): string | null => {
    if (!id) return null;
    let cur: DCell | null | undefined = model.byId.get(id);
    const guard = new Set<string>();
    while (cur) {
      if (guard.has(cur.id)) return null;
      guard.add(cur.id);
      const cls = classifyCell(cur);
      if (cls.kind === 'port' || cur.geometry?.relative || cur.parentCell?.style.entries.get('shape') === 'table' || cur.parentCell?.style.entries.get('shape') === 'tableRow') {
        cur = cur.parentCell;
        continue;
      }
      if (nodes.has(cur.id)) return cur.id;
      // конец ведёт в исключённую ячейку или за пределы графа
      return null;
    }
    return null;
  };

  for (const cell of model.cells) {
    if (!cell.isEdge) continue;
    const sourceId = resolveEndpoint(cell.source);
    const targetId = resolveEndpoint(cell.target);
    if (!sourceId || !targetId) {
      if (sourceId !== targetId) excluded.push(cell); // висячее ребро — не трогаем
      continue;
    }
    edges.push({ id: cell.id, sourceId, targetId, cell });
  }

  return { nodes, edges, excluded, orphanPorts };
}
