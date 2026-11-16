/**
 * Раскладка «колонки с коридорами».
 *
 * Идея: узлы стоят в вертикальных колонках; между колонками — коридор. В коридоре у каждой связи
 * своя вертикальная полоса (lane), за полосами — зона подписей. Связь выходит из боковой стороны
 * узла горизонтально, идёт по своей полосе вертикально и входит в получателя горизонтально,
 * поэтому линия никогда не пересекает фигуры. Связи через несколько колонок поднимаются
 * в верхний канал над всеми узлами и опускаются в коридоре перед получателем.
 *
 * Точки подключения (порты) на стороне узла распределяются равномерно и сортируются по положению
 * второго конца связи, что уменьшает пересечения; высота узла увеличивается под число портов.
 */
import { parseStyle } from '../drawio.js';
import { decodeEntities } from '../xml.js';
import { assignTracks } from './tracks.js';

export const COLUMN_DEFAULTS = {
  x0: 0, // левый верхний угол раскладки
  y0: 0,
  vgap: 40, // вертикальный зазор между узлами колонки
  lane: 14, // шаг полос в коридоре
  lanePad: 20, // отступ первой полосы от правого края колонки
  minGap: 60, // ширина коридора без связей
  charWidth: 6.2, // оценка ширины символа подписи (fontSize 10)
  minLabelZone: 80,
  maxLabelZone: 360,
  port: 24, // минимальный шаг портов на стороне узла
  portPad: 15,
  growHeight: true, // увеличивать высоту узла под порты
  align: 'center', // вертикальное выравнивание колонок: top | center
  centerInColumn: true, // центрировать узлы по ширине колонки
  groups: true, // контейнеры верхнего уровня (container=1) становятся границами колонки
  groupPad: 30,
  groupLabel: 30, // полоса под подписью границы
  channelPad: 30, // отступ верхнего канала от узлов
  sweeps: 4, // проходы барицентрической сортировки
  columns: null, // явное разбиение: [[id, ...], [id, ...]]
  includeText: false, // включать фигуры text;… (заголовки, легенды)
  edgeStyle: 'none', // 'none' — удалить edgeStyle у переложенных связей; 'keep' — оставить
  labelPosition: true, // вычислять положение подписи на ребре
  geometricGroups: true, // контейнер без детей, геометрически охватывающий узлы, — тоже граница колонки
  avoidFixed: 'below', // не перекрывать неучаствующие фигуры (заголовки, легенды): below | right | none
  fixedGap: 40,
  decoPad: 20, // зазор между узлом и первым уровнем подхода к порту
  lineHeight: 13, // высота строки подписи связи (для шага уровней подхода к портам)
  exclude: null, // Set id, которые раскладывает вызывающий алгоритм (например, роли в C1)
  reserveTop: 0, // резерв высоты над раскладкой (полоса ролей в C1)
  equalGaps: false, // одинаковая ширина всех коридоров (симметрия)
  orderHint: null, // Map id -> число: порядок узлов внутри колонки (как layoutOrder)
};

const num = (v) => (v === undefined || v === null || v === '' || Number.isNaN(Number(v)) ? undefined : Number(v));
const truthy = (v) => v !== undefined && v !== null && v !== '0' && v !== 'false' && v !== false;

export function plainLabel(html) {
  const t = decodeEntities(
    String(html || '')
      .replace(/<br\s*\/?>/gi, '\n')
      .replace(/<\/(div|p)>/gi, '\n')
      .replace(/<[^>]+>/g, ''),
  );
  return t
    .split('\n')
    .map((s) => s.trim())
    .filter(Boolean);
}

