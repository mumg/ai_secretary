/**
 * Раскладка «кольцо»: центральный узел и остальные узлы по эллипсу вокруг него.
 * Связи — прямые (edgeStyle=none), без точек излома; подпись смещена к узлу кольца.
 * Подходит для системного контекста (C1) и карты доменов.
 */
import { collectParticipants, COLUMN_DEFAULTS } from './columns.js';

export const RING_DEFAULTS = {
  center: null, // id центрального узла; по умолчанию — узел с наибольшей степенью
  gap: 30, // минимальный зазор между соседними узлами кольца
  ratio: 0.62, // отношение вертикальной полуоси к горизонтальной
  margin: 40,
  startAngle: -90, // градусы; первый узел сверху
  labelOffset: 0.35, // положение подписи: ближе к узлу кольца
  includeText: false,
};

function ellipsePerimeter(a, b) {
  return Math.PI * (3 * (a + b) - Math.sqrt((3 * a + b) * (a + 3 * b)));
}

export function layoutRing(page, options = {}) {
  const o = { ...RING_DEFAULTS, ...options };
  const P = collectParticipants(page, { ...COLUMN_DEFAULTS, groups: false, geometricGroups: false, anchorAncestors: true, includeText: o.includeText });
  if (!P.nodes.length) return { nodes: 0, edges: 0 };
  const deg = new Map(P.nodes.map((n) => [n, 0]));
  for (const e of P.edges) {
    deg.set(e.s, deg.get(e.s) + 1);
    deg.set(e.t, deg.get(e.t) + 1);
  }
  const center = o.center && deg.has(o.center) ? o.center : [...deg].sort((a, b) => b[1] - a[1])[0][0];
  const ring = P.nodes.filter((n) => n !== center);
  const rect = (id) => page.byId.get(id).rect;
  const maxW = Math.max(0, ...ring.map((n) => rect(n).width));
  const maxH = Math.max(0, ...ring.map((n) => rect(n).height));
  const c = rect(center);
  let rx = Math.max(c.width / 2 + maxW + 2 * o.gap, 200);
  // подбор радиуса: периметр должен вместить все узлы с зазором
  const need = ring.length * (maxW * 0.75 + maxH * 0.25 + o.gap);
  while (ellipsePerimeter(rx, rx * o.ratio) < need) rx += 10;
  const n = ring.length;
  // подбор радиуса: увеличивать, пока узлы кольца не перестанут перекрываться друг с другом и с центром
  const place = (rxv) => {
    const ryv = Math.max(rxv * o.ratio, c.height / 2 + maxH + 2 * o.gap);
    const cx = o.margin + rxv + maxW / 2;
    const cy = o.margin + ryv + maxH / 2;
    const rs = ring.map((id, i) => {
      const r = rect(id);
      const ang = (o.startAngle * Math.PI) / 180 + (2 * Math.PI * i) / n;
      return { id, x: cx + rxv * Math.cos(ang) - r.width / 2, y: cy + ryv * Math.sin(ang) - r.height / 2, width: r.width, height: r.height };
    });
    rs.push({ id: center, x: cx - c.width / 2, y: cy - c.height / 2, width: c.width, height: c.height });
    return rs;
  };
  const overlap = (a, b) => a.x < b.x + b.width + o.gap && b.x < a.x + a.width + o.gap && a.y < b.y + b.height + o.gap && b.y < a.y + a.height + o.gap;
  let rects = place(rx);
  for (let it = 0; it < 60; it++) {
    const bad = rects.some((a, i) => rects.some((b, j) => j > i && overlap(a, b)));
    if (!bad) break;
    rx *= 1.06;
    rects = place(rx);
  }
  for (const r of rects) page.byId.get(r.id).setRect(r);
  for (const e of P.edges) {
    const toRing = e.s === center ? o.labelOffset : e.t === center ? -o.labelOffset : 0;
    e.cell.setEdgeGeometry(null, toRing);
    const st = e.cell.style;
    st.set('edgeStyle', 'none');
    for (const k of ['exitX', 'exitY', 'exitDx', 'exitDy', 'entryX', 'entryY', 'entryDx', 'entryDy']) st.delete(k);
    e.cell.style = st;
  }
  return { nodes: P.nodes.length, edges: P.edges.length, center, skippedEdges: P.skipped };
}
