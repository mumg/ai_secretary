/**
 * Проверка результата раскладки: пересекают ли ортогональные отрезки связей чужие фигуры
 * и накладываются ли узлы друг на друга. Используется в тестах и в CLI (--check).
 */
import { parseStyle } from './drawio.js';

function edgePath(page, e) {
  const st = parseStyle(e.el.getAttr('style') || '');
  const s = page.absRect(e.source);
  const t = page.absRect(e.target);
  const port = (r, x, y) => [r.x + r.width * Number(x), r.y + r.height * Number(y)];
  const center = (r) => [r.x + r.width / 2, r.y + r.height / 2];
  const g = e.geometry;
  const arr = g && g.elements('Array').find((a) => a.getAttr('as') === 'points');
  let off = { x: 0, y: 0 };
  const parent = page.byId.get(e.parentId);
  if (parent && parent.isVertex && !page.layerIds.has(parent.id)) {
    const r = page.absRect(parent.id);
    off = { x: r.x, y: r.y };
  }
  const pts = arr ? arr.elements('mxPoint').map((p) => [Number(p.getAttr('x')) + off.x, Number(p.getAttr('y')) + off.y]) : [];
  const a = st.has('exitX') ? port(s, st.get('exitX'), st.get('exitY')) : center(s);
  const b = st.has('entryX') ? port(t, st.get('entryX'), st.get('entryY')) : center(t);
  return [a, ...pts, b];
}

function segHitsRect([x1, y1], [x2, y2], r, eps = 0.5) {
  const minX = Math.min(x1, x2);
  const maxX = Math.max(x1, x2);
  const minY = Math.min(y1, y2);
  const maxY = Math.max(y1, y2);
  const rx1 = r.x + eps;
  const rx2 = r.x + r.width - eps;
  const ry1 = r.y + eps;
  const ry2 = r.y + r.height - eps;
  if (x1 === x2) return x1 > rx1 && x1 < rx2 && maxY > ry1 && minY < ry2;
  if (y1 === y2) return y1 > ry1 && y1 < ry2 && maxX > rx1 && minX < rx2;
  // наклонный отрезок: проверка по выборке точек
  for (let i = 1; i < 50; i++) {
    const x = x1 + ((x2 - x1) * i) / 50;
    const y = y1 + ((y2 - y1) * i) / 50;
    if (x > rx1 && x < rx2 && y > ry1 && y < ry2) return true;
  }
  return false;
}

export function checkPage(page, { includeContainers = false } = {}) {
  const layers = page.layerIds;
  const isContainer = (c) => {
    const st = c.style;
    return st.get('container') === '1' || st.has('swimlane') || page.children(c.id).some((k) => k.isVertex);
  };
  const vertices = page.cells.filter((c) => c.isVertex && !c.isRelative && !layers.has(c.id) && !c.style.has('text') && (includeContainers || !isContainer(c)));
  const rects = new Map(vertices.map((v) => [v.id, page.absRect(v.id)]));
  const ancestors = (id) => {
    const set = new Set();
    let c = page.byId.get(page.byId.get(id).parentId);
    while (c && c.isVertex) {
      set.add(c.id);
      c = page.byId.get(c.parentId);
    }
    return set;
  };
  const edgeHits = [];
  const paths = [];
  for (const e of page.cells) {
    if (!e.isEdge || !e.source || !e.target || !page.byId.has(e.source) || !page.byId.has(e.target)) continue;
    const path = edgePath(page, e);
    paths.push({ id: e.id, path });
    for (let i = 1; i < path.length; i++) {
      for (const [id, r] of rects) {
        if (id === e.source || id === e.target || ancestors(e.source).has(id) || ancestors(e.target).has(id)) continue;
        if (segHitsRect(path[i - 1], path[i], r)) edgeHits.push({ edge: e.id, vertex: id, segment: i });
      }
    }
  }
  const overlaps = [];
  const list = [...rects];
  for (let i = 0; i < list.length; i++) {
    for (let j = i + 1; j < list.length; j++) {
      const [a, ra] = list[i];
      const [b, rb] = list[j];
      if (ra.x < rb.x + rb.width && rb.x < ra.x + ra.width && ra.y < rb.y + rb.height && rb.y < ra.y + ra.height) overlaps.push([a, b]);
    }
  }
  // пересечения связей между собой (ортогональные отрезки, без общих концов) — метрика читаемости, не ошибка
  let edgeCrossings = 0;
  for (let i = 0; i < paths.length; i++) {
    for (let j = i + 1; j < paths.length; j++) {
      const a = paths[i].path;
      const b = paths[j].path;
      for (let k = 1; k < a.length; k++) {
        for (let m = 1; m < b.length; m++) if (segCross(a[k - 1], a[k], b[m - 1], b[m])) edgeCrossings++;
      }
    }
  }
  return { page: page.name, edgeHits, overlaps, edgeCrossings, ok: edgeHits.length === 0 && overlaps.length === 0 };
}

/** строгое пересечение горизонтального и вертикального отрезков (касания и общие концы не считаются) */
function segCross(p1, p2, q1, q2) {
  const h = (a, b) => a[1] === b[1] && a[0] !== b[0];
  const v = (a, b) => a[0] === b[0] && a[1] !== b[1];
  let H;
  let V;
  if (h(p1, p2) && v(q1, q2)) [H, V] = [[p1, p2], [q1, q2]];
  else if (v(p1, p2) && h(q1, q2)) [H, V] = [[q1, q2], [p1, p2]];
  else return false;
  const x = V[0][0];
  const y = H[0][1];
  const e = 0.5;
  return x > Math.min(H[0][0], H[1][0]) + e && x < Math.max(H[0][0], H[1][0]) - e && y > Math.min(V[0][1], V[1][1]) + e && y < Math.max(V[0][1], V[1][1]) - e;
}
