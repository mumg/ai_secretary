/**
 * Раскладка C2 (контейнеры системы) по правилу композиции:
 *   - роли/пользователи — строкой сверху;
 *   - внутри границы системы ярусы сверху вниз: UI → сервисы → базы данных;
 *   - внешние системы — по контуру границы, кроме верха (левая сторона, низ, правая сторона),
 *     непрерывными группами по цвету: внешние (серые) начинаются слева сверху, системы МТС (красные)
 *     заканчиваются справа сверху, прочие цвета — в середине низа. Переполнение стороны продолжается по низу.
 *
 * Маршрутизация — по сетке каналов: горизонтальные коридоры между ярусами и вертикальные каналы между колонками.
 * Связь выходит из верха/низа контейнера в коридор, идёт по коридорам и каналам и входит в цель сверху/снизу,
 * поэтому не пересекает фигуры. Дорожки каналов назначаются по правилу «вложенных вееров» (tracks.js).
 * Связи уровня системы (от самой границы) идут прямо к её краю.
 */
import { assignTracks } from './tracks.js';
import { classifyC1 } from './c1.js';
import { labelPos, pathLen, plainLabel, parentOffset } from './columns.js';

export const C2_DEFAULTS = {
  system: null, // id границы системы; по умолчанию — контейнер type=systemBoundary или с наибольшим числом детей
  columnsCount: null, // число колонок сетки; по умолчанию ≈ sqrt(сервисов × aspect), не больше maxColumns
  aspect: 1.6,
  maxColumns: 8,
  lane: 12, // шаг дорожек
  chPad: 14, // поля канала/коридора
  minChannel: 36,
  minCorridor: 36,
  boundaryPad: 16,
  boundaryLabel: 50, // полоса подписи границы внизу
  extVGap: 30,
  extHGap: 40,
  userGap: 110, // зазор между ролями и границей (подписи связей ролей)
  bottomGap: 130, // зазор между границей и нижними внешними системами (подписи)
  userHGap: 60,
  charWidth: 6.2,
  minLabelZone: 120,
  maxLabelZone: 340,
  sweeps: 6,
  includeText: false,
  edgeStyle: 'none',
  avoidFixed: 'below',
  fixedGap: 40,
};

const low = (v) => String(v || '').toLowerCase();
const truthy = (v) => v !== undefined && v !== null && v !== '0' && v !== 'false' && v !== false;

export function tierOf(cell) {
  const forced = low(cell.meta('c2Tier'));
  if (['ui', 'service', 'db'].includes(forced)) return forced;
  const kind = low(cell.meta('kind'));
  if (kind === 'ui' || kind === 'db' || kind === 'service') return kind;
  const shape = low(cell.style.get('shape'));
  const t = low(cell.meta('c4Type'));
  if (shape.includes('cylinder') || t.includes('database') || kind === 'database' || kind === 'storage') return 'db';
  if (shape.includes('webbrowser') || shape.includes('browserwindow') || shape.includes('mobile') || kind === 'web' || kind === 'mobile' || t.includes('web app') || t.includes('ui')) return 'ui';
  return 'service';
}