/** Выбор участников раскладки на странице */
export function collectParticipants(page, o) {
  const layers = page.layerIds;
  const ignored = (c) => truthy(c.meta('layoutIgnore')) || (!o.includeText && c.style.has('text')) || (o.exclude && o.exclude.has(c.id));
  // декорация — вершина с относительной геометрией (порт, значок на границе); движется вместе с родителем
  const isDeco = (c) => c.isVertex && c.isRelative;
  const realKids = (id) => page.children(id).filter((k) => k.isVertex && !isDeco(k) && !ignored(k));
  const top = page.cells.filter((c) => c.isVertex && layers.has(c.parentId) && !ignored(c));
  const nodes = [];
  const groupOf = new Map(); // nodeId -> groupId
  const groups = new Map(); // groupId -> [memberIds]
  const virtualGroups = new Set(); // группы по геометрическому вложению (без parent)
  const isContainerStyle = (st) => st.get('container') === '1' || st.has('swimlane') || st.get('group') !== undefined;
  // «визуальные» границы: контейнер без детей, внутри которого геометрически лежат другие узлы
  const geo = new Map(top.map((c) => [c.id, page.absRect(c.id)]));
  const inside = (a, b) => a.x >= b.x && a.y >= b.y && a.x + a.width <= b.x + b.width && a.y + a.height <= b.y + b.height;
  const claimed = new Set();
  if (o.groups && o.geometricGroups) {
    const boxes = top
      .filter((c) => isContainerStyle(c.style) && !realKids(c.id).length)
      .sort((a, b) => geo.get(a.id).width * geo.get(a.id).height - geo.get(b.id).width * geo.get(b.id).height);
    for (const b of boxes) {
      const members = top.filter((c) => c.id !== b.id && !claimed.has(c.id) && !isContainerStyle(c.style) && inside(geo.get(c.id), geo.get(b.id)));
      if (!members.length) continue;
      groups.set(b.id, members.map((m) => m.id));
      virtualGroups.add(b.id);
      members.forEach((m) => {
        claimed.add(m.id);
        groupOf.set(m.id, b.id);
      });
      claimed.add(b.id);
    }
  }
  for (const c of top) {
    if (claimed.has(c.id)) {
      if (groupOf.has(c.id)) nodes.push(c.id);
      continue;
    }
    const st = c.style;
    const kids = realKids(c.id);
    const isContainer = isContainerStyle(st);
    const simpleKids = kids.every((k) => realKids(k.id).length === 0);
    if (o.groups && isContainer && kids.length && simpleKids) {
      groups.set(c.id, kids.map((k) => k.id));
      for (const k of kids) {
        nodes.push(k.id);
        groupOf.set(k.id, c.id);
      }
    } else {
      nodes.push(c.id);
    }
  }
  // неучаствующие вершины верхнего уровня (заголовки, легенды, layoutIgnore) — препятствия
  const fixed = page.cells
    .filter((c) => c.isVertex && layers.has(c.parentId) && !nodes.includes(c.id) && !groups.has(c.id) && !(o.exclude && o.exclude.has(c.id)))
    .map((c) => page.absRect(c.id));
  const nodeSet = new Set(nodes);
  // узел-владелец конца связи: сам узел или ближайший предок для декорации (порта)
  const anchor = (id) => {
    let c = page.byId.get(id);
    if (o.anchorAncestors) {
      // любой предок, участвующий в раскладке (для «кольца»: связь к элементу внутри блока)
      while (c && !nodeSet.has(c.id)) c = page.byId.get(c.parentId);
      return c ? c.id : null;
    }
    while (c && isDeco(c)) c = page.byId.get(c.parentId);
    // конец связи — узел или сама граница группы (связь от границы системы/продукта)
    return c && (nodeSet.has(c.id) || groups.has(c.id)) ? c.id : null;
  };
  const edges = [];
  const skipped = [];
  for (const e of page.cells) {
    if (!e.isEdge) continue;
    if (truthy(e.meta('layoutIgnore'))) {
      skipped.push({ id: e.id, reason: 'layoutIgnore' });
      continue;
    }
    const s = e.source;
    const t = e.target;
    if (!s || !t) {
      skipped.push({ id: e.id, reason: 'нет source/target' });
      continue;
    }
    const as = anchor(s);
    const at = anchor(t);
    if (!as || !at) {
      skipped.push({ id: e.id, reason: 'конец связи не участвует в раскладке' });
      continue;
    }
    if (as === at) {
      skipped.push({ id: e.id, reason: 'петля' });
      continue;
    }
    if ((groups.has(as) && groupOf.get(at) === as) || (groups.has(at) && groupOf.get(as) === at)) {
      skipped.push({ id: e.id, reason: 'связь границы со своим элементом' });
      continue;
    }
    edges.push({ id: e.id, s: as, t: at, decoS: as !== s ? s : null, decoT: at !== t ? t : null, cell: e });
  }
  return { nodes, nodeSet, groupOf, groups, virtualGroups, fixed, edges, skipped };
}

