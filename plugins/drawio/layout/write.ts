import type { DiagramModel, DCell, DGeometry } from "./model.js";
import type { LayoutGraph } from "./graph.js";
import type { LayoutResult } from "./layout/placement.js";
import type { Pt } from "./metrics.js";
import { parentOriginAbs } from "./geometry.js";
import type { Side } from "./graph.js";

/** drawio-позиция подписи ребра: geometry.x ∈ [-1,1] относительно длины пути. */
export type LabelPos = Map<string, number>;

function setGeoNums(geo: DGeometry, x?: number, y?: number): void {
  const el = geo.el;
  if (!el) return;
  const doc = el.ownerDocument;
  if (x !== undefined) {
    geo.x = x;
    if (x === 0) el.removeAttribute("x");
    else el.setAttribute("x", String(x));
  }
  if (y !== undefined) {
    geo.y = y;
    if (y === 0) el.removeAttribute("y");
    else el.setAttribute("y", String(y));
  }
  void doc;
}

function setGeoSize(geo: DGeometry, w: number, h: number): void {
  const el = geo.el;
  if (!el) return;
  el.setAttribute("width", String(w));
  el.setAttribute("height", String(h));
}

const r2 = (v: number): number => Math.round(v);

/**
 * Синхронизирует координаты LNode с результатом раскладки.
 * Вызывать ПОСЛЕ computeLayout и ДО routeEdges: роутер работает в новом пространстве.
 */
export function syncGraphCoords(
  graph: LayoutGraph,
  layout: LayoutResult,
): void {
  for (const [id, abs] of layout.positions) {
    const node = graph.nodes.get(id);
    if (!node) continue;
    node.x = abs.x;
    node.y = abs.y;
    const size = layout.sizes.get(id);
    if (size) {
      node.w = size.w;
      node.h = size.h;
    }
  }
}

/**
 * Применяет результат раскладки к живому DOM:
 *  - координаты вершин (дети — относительно нового родителя);
 *  - размеры границ;
 *  - слоты портов;
 *  - waypoints рёбер (перевод в систему координат родителя ребра);
 *  - позиции подписей жгутных рёбер (geometry.x, вне общего ствола).
 */