export function layoutC2(page, options = {}) {
  const o = { ...C2_DEFAULTS, ...options };
  for (const key of ['maxColumns', 'columnsCount']) {
    if ((key === 'maxColumns' || o[key] !== null) && (!Number.isInteger(o[key]) || o[key] < 1)) throw new Error(`${key}: ожидается положительное целое число`);
  }
  const layers = page.layerIds;
  const ignored = (c) => truthy(c.meta('layoutIgnore')) || (!o.includeText && c.style.has('text'));
  const isDeco = (c) => c.isVertex && c.isRelative;
  const realKids = (id) => page.children(id).filter((k) => k.isVertex && !isDeco(k) && !ignored(k));
  const allTop = page.cells.filter((c) => c.isVertex && layers.has(c.parentId));
  const top = allTop.filter((c) => !ignored(c));

  // --- граница системы и состав
  if (o.system && !top.some((c) => c.id === o.system)) throw new Error(`Не найдена граница системы: ${o.system}`);
  let boundary = o.system;
  if (!boundary) {
    const cands = top.filter((c) => realKids(c.id).length);
    const sb = top.find((c) => low(c.meta('type')) === 'systemboundary' || low(c.meta('c4Type')) === 'systemboundary');
    boundary = (sb || cands.sort((a, b) => realKids(b.id).length - realKids(a.id).length)[0] || {}).id;
  }
  if (!boundary) throw new Error('C2: не найдена граница системы');
  const inner = realKids(boundary).map((c) => c.id);
  const innerSet = new Set(inner);
  const roles = top.filter((c) => c.id !== boundary && classifyC1(c) === 'top').map((c) => c.id);
  const roleSet = new Set(roles);
  const exts = top.filter((c) => c.id !== boundary && !roleSet.has(c.id)).map((c) => c.id);
  const extSet = new Set(exts);
  const tier = new Map(inner.map((id) => [id, tierOf(page.byId.get(id))]));
  const docIdx = new Map(page.cells.map((c, i) => [c.id, i]));

  // --- связи
  const anchor = (id) => {
    let c = page.byId.get(id);
    while (c && isDeco(c)) c = page.byId.get(c.parentId);
    if (!c) return null;
    return innerSet.has(c.id) || roleSet.has(c.id) || extSet.has(c.id) || c.id === boundary ? c.id : null;
  };
  const edges = [];
  const skipped = [];
  for (const e of page.cells) {
    if (!e.isEdge) continue;
    if (truthy(e.meta('layoutIgnore'))) {
      skipped.push({ id: e.id, reason: 'layoutIgnore' });
      continue;
    }
    if (!e.source || !e.target) {
      skipped.push({ id: e.id, reason: 'нет source/target' });
      continue;
    }
    const s = anchor(e.source);
    const t = anchor(e.target);
    if (!s || !t) {
      skipped.push({ id: e.id, reason: 'конец связи не участвует в раскладке' });
      continue;
    }
    if (s === t) {
      skipped.push({ id: e.id, reason: 'петля' });
      continue;
    }
    if ((s === boundary && innerSet.has(t)) || (t === boundary && innerSet.has(s))) {
      skipped.push({ id: e.id, reason: 'связь границы со своим элементом' });
      continue;
    }
    edges.push({ id: e.id, cell: e, s, t, decoS: s !== e.source ? e.source : null, decoT: t !== e.target ? e.target : null });
  }
  const nb = new Map([...inner, ...roles, ...exts].map((id) => [id, []]));
  for (const e of edges) {
    if (nb.has(e.s) && nb.has(e.t)) {
      nb.get(e.s).push(e.t);
      nb.get(e.t).push(e.s);
    }
  }

  // --- ярусы и строки сетки
  const ui = inner.filter((id) => tier.get(id) === 'ui');
  const svc = inner.filter((id) => tier.get(id) === 'service');
  const db = inner.filter((id) => tier.get(id) === 'db');
  const K = Math.max(1, Math.min(o.maxColumns, o.columnsCount || Math.ceil(Math.sqrt(Math.max(1, svc.length) * o.aspect))));
  // глубина сервиса: длина пути вызовов от UI (вызывающие — выше)
  const svcSet = new Set(svc);
  const depth = new Map();
  const calls = new Map(svc.map((id) => [id, []]));
  for (const e of edges) if (svcSet.has(e.s) && svcSet.has(e.t)) calls.get(e.s).push(e.t);
  const calledByUi = new Set(edges.filter((e) => tier.get(e.s) === 'ui' && svcSet.has(e.t)).map((e) => e.t));
  const visit = (id, d, seen) => {
    if (seen.has(id)) return;
    if ((depth.get(id) ?? -1) >= d) return;
    depth.set(id, d);
    seen.add(id);
    for (const t of calls.get(id)) visit(t, d + 1, seen);
    seen.delete(id);
  };
  for (const id of svc) if (calledByUi.has(id)) visit(id, 0, new Set());
  for (const id of svc) if (!depth.has(id)) visit(id, 0, new Set());
  const chunk = (ids) => {
    if (!ids.length) return [];
    const n = Math.ceil(ids.length / K);
    const per = Math.ceil(ids.length / n);
    const rows = [];
    for (let i = 0; i < ids.length; i += per) rows.push(ids.slice(i, i + per));
    return rows;
  };
  const byDoc = (a, b) => docIdx.get(a) - docIdx.get(b);
  const rows = [
    ...chunk([...ui].sort(byDoc)),
    ...chunk([...svc].sort((a, b) => depth.get(a) - depth.get(b) || byDoc(a, b))),
    ...chunk([...db].sort(byDoc)),
  ];
  const R = rows.length;
  const rowOf = new Map();
  rows.forEach((r, i) => r.forEach((id) => rowOf.set(id, i)));

  // --- колонки: барицентр соседей и упорядоченная расстановка по слотам
  const colOf = new Map();
  rows.forEach((r) => {
    const off = Math.floor((K - r.length) / 2);
    r.forEach((id, i) => colOf.set(id, off + i));
  });
  const place = (r) => {
    const row = rows[r];
    const bary = new Map(
      row.map((id) => {
        const ns = (nb.get(id) || []).filter((v) => colOf.has(v) && rowOf.get(v) !== r);
        return [id, ns.length ? ns.reduce((s, v) => s + colOf.get(v), 0) / ns.length : colOf.get(id)];
      }),
    );
    row.sort((a, b) => bary.get(a) - bary.get(b) || byDoc(a, b));
    const n = row.length;
    const p = row.map((id) => Math.round(bary.get(id)));
    for (let i = 0; i < n; i++) p[i] = Math.max(p[i], i === 0 ? 0 : p[i - 1] + 1);
    for (let i = n - 1; i >= 0; i--) p[i] = Math.min(p[i], i === n - 1 ? K - 1 : p[i + 1] - 1);
    for (let i = 0; i < n; i++) p[i] = Math.max(p[i], i === 0 ? 0 : p[i - 1] + 1);
    row.forEach((id, i) => colOf.set(id, p[i]));
  };
  for (let it = 0; it < o.sweeps; it++) {
    for (let r = 0; r < R; r++) place(r);
    for (let r = R - 1; r >= 0; r--) place(r);
  }

  // --- внешние системы по контуру: группы по цвету
  const colorKey = (id) => {
    const c = page.byId.get(id);
    return low(c.style.get('fillColor')) || low(c.meta('c4Type')) || 'none';
  };
  const groups = new Map();
  for (const id of exts) {
    const k = colorKey(id);
    if (!groups.has(k)) groups.set(k, []);
    groups.get(k).push(id);
  }
  const groupSide = (ids) => {
    const cnt = { left: 0, right: 0, other: 0 };
    for (const id of ids) {
      const s = classifyC1(page.byId.get(id));
      cnt[s === 'left' || s === 'right' ? s : 'other']++;
    }
    return cnt.right >= cnt.left && cnt.right >= cnt.other ? 'right' : cnt.left >= cnt.other ? 'left' : 'bottom';
  };
  const meanRow = (id) => {
    const ns = (nb.get(id) || []).filter((v) => rowOf.has(v));
    return ns.length ? ns.reduce((s, v) => s + rowOf.get(v), 0) / ns.length : (R - 1) / 2;
  };
  const meanCol = (id) => {
    const ns = (nb.get(id) || []).filter((v) => colOf.has(v));
    return ns.length ? ns.reduce((s, v) => s + colOf.get(v), 0) / ns.length : (K - 1) / 2;
  };
  const gl = [];
  const gr = [];
  const gb = [];
  for (const [k, ids] of [...groups].sort((a, b) => b[1].length - a[1].length || a[0].localeCompare(b[0]))) {
    const side = groupSide(ids);
    const sorted = [...ids].sort((a, b) => meanRow(a) - meanRow(b) || meanCol(a) - meanCol(b) || byDoc(a, b));
    if (side === 'left') gl.push(...sorted);
    else if (side === 'right') gr.push(...sorted);
    else gb.push(...[...ids].sort((a, b) => meanCol(a) - meanCol(b) || byDoc(a, b)));
  }

  // --- размеры
  const rect = (id) => page.byId.get(id).rect;
  const colW = Math.max(...inner.map((id) => rect(id).width), 120);
  const rowH = rows.map((r) => Math.max(...r.map((id) => rect(id).height)));
  const extW = Math.max(0, ...exts.map((id) => rect(id).width));
  const extH = Math.max(0, ...exts.map((id) => rect(id).height));
  // Вместимость боковых сторон фиксируем до маршрутизации: перенос систем между
  // сторонами при расширении каналов менял бы доступы уже назначенных связей.
  const baseHeight = 2 * o.boundaryPad + o.boundaryLabel + rowH.reduce((s, h) => s + h, 0) + (R + 1) * o.minCorridor;
  const cap = Math.max(1, Math.floor((baseHeight + o.extVGap) / (extH + o.extVGap)));
  const left = gl.slice(0, cap);
  const right = gr.slice(0, cap);
  const bottomSeq = [...gl.slice(cap), ...gb, ...gr.slice(cap).reverse()];

  // --- геометрия по числу дорожек (два прохода)
  const roleIds = [...roles].sort((a, b) => {
    const ua = (nb.get(a) || []).filter((v) => colOf.has(v));
    const ub = (nb.get(b) || []).filter((v) => colOf.has(v));
    const ma = ua.length ? ua.reduce((s, v) => s + colOf.get(v), 0) / ua.length : K / 2;
    const mb = ub.length ? ub.reduce((s, v) => s + colOf.get(v), 0) / ub.length : K / 2;
    return ma - mb || byDoc(a, b);
  });
  const sideLabel = (ids) => {
    let m = 0;
    for (const e of edges) if (ids.has(e.s) || ids.has(e.t)) m = Math.max(m, ...plainLabel(e.cell.resolvedLabel).map((s) => s.length), 0);
    return Math.min(o.maxLabelZone, Math.max(o.minLabelZone, m * o.charWidth + 40));
  };
  const extGapL = sideLabel(new Set(gl));
  const extGapR = sideLabel(new Set(gr));

  const geometry = (corrCount, chanCount) => {
    const G = {};
    G.chW = Array.from({ length: K + 1 }, (_, v) => Math.max(o.minChannel, 2 * o.chPad + (chanCount[v] || 0) * o.lane));
    G.coH = Array.from({ length: R + 1 }, (_, c) => Math.max(o.minCorridor, 2 * o.chPad + (corrCount[c] || 0) * o.lane));
    // Нижние системы — одним рядом: подход к дальнему ряду проходил бы через ближний.
    const bottomWidth = Math.max(0, bottomSeq.length * (extW + o.extHGap) - o.extHGap);
    const gridWidth = 2 * o.boundaryPad + K * colW + G.chW.reduce((s, w) => s + w, 0);
    const extra = Math.max(0, bottomWidth - gridWidth) / (K + 1);
    G.chW = G.chW.map((w) => w + extra);
    G.bx = 0;
    G.chX = [];
    G.colX = [];
    let x = G.bx + o.boundaryPad;
    for (let v = 0; v <= K; v++) {
      G.chX.push(x);
      x += G.chW[v];
      if (v < K) {
        G.colX.push(x);
        x += colW;
      }
    }
    G.bw = x + o.boundaryPad - G.bx;
    G.by = 0;
    G.coY = [];
    G.rowY = [];
    let y = G.by + o.boundaryPad;
    for (let c = 0; c <= R; c++) {
      G.coY.push(y);
      y += G.coH[c];
      if (c < R) {
        G.rowY.push(y);
        y += rowH[c];
      }
    }
    G.bh = y + o.boundaryPad + o.boundaryLabel - G.by;
    // стороны контура
    const slotH = extH + o.extVGap;
    G.pos = new Map();
    const sideY = (n, i) => G.by + (G.bh - (n * slotH - o.extVGap)) / 2 + i * slotH;
    left.forEach((id, i) => G.pos.set(id, { x: G.bx - extGapL - rect(id).width, y: sideY(left.length, i), side: 'L' }));
    right.forEach((id, i) => G.pos.set(id, { x: G.bx + G.bw + extGapR, y: sideY(right.length, i), side: 'R' }));
    const bottomX = G.bx + (G.bw - bottomWidth) / 2;
    bottomSeq.forEach((id, i) => G.pos.set(id, { x: bottomX + i * (extW + o.extHGap) + (extW - rect(id).width) / 2, y: G.by + G.bh + o.bottomGap, side: 'B' }));
    // роли сверху: по барицентру связанных контейнеров, без наложений
    const roleW = roleIds.map((id) => rect(id).width);
    const roleH = Math.max(0, ...roleIds.map((id) => rect(id).height));
    const desired = roleIds.map((id, i) => {
      const ns = (nb.get(id) || []).filter((v) => colOf.has(v));
      const cx = ns.length ? ns.reduce((s, v) => s + G.colX[colOf.get(v)] + colW / 2, 0) / ns.length : G.bx + G.bw / 2;
      return cx - roleW[i] / 2;
    });
    for (let i = 1; i < desired.length; i++) desired[i] = Math.max(desired[i], desired[i - 1] + roleW[i - 1] + o.userHGap);
    const total = desired.length ? desired[desired.length - 1] + roleW[roleW.length - 1] - desired[0] : 0;
    if (desired.length && (desired[0] < G.bx || desired[0] + total > G.bx + G.bw)) {
      const x0 = G.bx + (G.bw - total) / 2;
      const d0 = desired[0];
      for (let i = 0; i < desired.length; i++) desired[i] += x0 - d0;
    }
    roleIds.forEach((id, i) => G.pos.set(id, { x: desired[i], y: G.by - o.userGap - roleH + (roleH - rect(id).height), side: 'T' }));
    // контейнеры
    for (const id of inner) {
      const r = rect(id);
      G.pos.set(id, { x: G.colX[colOf.get(id)] + (colW - r.width) / 2, y: G.rowY[rowOf.get(id)] + (rowH[rowOf.get(id)] - r.height) / 2, side: 'I' });
    }
    return G;
  };

  // --- доступы концов к сетке и маршруты (логические)
  const access = (id, deco, G, other) => {
    // возвращает {type:'C', c, pos} | {type:'V', v, pos} | {type:'X'} (граница)
    if (id === boundary) return { type: 'X' };
    const p = G.pos.get(id);
    const r = rect(id);
    if (innerSet.has(id)) {
      const row = rowOf.get(id);
      if (deco) {
        const d = page.byId.get(deco);
        return { type: 'C', c: d.rect.y >= 0.99 ? row + 1 : row, node: id, deco };
      }
      return { type: 'C', c: other === 'up' ? row : other === 'down' ? row + 1 : null, node: id };
    }
    if (p.side === 'T') return { type: 'C', c: 0, node: id, outside: 'up' };
    if (p.side === 'B') return { type: 'C', c: R, node: id, outside: 'down' };
    return { type: 'V', v: p.side === 'L' ? 0 : K, node: id, y: p.y + r.height / 2 };
  };

  const buildRoutes = (G) => {
    const routes = [];
    const loadV = new Array(K + 1).fill(0);
    const cyOf = (c) => G.coY[c] + G.coH[c] / 2;
    const cxOf = (v) => G.chX[v] + G.chW[v] / 2;
    const nodeCx = (id) => G.pos.get(id).x + rect(id).width / 2;
    for (const e of edges) {
      // направление между концами для выбора верх/низ
      const ra = rowOf.has(e.s) ? rowOf.get(e.s) : null;
      const rb = rowOf.has(e.t) ? rowOf.get(e.t) : null;
      let A;
      let B;
      if (e.s === boundary || e.t === boundary) {
        routes.push({ e, direct: true });
        continue;
      }
      if (ra !== null && rb !== null) {
        if (ra < rb) {
          A = access(e.s, e.decoS, G, 'down');
          B = access(e.t, e.decoT, G, 'up');
        } else if (ra > rb) {
          A = access(e.s, e.decoS, G, 'up');
          B = access(e.t, e.decoT, G, 'down');
        } else {
          A = access(e.s, e.decoS, G, 'down');
          B = access(e.t, e.decoT, G, 'down');
        }
      } else {
        A = access(e.s, e.decoS, G, null);
        B = access(e.t, e.decoT, G, null);
        // контейнер — к ближайшему коридору относительно другого конца
        const fix = (X, Y) => {
          if (X.type !== 'C' || X.c !== null) return;
          const row = rowOf.get(X.node);
          const oy = Y.type === 'V' ? Y.y : Y.c !== null ? (Y.c <= row ? -1 : 1e9) : 0;
          const yTop = cyOf(row);
          const yBot = cyOf(row + 1);
          X.c = Math.abs(oy - yTop) <= Math.abs(oy - yBot) ? row : row + 1;
        };
        fix(A, B);
        fix(B, A);
      }
      const xOf = (X) => (X.type === 'C' ? nodeCx(X.node) : cxOf(X.v));
      const segs = [];
      if (A.type === 'C' && B.type === 'C') {
        if (A.c === B.c) segs.push({ t: 'H', c: A.c });
        else {
          const xa = xOf(A);
          const xb = xOf(B);
          let best = null;
          for (let v = 0; v <= K; v++) {
            const xv = cxOf(v);
            const cost = Math.abs(xv - xa) + Math.abs(xv - xb) + loadV[v] * 2;
            if (!best || cost < best.cost) best = { v, cost };
          }
          loadV[best.v]++;
          segs.push({ t: 'H', c: A.c }, { t: 'V', v: best.v }, { t: 'H', c: B.c });
        }
      } else if (A.type === 'V' && B.type === 'C') segs.push({ t: 'V', v: A.v }, { t: 'H', c: B.c });
      else if (A.type === 'C' && B.type === 'V') segs.push({ t: 'H', c: A.c }, { t: 'V', v: B.v });
      else if (A.v === B.v) segs.push({ t: 'V', v: A.v });
      else {
        const c = Math.abs(A.y - cyOf(0)) + Math.abs(B.y - cyOf(0)) < Math.abs(A.y - cyOf(R)) + Math.abs(B.y - cyOf(R)) ? 0 : R;
        segs.push({ t: 'V', v: A.v }, { t: 'H', c }, { t: 'V', v: B.v });
      }
      routes.push({ e, A, B, segs });
    }
    return routes;
  };

  // координаты точек маршрута при заданных дорожках
  const realize = (G, routes, tracksH, tracksV, ports) => {
    const yT = (c, k) => G.coY[c] + o.chPad + (tracksH.get(k) ?? 0) * o.lane + (tracksH.size ? 0 : G.coH[c] / 2 - o.chPad);
    const xT = (v, k) => G.chX[v] + o.chPad + (tracksV.get(k) ?? 0) * o.lane + (tracksV.size ? 0 : G.chW[v] / 2 - o.chPad);
    for (const rt of routes) {
      if (rt.direct) continue;
      const { A, B, segs, e } = rt;
      const P = [];
      const endPt = (X, which) => {
        const id = X.node;
        const pr = G.pos.get(id);
        const r = rect(id);
        const pf = ports.get(e.id + ':' + which) ?? 0.5;
        if (X.type === 'V') return X.v === 0 ? [pr.x + r.width, pr.y + r.height * pf] : [pr.x, pr.y + r.height * pf];
        if (X.deco) {
          const d = page.byId.get(X.deco);
          const dr = d.rect;
          const off = d.offset;
          const x = pr.x + dr.x * r.width + off.x + dr.width / 2;
          const yy = pr.y + dr.y * r.height + off.y;
          return [x, dr.y >= 0.99 ? yy + dr.height : yy];
        }
        const isTopAccess = X.c === rowOf.get(id) || X.outside === 'down';
        const y = X.outside === 'up' ? pr.y + r.height : isTopAccess ? pr.y : pr.y + r.height;
        return [pr.x + r.width * pf, y];
      };
      const s = endPt(A, 'S');
      const t = endPt(B, 'T');
      let cur = s;
      segs.forEach((sg, i) => {
        const key = e.id + ':' + i;
        if (sg.t === 'H') {
          const y = yT(sg.c, key);
          P.push([cur[0], y]);
          // конец сегмента: следующий канал или конечная точка
          const nx = i + 1 < segs.length ? xT(segs[i + 1].v, e.id + ':' + (i + 1)) : t[0];
          P.push([nx, y]);
          cur = [nx, y];
        } else {
          const x = xT(sg.v, key);
          P.push([x, cur[1]]);
          const ny = i + 1 < segs.length ? yT(segs[i + 1].c, e.id + ':' + (i + 1)) : t[1];
          P.push([x, ny]);
          cur = [x, ny];
        }
      });
      rt.s = s;
      rt.t = t;
      // Каждому логическому сегменту соответствует ровно пара точек.
      // Общие точки поворота нужны при назначении дорожек; удаляем их только при записи.
      rt.pts = P;
    }
  };

  // --- проход 1: оценочная геометрия, маршруты, порты, дорожки
  let G = geometry([], []);
  let routes = buildRoutes(G);
  const solve = (Gx) => {
    // порты на сторонах: по направлению первого горизонтального/вертикального хода
    const ports = new Map();
    const sides = new Map();
    const addSide = (k, entry) => {
      if (!sides.has(k)) sides.set(k, []);
      sides.get(k).push(entry);
    };
    realize(Gx, routes, new Map(), new Map(), ports);
    for (const rt of routes) {
      if (rt.direct) continue;
      for (const [X, which] of [
        [rt.A, 'S'],
        [rt.B, 'T'],
      ]) {
        if (X.deco) continue;
        const near = which === 'S' ? rt.pts[1] || rt.t : rt.pts[rt.pts.length - 2] || rt.s;
        const sideKey = X.type === 'V' ? X.node + ':V' : X.node + ':' + (X.outside || (X.c === rowOf.get(X.node) ? 'top' : 'bottom'));
        addSide(sideKey, { key: rt.e.id + ':' + which, sort: X.type === 'V' ? near[1] : near[0] });
      }
    }
    for (const [k, list] of sides) {
      list.sort((a, b) => a.sort - b.sort);
      const node = k.split(':').slice(0, -1).join(':');
      // на верхней стороне контейнера с портами-декорациями — свободный участок справа от портов
      let lo = 0.12;
      let hi = 0.88;
      if (k.endsWith(':top') && innerSet.has(node)) {
        const decos = page.children(node).filter((d) => d.isVertex && d.isRelative && d.rect.y < 0.01).map((d) => d.rect.x);
        if (decos.length && Math.max(...decos) + 0.12 < hi - 0.15) lo = Math.max(...decos) + 0.12;
      }
      list.forEach((it, i) => ports.set(it.key, lo + ((hi - lo) * (i + 1)) / (list.length + 1)));
    }
    realize(Gx, routes, new Map(), new Map(), ports);
    // дорожки
    const itemsH = new Map();
    const itemsV = new Map();
    const push = (m, ch, it) => {
      if (!m.has(ch)) m.set(ch, []);
      m.get(ch).push(it);
    };
    for (const rt of routes) {
      if (rt.direct) continue;
      // сегменты пути: соответствуют segs по порядку (каждый seg = пара точек pts)
      let pi = 0;
      rt.segs.forEach((sg, i) => {
        const a = rt.pts[pi];
        const b = rt.pts[pi + 1];
        pi += 2;
        if (!a || !b) return;
        const prev = i === 0 ? rt.s : rt.pts[2 * i - 2];
        const next = i === rt.segs.length - 1 ? rt.t : rt.pts[2 * i + 3];
        const key = rt.e.id + ':' + i;
        if (sg.t === 'H') {
          const it = { key, lo: Math.min(a[0], b[0]), hi: Math.max(a[0], b[0]), A: [], B: [] };
          for (const [pt, nbp] of [
            [a, prev],
            [b, next],
          ]) if (nbp) (nbp[1] < pt[1] ? it.A : it.B).push(pt[0]);
          push(itemsH, sg.c, it);
        } else {
          const it = { key, lo: Math.min(a[1], b[1]), hi: Math.max(a[1], b[1]), A: [], B: [] };
          for (const [pt, nbp] of [
            [a, prev],
            [b, next],
          ]) if (nbp) (nbp[0] < pt[0] ? it.A : it.B).push(pt[1]);
          push(itemsV, sg.v, it);
        }
      });
    }
    const tracksH = new Map();
    const tracksV = new Map();
    const corrCount = [];
    const chanCount = [];
    for (const [c, items] of itemsH) {
      const r = assignTracks(items, { near: o.lane / 2, gap: o.lane / 2 });
      for (const [k, t] of r.track) tracksH.set(k, t);
      corrCount[c] = r.count;
    }
    for (const [v, items] of itemsV) {
      const r = assignTracks(items, { near: o.lane / 2, gap: o.lane / 2 });
      for (const [k, t] of r.track) tracksV.set(k, t);
      chanCount[v] = r.count;
    }
    return { ports, tracksH, tracksV, corrCount, chanCount };
  };
  let S;
  const reservedH = Array(R + 1).fill(0);
  const reservedV = Array(K + 1).fill(0);
  // Расширение сетки может изменить выбор каналов. Повторяем назначение,
  // пока все дорожки не поместятся; резерв растёт и ограничен числом сегментов.
  while (true) {
    routes = buildRoutes(G);
    S = solve(G);
    let grew = false;
    for (const [reserved, counts] of [[reservedH, S.corrCount], [reservedV, S.chanCount]]) {
      for (let i = 0; i < reserved.length; i++) {
        if ((counts[i] || 0) > reserved[i]) {
          reserved[i] = counts[i];
          grew = true;
        }
      }
    }
    if (!grew) break;
    G = geometry(reservedH, reservedV);
  }
  realize(G, routes, S.tracksH, S.tracksV, S.ports);

  // --- обход неподвижных фигур (заголовки, легенды): сдвиг всей раскладки вниз
  let dy = 0;
  if (o.avoidFixed && o.avoidFixed !== 'none') {
    const fixed = allTop.filter((c) => c.id !== boundary && !roleSet.has(c.id) && !extSet.has(c.id)).map((c) => page.absRect(c.id));
    const all = [...G.pos.entries()].map(([id, p]) => ({ x: p.x, y: p.y, w: rect(id).width, h: rect(id).height }));
    all.push({ x: G.bx, y: G.by, w: G.bw, h: G.bh });
    const x1 = Math.min(...all.map((r) => r.x));
    const x2 = Math.max(...all.map((r) => r.x + r.w));
    const y1 = Math.min(...all.map((r) => r.y));
    const y2 = Math.max(...all.map((r) => r.y + r.h));
    const hit = fixed.filter((f) => f.x < x2 && f.x + f.width > x1 && f.y < y2 && f.y + f.height > y1);
    if (hit.length) dy = Math.max(...hit.map((f) => f.y + f.height)) + o.fixedGap - y1;
  }

  // --- запись: граница, контейнеры, роли, внешние системы
  const bcell = page.byId.get(boundary);
  const boff = parentOffset(page, bcell);
  bcell.setRect({ x: G.bx - boff.x, y: G.by + dy - boff.y, width: G.bw, height: G.bh });
  for (const [id, p] of G.pos) {
    const c = page.byId.get(id);
    const r = rect(id);
    if (innerSet.has(id)) c.setRect({ x: p.x - G.bx, y: p.y - G.by, width: r.width, height: r.height });
    else {
      const off = parentOffset(page, c);
      c.setRect({ x: p.x - off.x, y: p.y + dy - off.y, width: r.width, height: r.height });
    }
  }
  // --- запись связей
  const bR = { x: G.bx, y: G.by, w: G.bw, h: G.bh };
  const fr = (v) => String(Math.round(Math.max(0, Math.min(1, v)) * 1000) / 1000);
  const setStyle = (cell, ex, ey, nx, ny) => {
    const st = cell.style;
    if (o.edgeStyle === 'none') st.delete('edgeStyle');
    st.set('exitX', fr(ex));
    st.set('exitY', fr(ey));
    st.set('entryX', fr(nx));
    st.set('entryY', fr(ny));
    for (const k of ['exitDx', 'exitDy', 'entryDx', 'entryDy']) st.set(k, '0');
    st.set('exitPerimeter', '0');
    st.set('entryPerimeter', '0');
    cell.style = st;
  };
  const relOf = (id, pt) => {
    const p = G.pos.get(id);
    const r = rect(id);
    return [(pt[0] - p.x) / r.width, (pt[1] - p.y) / r.height];
  };
  let directCount = 0;
  for (const rt of routes) {
    const e = rt.e;
    const off = parentOffset(page, e.cell);
    const sh = (pts) => pts.map(([x, y]) => [x - off.x, y + dy - off.y]);
    if (rt.direct) {
      // связь уровня системы: прямо к краю границы
      directCount++;
      const other = e.s === boundary ? e.t : e.s;
      const p = G.pos.get(other);
      const r = rect(other);
      let oPt;
      let bPt;
      if (p.side === 'L') {
        const y = Math.max(bR.y + 20, Math.min(bR.y + bR.h - 20, p.y + r.height / 2));
        oPt = [p.x + r.width, y];
        bPt = [bR.x, y];
      } else if (p.side === 'R') {
        const y = Math.max(bR.y + 20, Math.min(bR.y + bR.h - 20, p.y + r.height / 2));
        oPt = [p.x, y];
        bPt = [bR.x + bR.w, y];
      } else if (p.side === 'B') {
        const x = Math.max(bR.x + 20, Math.min(bR.x + bR.w - 20, p.x + r.width / 2));
        oPt = [x, p.y];
        bPt = [x, bR.y + bR.h];
      } else {
        const x = Math.max(bR.x + 20, Math.min(bR.x + bR.w - 20, p.x + r.width / 2));
        oPt = [x, p.y + r.height];
        bPt = [x, bR.y];
      }
      const [ox, oy] = relOf(other, oPt);
      const bx = (bPt[0] - bR.x) / bR.w;
      const by = (bPt[1] - bR.y) / bR.h;
      e.cell.setEdgeGeometry(null, e.s === boundary ? 0.3 : -0.3);
      if (e.s === boundary) setStyle(e.cell, bx, by, ox, oy);
      else setStyle(e.cell, ox, oy, bx, by);
      continue;
    }
    const path = [rt.s, ...rt.pts, rt.t];
    // подпись: на внешнем отрезке (между внешней системой/ролью и границей) или на самом длинном горизонтальном
    let lx = 0;
    const L = pathLen(path);
    const outsideA = rt.A.type === 'V' || rt.A.outside;
    const outsideB = rt.B.type === 'V' || rt.B.outside;
    if (outsideA || outsideB) {
      const first = outsideA;
      const seg = first ? [path[0], path[1]] : [path[path.length - 2], path[path.length - 1]];
      const len = Math.abs(seg[1][0] - seg[0][0]) + Math.abs(seg[1][1] - seg[0][1]);
      lx = labelPos(path, first ? len / 2 : L - len / 2);
    } else {
      let best = 0;
      let acc = 0;
      let at = L / 2;
      for (let i = 1; i < path.length; i++) {
        const l = Math.abs(path[i][0] - path[i - 1][0]) + Math.abs(path[i][1] - path[i - 1][1]);
        if (path[i][1] === path[i - 1][1] && l > best) {
          best = l;
          at = acc + l / 2;
        }
        acc += l;
      }
      lx = labelPos(path, at);
    }
    const pts = rt.pts.filter((p, i) => i === 0 || p[0] !== rt.pts[i - 1][0] || p[1] !== rt.pts[i - 1][1]);
    e.cell.setEdgeGeometry(sh(pts), lx);
    const cellS = e.decoS ? page.byId.get(e.decoS) : null;
    const cellT = e.decoT ? page.byId.get(e.decoT) : null;
    const sRel = cellS ? [0.5, cellS.rect.y >= 0.99 ? 1 : 0] : relOf(e.s, rt.s);
    const tRel = cellT ? [0.5, cellT.rect.y >= 0.99 ? 1 : 0] : relOf(e.t, rt.t);
    setStyle(e.cell, sRel[0], sRel[1], tRel[0], tRel[1]);
  }
  return {
    layout: 'c2',
    boundary,
    nodes: inner.length + roles.length + exts.length,
    edges: edges.length,
    directEdges: directCount,
    tiers: { ui: ui.length, service: svc.length, db: db.length },
    grid: { columns: K, rows: R },
    sides: { left: [...G.pos.values()].filter((p) => p.side === 'L').length, right: [...G.pos.values()].filter((p) => p.side === 'R').length, bottom: [...G.pos.values()].filter((p) => p.side === 'B').length, top: roles.length },
    colorGroups: [...groups.entries()].map(([k, ids]) => ({ color: k, count: ids.length, side: groupSide(ids) })),
    skippedEdges: skipped,
  };
}