/** Назначение колонок: явные атрибуты → longest path по графу с разрывом циклов */
export function assignColumns(page, P, o) {
  const col = new Map();
  if (o.columns) {
    o.columns.forEach((ids, i) =>
      ids.forEach((id) => {
        if (P.groups.has(id)) P.groups.get(id).forEach((m) => col.set(m, i));
        else col.set(id, i);
      }),
    );
    for (const n of P.nodes) if (!col.has(n)) col.set(n, 0);
    // члены группы — в колонку группы
    for (const [g, mem] of P.groups) {
      const c = Math.max(...mem.map((m) => col.get(m)));
      mem.forEach((m) => col.set(m, c));
    }
    return normalize(col);
  }
  const unit = (n) => P.groupOf.get(n) || n;
  const units = [...new Set(P.nodes.map(unit))];
  const succ = new Map(units.map((u) => [u, new Set()]));
  for (const e of P.edges) {
    const a = unit(e.s);
    const b = unit(e.t);
    if (a !== b) succ.get(a).add(b);
  }
  // разрыв циклов: обратные рёбра DFS игнорируются
  const state = new Map();
  const dag = new Map(units.map((u) => [u, new Set()]));
  const visit = (u) => {
    state.set(u, 1);
    for (const v of succ.get(u)) {
      if (state.get(v) === 1) continue; // обратное ребро
      dag.get(u).add(v);
      if (!state.get(v)) visit(v);
    }
    state.set(u, 2);
  };
  for (const u of units) if (!state.get(u)) visit(u);
  // longest path (Kahn)
  const indeg = new Map(units.map((u) => [u, 0]));
  for (const [, vs] of dag) for (const v of vs) indeg.set(v, indeg.get(v) + 1);
  const layer = new Map(units.map((u) => [u, 0]));
  const queue = units.filter((u) => indeg.get(u) === 0);
  while (queue.length) {
    const u = queue.shift();
    for (const v of dag.get(u)) {
      layer.set(v, Math.max(layer.get(v), layer.get(u) + 1));
      indeg.set(v, indeg.get(v) - 1);
      if (indeg.get(v) === 0) queue.push(v);
    }
  }
  // «стоки» подтягиваются вправо к ближайшему потребителю не нужно; источники — вплотную к потребителям
  for (const u of units) {
    const outs = [...dag.get(u)];
    if (outs.length && [...dag].every(([, vs]) => !vs.has(u))) {
      layer.set(u, Math.min(...outs.map((v) => layer.get(v))) - 1);
    }
  }
  // явные колонки
  for (const u of units) {
    const ids = P.groups.has(u) ? [u, ...P.groups.get(u)] : [u];
    for (const id of ids) {
      const v = num(page.byId.get(id).meta('layoutColumn'));
      if (v !== undefined) layer.set(u, v);
    }
  }
  for (const n of P.nodes) col.set(n, layer.get(unit(n)));
  return normalize(col);
}

function normalize(col) {
  const vals = [...new Set(col.values())].sort((a, b) => a - b);
  const idx = new Map(vals.map((v, i) => [v, i]));
  for (const [k, v] of col) col.set(k, idx.get(v));
  return col;
}

/** Порядок внутри колонок: явный layoutOrder → барицентр соседей */
export function orderColumns(page, P, col, o) {
  const unit = (n) => P.groupOf.get(n) || n;
  const ncol = Math.max(-1, ...col.values()) + 1;
  const docIndex = new Map(page.cells.map((c, i) => [c.id, i]));
  const unitsByCol = Array.from({ length: ncol }, () => []);
  const seen = new Set();
  for (const n of P.nodes) {
    const u = unit(n);
    if (seen.has(u)) continue;
    seen.add(u);
    unitsByCol[col.get(n)].push(u);
  }
  const explicit = (u) => num(page.byId.get(u).meta('layoutOrder')) ?? (o.orderHint ? o.orderHint.get(u) : undefined);
  const nb = new Map();
  const addNb = (a, b) => {
    if (!nb.has(a)) nb.set(a, []);
    nb.get(a).push(b);
  };
  for (const e of P.edges) {
    addNb(unit(e.s), unit(e.t));
    addNb(unit(e.t), unit(e.s));
  }
  const pos = new Map();
  const refresh = () => unitsByCol.forEach((us) => us.forEach((u, i) => pos.set(u, (i + 0.5) / us.length)));
  for (const us of unitsByCol) us.sort((a, b) => (explicit(a) ?? 1e9) - (explicit(b) ?? 1e9) || docIndex.get(a) - docIndex.get(b));
  refresh();
  const unitCol = new Map();
  unitsByCol.forEach((us, c) => us.forEach((u) => unitCol.set(u, c)));
  const sweep = (c, ref) => {
    const us = unitsByCol[c];
    const key = new Map();
    us.forEach((u) => {
      const ex = explicit(u);
      if (ex !== undefined) {
        key.set(u, -1e6 + ex);
        return;
      }
      const ns = (nb.get(u) || []).filter((v) => ref.includes(unitCol.get(v)));
      key.set(u, ns.length ? ns.reduce((s, v) => s + pos.get(v), 0) / ns.length : pos.get(u));
    });
    us.sort((a, b) => key.get(a) - key.get(b));
  };
  for (let it = 0; it < o.sweeps; it++) {
    for (let c = 1; c < ncol; c++) {
      sweep(c, [c - 1]);
      refresh();
    }
    for (let c = ncol - 2; c >= 0; c--) {
      sweep(c, [c + 1]);
      refresh();
    }
  }
  // члены групп: по барицентру соседей (во всех колонках)
  const nodePosKey = (n) => {
    const ns = P.edges.filter((e) => e.s === n || e.t === n).map((e) => (e.s === n ? e.t : e.s));
    return ns.length ? ns.reduce((s, v) => s + (pos.get(unit(v)) ?? 0.5), 0) / ns.length : 0.5;
  };
  const result = unitsByCol.map((us) =>
    us.map((u) => {
      if (!P.groups.has(u)) return { unit: u, members: [u] };
      const mem = P.groups.get(u).filter((m) => P.nodeSet.has(m));
      mem.sort((a, b) => (explicit(a) ?? 1e9) - (explicit(b) ?? 1e9) || nodePosKey(a) - nodePosKey(b) || docIndex.get(a) - docIndex.get(b));
      return { unit: u, members: mem, group: true };
    }),
  );
  return result;
}