export function applyLayout(
  model: DiagramModel,
  graph: LayoutGraph,
  layout: LayoutResult,
  paths: Map<string, Pt[]>,
  labelPos: LabelPos = new Map(),
): void {
  // 1) вершины
  for (const [id, abs] of layout.positions) {
    const node = graph.nodes.get(id);
    if (!node) continue;
    const geo = node.cell.geometry;
    if (!geo) continue;
    let relX = abs.x;
    let relY = abs.y;
    if (node.parentId) {
      const parentAbs = layout.positions.get(node.parentId);
      if (parentAbs) {
        relX = abs.x - parentAbs.x;
        relY = abs.y - parentAbs.y;
      }
    } else {
      // XML-родитель — исключённая из раскладки ячейка (легенда и т.п.):
      // её origin не двигается; пишем координаты относительно него, иначе
      // вершина визуально уезжает на offset родителя (раскладка и рендер
      // расходились — линии задевали реальные прямоугольники)
      const exOrigin = parentOriginAbs(node.cell);
      relX = abs.x - exOrigin.x;
      relY = abs.y - exOrigin.y;
    }
    setGeoNums(geo, r2(relX), r2(relY));
    const size = layout.sizes.get(id);
    if (size) setGeoSize(geo, r2(size.w), r2(size.h));
  }

  // 2) порты: равномерные слоты по стороне portConstraint
  for (const node of graph.nodes.values()) {
    if (node.ports.length === 0) continue;
    const bySide = new Map<Side, typeof node.ports>();
    for (const p of node.ports) {
      const arr = bySide.get(p.constraint) ?? [];
      arr.push(p);
      bySide.set(p.constraint, arr);
    }
    for (const [side, ports] of bySide) {
      ports.forEach((p, i) => {
        const t = (i + 0.5) / ports.length;
        ensureGeometry(p.cell);
        const geo = p.cell.geometry!;
        geo.relative = true;
        geo.el?.setAttribute("relative", "1");
        if (side === "north" || side === "south") {
          geo.el?.setAttribute("x", String(t));
          geo.el?.setAttribute("y", side === "north" ? "0" : "1");
        } else {
          geo.el?.setAttribute("x", side === "west" ? "0" : "1");
          geo.el?.setAttribute("y", String(t));
        }
        // offset для центрирования порта на границе
        const doc = p.cell.el.ownerDocument;
        let offsetEl: Element | null = null;
        if (geo.el) {
          for (let k = 0; k < geo.el.childNodes.length; k++) {
            const ch = geo.el.childNodes[k];
            if (
              ch &&
              ch.nodeType === 1 &&
              (ch as Element).getAttribute("as") === "offset"
            ) {
              offsetEl = ch as Element;
            }
          }
          if (!offsetEl) {
            offsetEl = doc.createElement("mxPoint");
            offsetEl.setAttribute("as", "offset");
            geo.el.appendChild(offsetEl);
          }
          const halfW = -(geo.width || 24) / 2;
          const halfH = -(geo.height || 24) / 2;
          offsetEl.setAttribute("x", String(halfW));
          offsetEl.setAttribute("y", String(halfH));
        }
      });
    }
  }

  // 3) рёбра: waypoints
  for (const edge of graph.edges) {
    const pts = paths.get(edge.id);
    const geo = edge.cell.geometry;
    // перепривязка к узлам графа: в исходнике концы могут указывать на
    // порт-ячейки (16×16 floating-якоря) — drawio тянет линию к порту
    // в его позиции (диагонали). Точка крепления у нас задаётся пинами.
    if (edge.cell.source !== edge.sourceId) {
      edge.cell.el.setAttribute("source", edge.sourceId);
      edge.cell.source = edge.sourceId;
    }
    if (edge.cell.target !== edge.targetId) {
      edge.cell.el.setAttribute("target", edge.targetId);
      edge.cell.target = edge.targetId;
    }
    if (!pts || pts.length === 0 || !geo || !geo.el) continue;

    const origin = waypointOrigin(model, edge.cell, layout);
    const doc = geo.el.ownerDocument;

    // удалить старый Array as="points"
    for (let k = geo.el.childNodes.length - 1; k >= 0; k--) {
      const ch = geo.el.childNodes[k];
      if (ch && ch.nodeType === 1) {
        const el = ch as Element;
        if (el.tagName === "Array" && el.getAttribute("as") === "points") {
          geo.el.removeChild(el);
        }
      }
    }
    if (pts.length === 0) continue;

    const arr = doc.createElement("Array");
    arr.setAttribute("as", "points");
    // Terminals are represented by entry/exit pins. Duplicate terminal
    // waypoints make native arrow tangents degenerate and can hide the edge.
    for (const p of pts.slice(1, -1)) {
      const mp = doc.createElement("mxPoint");
      mp.setAttribute("x", String(r2(p.x - origin.x)));
      mp.setAttribute("y", String(r2(p.y - origin.y)));
      arr.appendChild(mp);
    }
    geo.el.appendChild(arr);
    geo.points = pts
      .slice(1, -1)
      .map((p) => ({ x: p.x - origin.x, y: p.y - origin.y }));

    // позиция подписи жгутного ребра: x ∈ [-1,1] вдоль пути (+relative=1),
    // чтобы подпись не ложилась на общий ствол жгута
    const lx = labelPos.get(edge.id);
    if (lx !== undefined) {
      geo.el.setAttribute("x", String(lx));
      if (geo.el.getAttribute("relative") !== "1") {
        geo.el.setAttribute("relative", "1");
      }
    }

    // 4) запрет перетрассировки drawio: её edgeStyle-роутер (orthogonalEdgeStyle)
    // не обходит препятствия и перерисовывает линию сквозь элементы. Убираем
    // edgeStyle (полилиния рисуется строго по нашим waypoints) и фиксируем
    // точки подключения на рассчитанных позициях (exit/entry)
    const src = graph.nodes.get(edge.sourceId);
    const tgt = graph.nodes.get(edge.targetId);
    if (src && tgt && pts.length >= 2) {
      const sSize = layout.sizes.get(src.id) ?? { w: src.w, h: src.h };
      const tSize = layout.sizes.get(tgt.id) ?? { w: tgt.w, h: tgt.h };
      const first = pts[0]!;
      const last = pts[pts.length - 1]!;
      const norm = (v: number): number =>
        Math.max(0, Math.min(1, Math.round(v * 1000) / 1000));
      const exitX = norm((first.x - src.x) / sSize.w);
      const exitY = norm((first.y - src.y) / sSize.h);
      const entryX = norm((last.x - tgt.x) / tSize.w);
      const entryY = norm((last.y - tgt.y) / tSize.h);
      let raw = edge.cell.styleRaw.replace(
        /(?:^|;)(?:edgeStyle|noEdgeStyle|exitX|exitY|exitDx|exitDy|exitPerimeter|entryX|entryY|entryDx|entryDy|entryPerimeter)=[^;]*/g,
        "",
      );
      // A leading semicolon suppresses mxGraph's default stylesheet.
      // Removing the first routing key must not introduce that marker.
      if (!edge.cell.styleRaw.startsWith(";")) raw = raw.replace(/^;+/, "");
      const pins = [
        "edgeStyle=none",
        "noEdgeStyle=1",
        `exitX=${exitX}`,
        `exitY=${exitY}`,
        "exitDx=0",
        "exitDy=0",
        "exitPerimeter=0",
        `entryX=${entryX}`,
        `entryY=${entryY}`,
        "entryDx=0",
        "entryDy=0",
        "entryPerimeter=0",
      ].join(";");
      raw = raw.length > 0 ? `${raw.replace(/;$/, "")};${pins}` : pins;
      edge.cell.el.setAttribute("style", raw);
      edge.cell.styleRaw = raw;
    }
  }
}

/** origin родителя ребра с учётом НОВЫХ позиций, если родитель — узел раскладки */
function waypointOrigin(
  model: DiagramModel,
  cell: DCell,
  layout: LayoutResult,
): { x: number; y: number } {
  let x = 0;
  let y = 0;
  let anc = cell.parentCell;
  const guard = new Set<string>();
  while (anc && anc.id !== "1" && anc.id !== "0" && !guard.has(anc.id)) {
    guard.add(anc.id);
    const newPos = layout.positions.get(anc.id);
    if (newPos) {
      x += newPos.x;
      y += newPos.y;
      break; // New positions are absolute, not offsets of each ancestor.
    } else {
      x += anc.geometry?.x ?? 0;
      y += anc.geometry?.y ?? 0;
    }
    anc = anc.parentCell;
  }
  void model;
  return { x, y };
}

function ensureGeometry(cell: DCell): void {
  if (cell.geometry) return;
  const doc = cell.el.ownerDocument;
  const geo = doc.createElement("mxGeometry");
  geo.setAttribute("as", "geometry");
  cell.el.appendChild(geo);
  cell.geometry = {
    x: 0,
    y: 0,
    width: 24,
    height: 24,
    relative: true,
    points: [],
    sourcePoint: null,
    targetPoint: null,
    offset: null,
    el: geo,
  };
}

/** Origin родительской цепочки (исходные координаты) — для метрик и рендера «до». */
export { parentOriginAbs };