/** Основная функция раскладки страницы */
export function layoutColumns(page, options = {}) {
  const o = { ...COLUMN_DEFAULTS, ...options };
  const P = collectParticipants(page, o);
  if (!P.nodes.length) return { nodes: 0, edges: 0, columns: 0, skippedEdges: P.skipped };
  const col = assignColumns(page, P, o);
  for (const [g, mem] of P.groups) if (mem.length && col.has(mem[0])) col.set(g, col.get(mem[0]));
  const order = orderColumns(page, P, col, o);
  const ncol = order.length;

  // --- классификация связей и потребность в полосах
  const plan = [];
  const gapLanes = Array.from({ length: ncol }, () => []);
  // декорации (порты) поддерживаются, если их родитель — сам узел; подход сверху или снизу
  const decoInfo = (decoId, anchorId) => {
    if (!decoId) return null;
    const d = page.byId.get(decoId);
    if (d.parentId !== anchorId) return null;
    const r = d.rect;
    return { id: decoId, rx: r.x, ry: r.y, w: r.width, h: r.height, off: d.offset, edge: r.y >= 0.99 ? 'bottom' : 'top' };
  };
  for (const e of P.edges) {
    const cs = col.get(e.s);
    const cd = col.get(e.t);
    let kind;
    if (cs === cd) kind = 'same';
    else if (cd === cs + 1) kind = 'fwd';
    else if (cs === cd + 1) kind = 'back';
    else kind = cd > cs ? 'longFwd' : 'longBack';
    const p = { ...e, cs, cd, kind, dS: decoInfo(e.decoS, e.s), dT: decoInfo(e.decoT, e.t) };
    if (kind === 'same') p.gaps = [cs];
    else if (kind === 'fwd') p.gaps = [cs];
    else if (kind === 'back') p.gaps = [cd];
    else if (kind === 'longFwd') p.gaps = [cs, cd - 1];
    else p.gaps = [cs - 1, cd];
    p.sideS = kind === 'back' || kind === 'longBack' ? 'L' : 'R';
    p.sideT = kind === 'fwd' || kind === 'longFwd' ? 'L' : 'R';
    p.text = plainLabel(e.cell.resolvedLabel);
    p.labelGap = kind === 'fwd' ? cs : kind === 'back' ? cd : kind === 'longFwd' ? cd - 1 : kind === 'longBack' ? cs - 1 : null;
    plan.push(p);
  }
  for (const p of plan) for (const g of p.gaps) gapLanes[g].push(p);
  const longEdges = plan.filter((p) => p.kind === 'longFwd' || p.kind === 'longBack');

  // --- размеры узлов и резерв над/под узлом для подходов к портам
  const side = new Map(); // ключ «узел:сторона» -> число портов
  const inc = (id, sd) => side.set(id + ':' + sd, (side.get(id + ':' + sd) || 0) + 1);
  const decoEnds = new Map(); // узел -> [{p, role, d}]
  const addDeco = (a, p, role, d) => {
    if (!decoEnds.has(a)) decoEnds.set(a, []);
    decoEnds.get(a).push({ p, role, d });
  };
  for (const p of plan) {
    if (p.dS) addDeco(p.s, p, 'S', p.dS);
    else inc(p.s, p.sideS);
    if (p.dT) addDeco(p.t, p, 'T', p.dT);
    else inc(p.t, p.sideT);
  }
  // шаг уровней подхода к порту: не меньше высоты подписи связи (число строк × lineHeight)
  const decoStep = new Map();
  for (const [a, list] of decoEnds) {
    const lines = Math.max(1, ...list.map((x) => x.p.text.length));
    decoStep.set(a, Math.max(o.lane, lines * o.lineHeight + 6));
  }
  const reserve = (n, where) => {
    const k = (decoEnds.get(n) || []).filter((x) => x.d.edge === where).length;
    return k ? o.decoPad + k * decoStep.get(n) : 0;
  };
  const size = new Map();
  for (const n of P.nodes) {
    const r = page.byId.get(n).rect;
    const need = Math.max(side.get(n + ':L') || 0, side.get(n + ':R') || 0) * o.port + 2 * o.portPad;
    size.set(n, { w: r.width, h: o.growHeight ? Math.max(r.height, need) : r.height, top: reserve(n, 'top'), bottom: reserve(n, 'bottom') });
  }

  // --- ширины колонок и коридоров
  const colHasGroup = order.map((us) => us.some((u) => u.group));
  const groupLabelH = new Map();
  for (const us of order) {
    for (const u of us) {
      if (!u.group) continue;
      const cell = page.byId.get(u.unit);
      const lines = plainLabel(cell.resolvedLabel).length;
      const fs = Number(cell.style.get('fontSize') || 12);
      groupLabelH.set(u.unit, Math.max(o.groupLabel, lines * Math.max(fs, 12) * 1.35 + 14));
    }
  }
  const gLabel = (u) => groupLabelH.get(u.unit) ?? o.groupLabel;
  const colW = order.map((us, c) => {
    const w = Math.max(0, ...us.flatMap((u) => u.members.map((m) => size.get(m).w)));
    return w + (colHasGroup[c] ? 2 * o.groupPad : 0);
  });
  const labelZone = Array.from({ length: ncol }, () => 0);
  for (const p of plan) {
    if (p.labelGap === null || !p.text.length) continue;
    const longest = Math.max(...p.text.map((t) => t.length));
    labelZone[p.labelGap] = Math.max(labelZone[p.labelGap], Math.min(o.maxLabelZone, Math.max(o.minLabelZone, longest * o.charWidth + 24)));
  }
  const gapW = gapLanes.map((ls, g) => (ls.length ? o.lanePad + ls.length * o.lane + Math.max(labelZone[g], o.minLabelZone) : o.minGap));
  for (let g = 0; g < gapW.length; g++) gapW[g] = Math.ceil(gapW[g]);
  if (o.equalGaps && ncol > 1) {
    const m = Math.max(...gapW.slice(0, ncol - 1));
    for (let g = 0; g < ncol - 1; g++) gapW[g] = m;
  }
  const colX = [];
  let x = o.x0;
  for (let c = 0; c < ncol; c++) {
    colX.push(x);
    x += colW[c] + gapW[c];
  }

  // --- вертикальная раскладка
  const channelH = longEdges.length ? o.channelPad + longEdges.length * o.lane : 0;
  const full = (m) => size.get(m).top + size.get(m).h + size.get(m).bottom;
  const colHeights = order.map((us) =>
    us.reduce((h, u) => {
      const inner = u.members.reduce((acc, m) => acc + full(m), 0) + (u.members.length - 1) * o.vgap;
      return h + (u.group ? inner + o.groupPad + gLabel(u) : inner) + o.vgap;
    }, -o.vgap),
  );
  const maxH = Math.max(...colHeights);
  const abs = new Map(); // id -> {x,y,w,h}
  const groupRect = new Map();
  order.forEach((us, c) => {
    let y = o.y0 + o.reserveTop + channelH + (o.align === 'center' ? (maxH - colHeights[c]) / 2 : 0);
    for (const u of us) {
      if (u.group) {
        const y0 = y;
        y += o.groupPad;
        for (const m of u.members) {
          const sz = size.get(m);
          const mx = colX[c] + o.groupPad + (o.centerInColumn ? (colW[c] - 2 * o.groupPad - sz.w) / 2 : 0);
          y += sz.top;
          abs.set(m, { x: mx, y, w: sz.w, h: sz.h });
          y += sz.h + sz.bottom + o.vgap;
        }
        y = y - o.vgap + gLabel(u);
        groupRect.set(u.unit, { x: colX[c], y: y0, w: colW[c], h: y - y0 });
        y += o.vgap;
      } else {
        const m = u.members[0];
        const sz = size.get(m);
        const pad = colHasGroup[c] ? o.groupPad : 0;
        const mx = colX[c] + (o.centerInColumn ? (colW[c] - sz.w) / 2 : pad);
        y += sz.top;
        abs.set(m, { x: mx, y, w: sz.w, h: sz.h });
        y += sz.h + sz.bottom + o.vgap;
      }
    }
  });
  const topY = Math.min(...[...abs.entries()].map(([id, r]) => r.y - size.get(id).top), ...[...groupRect.values()].map((r) => r.y));

  // --- каналы для длинных связей (ближе к узлам — короткие)
  longEdges.sort((a, b) => Math.abs(a.cd - a.cs) - Math.abs(b.cd - b.cs));
  longEdges.forEach((p, k) => {
    p.channelY = topY - o.channelPad - k * o.lane;
  });

  // --- сдвиг раскладки, чтобы не перекрыть неучаствующие фигуры
  if (o.avoidFixed !== 'none' && P.fixed.length) {
    let reservedTop = topY;
    const all = () => [...abs.values(), ...groupRect.values()];
    const bbox = () => {
      const rs = all();
      const chTop = longEdges.length ? Math.min(...longEdges.map((q) => q.channelY)) - o.lane : Infinity;
      return {
        x1: Math.min(...rs.map((r) => r.x)) - o.lanePad,
        y1: Math.min(chTop, reservedTop, ...rs.map((r) => r.y)) - o.reserveTop,
        x2: Math.max(...rs.map((r) => r.x + r.w)) + Math.max(...gapW),
        y2: Math.max(...rs.map((r) => r.y + r.h)),
      };
    };
    const shift = (dx, dy) => {
      for (const r of all()) {
        r.x += dx;
        r.y += dy;
      }
      longEdges.forEach((q) => (q.channelY += dy));
      for (let c = 0; c < colX.length; c++) colX[c] += dx;
      reservedTop += dy;
    };
    for (let it = 0; it < 20; it++) {
      const b = bbox();
      const hit = P.fixed.filter((f) => f.x < b.x2 && f.x + f.width > b.x1 && f.y < b.y2 && f.y + f.height > b.y1);
      if (!hit.length) break;
      if (o.avoidFixed === 'right') shift(Math.max(...hit.map((f) => f.x + f.width)) + o.fixedGap - b.x1, 0);
      else shift(0, Math.max(...hit.map((f) => f.y + f.height)) + o.fixedGap - b.y1);
    }
  }

  const rectOf = (id) => abs.get(id) || groupRect.get(id);
  // --- геометрия портов-декораций и уровни подхода над/под узлом
  const decoAbs = (anchorId, d) => {
    const a = rectOf(anchorId);
    const x0 = a.x + d.rx * a.w + d.off.x;
    const y0 = a.y + d.ry * a.h + d.off.y;
    return { cx: x0 + d.w / 2, top: y0, bottom: y0 + d.h };
  };
  // сторона коридора, через который связь подходит к порту
  const corridorSide = (p, role) => {
    if (role === 'T') return p.kind === 'fwd' || p.kind === 'longFwd' ? 'L' : 'R';
    return p.kind === 'back' || p.kind === 'longBack' ? 'L' : 'R';
  };
  for (const [a, list] of decoEnds) {
    for (const where of ['top', 'bottom']) {
      const ends = list.filter((it) => it.d.edge === where).map((it) => ({ ...it, pos: decoAbs(a, it.d), sideC: corridorSide(it.p, it.role) }));
      // приходящие слева: ближние к левому краю — на нижнем уровне; приходящие справа — наоборот
      // при равном x (несколько связей в один порт) более высокий источник получает более высокий уровень
      const otherY = (it) => {
        const oid = it.role === 'T' ? it.p.s : it.p.t;
        const r = rectOf(oid);
        return r ? r.y + r.h / 2 : 0;
      };
      const left = ends.filter((it) => it.sideC === 'L').sort((u, v) => u.pos.cx - v.pos.cx || otherY(v) - otherY(u));
      const right = ends.filter((it) => it.sideC === 'R').sort((u, v) => v.pos.cx - u.pos.cx || otherY(v) - otherY(u));
      [...left, ...right].forEach((it, i) => {
        const ar = rectOf(a);
        const level =
          where === 'top'
            ? Math.min(ar.y, it.pos.top) - o.decoPad / 2 - i * decoStep.get(a)
            : Math.max(ar.y + ar.h, it.pos.bottom) + o.decoPad / 2 + i * decoStep.get(a);
        const info = { x: it.pos.cx, level, end: where === 'top' ? it.pos.top : it.pos.bottom, where };
        if (it.role === 'S') it.p.decoPathS = info;
        else it.p.decoPathT = info;
      });
    }
  }

  // --- порты на сторонах узлов
  const cy = (id) => rectOf(id).y + rectOf(id).h / 2;
  const portList = new Map();
  const addPort = (id, sd, key, p, role) => {
    const k = id + ':' + sd;
    if (!portList.has(k)) portList.set(k, []);
    portList.get(k).push({ key, p, role });
  };
  for (const p of plan) {
    const otherT = p.decoPathT ? p.decoPathT.level : cy(p.t);
    const otherS = p.decoPathS ? p.decoPathS.level : cy(p.s);
    if (!p.decoPathS) addPort(p.s, p.sideS, p.channelY !== undefined ? p.channelY : otherT, p, 'fs');
    if (!p.decoPathT) addPort(p.t, p.sideT, p.channelY !== undefined ? p.channelY : otherS, p, 'ft');
  }
  for (const [, list] of portList) {
    list.sort((a, b) => a.key - b.key);
    list.forEach((it, i) => {
      it.p[it.role] = (i + 1) / (list.length + 1);
    });
  }
  // [x, y конца, y уровня, с которого начинается/которым заканчивается движение по коридору]
  const startPt = (p) => {
    if (p.decoPathS) return [p.decoPathS.x, p.decoPathS.end, p.decoPathS.level];
    const r = rectOf(p.s);
    const yy = r.y + r.h * p.fs;
    return [p.sideS === 'R' ? r.x + r.w : r.x, yy, yy];
  };
  const endPt = (p) => {
    if (p.decoPathT) return [p.decoPathT.x, p.decoPathT.end, p.decoPathT.level];
    const r = rectOf(p.t);
    const yy = r.y + r.h * p.ft;
    return [p.sideT === 'R' ? r.x + r.w : r.x, yy, yy];
  };

  // --- полосы: вложенный порядок без пересечений и упаковка непересекающихся интервалов
  //
  // Для связи в коридоре известны y её горизонтальных участков: со стороны левой колонки (A)
  // и со стороны правой (B), и вертикальный интервал span = [min, max]. Если связь i стоит ближе к A,
  // чем j, то пересечения возникают, когда горизонталь j со стороны A проходит через вертикаль i,
  // или горизонталь i со стороны B — через вертикаль j. Порядок строится вставкой каждой связи
  // в позицию с минимальной стоимостью; связи с непересекающимися интервалами делят одну полосу
  // («вверх» и «вниз» от порта ложатся в одни и те же полосы).
  const laneX = new Map(); // ключ «связь:коридор» -> x
  const laneCount = gapLanes.map(() => 0);
  const sideYs = (p, g) => {
    const [, , sLevel] = startPt(p);
    const [, , tLevel] = endPt(p);
    const ch = p.channelY;
    switch (p.kind) {
      case 'fwd':
        return { A: [sLevel], B: [tLevel] };
      case 'back':
        return { A: [tLevel], B: [sLevel] };
      case 'same':
        return { A: [sLevel, tLevel], B: [] };
      case 'longFwd':
        return g === p.gaps[0] ? { A: [sLevel], B: [ch] } : { A: [ch], B: [tLevel] };
      default: // longBack
        return g === p.gaps[0] ? { A: [ch], B: [sLevel] } : { A: [tLevel], B: [ch] };
    }
  };
  gapLanes.forEach((ls, g) => {
    const items = ls.map((p) => {
      const ys = sideYs(p, g);
      const all = [...ys.A, ...ys.B];
      return { key: p.id + ':' + g, A: ys.A, B: ys.B, lo: Math.min(...all), hi: Math.max(...all) };
    });
    const { track, count } = assignTracks(items, { near: o.lane / 2, gap: o.lane / 2 });
    laneCount[g] = count;
    for (const [key, lane] of track) laneX.set(key, lane);
  });
  // ширины коридоров по фактическому числу полос; сдвиг колонок
  const newGapW = gapLanes.map((ls, g) => (ls.length ? Math.ceil(o.lanePad + laneCount[g] * o.lane + Math.max(labelZone[g], o.minLabelZone)) : o.minGap));
  if (o.equalGaps && ncol > 1) {
    const m = Math.max(...newGapW.slice(0, ncol - 1));
    for (let g = 0; g < ncol - 1; g++) newGapW[g] = m;
  }
  const dx = [0];
  for (let c = 1; c < ncol; c++) dx.push(dx[c - 1] + (newGapW[c - 1] - gapW[c - 1]));
  for (const [id, r] of abs) r.x += dx[col.get(id)];
  for (const [gid, r] of groupRect) r.x += dx[col.get(P.groups.get(gid)[0])];
  for (let c = 0; c < ncol; c++) colX[c] += dx[c];
  for (let g = 0; g < ncol; g++) gapW[g] = newGapW[g];
  // пересчёт точек подхода к портам (их x зависят от положения узлов)
  for (const p of plan) {
    if (p.decoPathS) p.decoPathS.x += dx[p.cs];
    if (p.decoPathT) p.decoPathT.x += dx[p.cd];
  }
  for (const [k, l] of laneX) {
    const g = Number(k.slice(k.lastIndexOf(':') + 1));
    laneX.set(k, colX[g] + colW[g] + o.lanePad + l * o.lane);
  }

  // --- запись геометрии вершин
  for (const [gid, r] of groupRect) {
    const cell = page.byId.get(gid);
    const off = parentOffset(page, cell);
    cell.setRect({ x: r.x - off.x, y: r.y - off.y, width: r.w, height: r.h });
  }
  for (const [id, r] of abs) {
    const cell = page.byId.get(id);
    const g = P.groupOf.get(id);
    const base = g && !P.virtualGroups.has(g) ? groupRect.get(g) : parentOffset(page, cell);
    cell.setRect({ x: r.x - base.x, y: r.y - base.y, width: r.w, height: r.h });
  }

  // --- запись связей
  for (const p of plan) {
    const [sx, sy, sLevel] = startPt(p);
    const [tx, ty, tLevel] = endPt(p);
    const head = p.decoPathS ? [[sx, sLevel]] : [];
    const tail = p.decoPathT ? [[tx, tLevel]] : [];
    let mid;
    let labelX = 0;
    if (p.kind === 'fwd' || p.kind === 'back' || p.kind === 'same') {
      const lx = laneX.get(p.id + ':' + p.gaps[0]);
      mid = [
        [lx, sLevel],
        [lx, tLevel],
      ];
    } else {
      const l1 = laneX.get(p.id + ':' + p.gaps[0]);
      const l2 = laneX.get(p.id + ':' + p.gaps[1]);
      mid = [
        [l1, sLevel],
        [l1, p.channelY],
        [l2, p.channelY],
        [l2, tLevel],
      ];
    }
    let pts = [...head, ...mid, ...tail];
    const path = [[sx, sy], ...pts, [tx, ty]];
    const L = pathLen(path);
    const lastLane = mid[mid.length - 1][0];
    const firstLane = mid[0][0];
    if (p.kind === 'fwd' || p.kind === 'longFwd') {
      // подпись — на последнем горизонтальном участке, в зоне подписей перед колонкой получателя
      const xl = (lastLane + colX[p.cd]) / 2;
      const distEnd = p.decoPathT ? Math.abs(ty - tLevel) + Math.abs(tx - xl) : Math.abs(tx - xl);
      labelX = labelPos(path, L - distEnd);
    } else if (p.kind === 'back' || p.kind === 'longBack') {
      const xl = (firstLane + colX[p.cs]) / 2;
      const distStart = p.decoPathS ? Math.abs(sy - sLevel) + Math.abs(sx - xl) : Math.abs(sx - xl);
      labelX = labelPos(path, distStart);
    }
    const off = parentOffset(page, p.cell);
    pts = pts.map(([px, py]) => [px - off.x, py - off.y]);
    p.cell.setEdgeGeometry(pts, o.labelPosition ? labelX : 0);
    const st = p.cell.style;
    if (o.edgeStyle === 'none') st.delete('edgeStyle');
    if (p.decoPathS) {
      st.set('exitX', '0.5');
      st.set('exitY', p.decoPathS.where === 'top' ? '0' : '1');
    } else {
      st.set('exitX', p.sideS === 'R' ? '1' : '0');
      st.set('exitY', fmt(p.fs));
    }
    st.set('exitDx', '0');
    st.set('exitDy', '0');
    if (p.decoPathT) {
      st.set('entryX', '0.5');
      st.set('entryY', p.decoPathT.where === 'top' ? '0' : '1');
    } else {
      st.set('entryX', p.sideT === 'R' ? '1' : '0');
      st.set('entryY', fmt(p.ft));
    }
    st.set('entryDx', '0');
    st.set('entryDy', '0');
    p.cell.style = st;
  }
  // границы раскладки (с каналами и уровнями подхода к портам) — для алгоритмов-надстроек
  const ys = [...abs.values()].map((r) => r.y).concat([...groupRect.values()].map((r) => r.y), longEdges.map((q) => q.channelY - o.lane / 2));
  for (const q of plan) {
    if (q.decoPathS) ys.push(q.decoPathS.level - o.lineHeight * 3);
    if (q.decoPathT) ys.push(q.decoPathT.level - o.lineHeight * 3);
  }
  const all = [...abs.values(), ...groupRect.values()];
  const bounds = {
    top: Math.min(...ys),
    left: Math.min(...all.map((r) => r.x)),
    right: Math.max(...all.map((r) => r.x + r.w)),
    bottom: Math.max(...all.map((r) => r.y + r.h)),
  };
  return {
    bounds,
    colX,
    colW,
    nodes: P.nodes.length,
    groups: P.groups.size,
    edges: plan.length,
    portEdges: plan.filter((p) => p.decoPathS || p.decoPathT).length,
    longEdges: longEdges.length,
    columns: ncol,
    skippedEdges: P.skipped,
  };
}

function fmt(v) {
  return String(Math.round(v * 1000) / 1000);
}

/** смещение системы координат ячейки (абсолютные координаты её родителя-вершины) */
export function parentOffset(page, cell) {
  const p = page.byId.get(cell.parentId);
  if (!p || !p.isVertex || page.layerIds.has(p.id)) return { x: 0, y: 0 };
  const r = page.absRect(p.id);
  return { x: r.x, y: r.y };
}

export function pathLen(path) {
  let L = 0;
  for (let i = 1; i < path.length; i++) L += Math.abs(path[i][0] - path[i - 1][0]) + Math.abs(path[i][1] - path[i - 1][1]);
  return L;
}

/** относительное положение подписи draw.io (-1…1) для точки на расстоянии dist от начала пути */
export function labelPos(path, dist) {
  const L = pathLen(path);
  if (L <= 0) return 0;
  const d = Math.max(0, Math.min(L, dist));
  return Math.max(-1, Math.min(1, (2 * d) / L - 1));
}

export { parseStyle };
