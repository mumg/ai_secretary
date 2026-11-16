/**
 * Раскладка C1 (системный контекст) по правилу композиции:
 *   - пользователи/роли — вверху, по центру над системой в фокусе;
 *   - система в фокусе (граница продукта с системой) — в центре;
 *   - внешние системы — в колонке слева;
 *   - системы МТС (externalMTSSystem, красные) — в колонке справа;
 *   - боковые колонки центрированы по вертикали относительно системы в фокусе, коридоры равной ширины.
 *
 * Связи боковых колонок прокладывает движок «колонки с коридорами» (включая подход к портам интерфейсов).
 * Связи ролей идут вниз до своей шины над раскладкой и входят в верх системы в фокусе вне портов.
 */
import { layoutColumns, COLUMN_DEFAULTS, collectParticipants, labelPos, pathLen } from './columns.js';

export const C1_DEFAULTS = {
  ...COLUMN_DEFAULTS,
  center: null, // id системы в фокусе (или границы продукта); по умолчанию — определяется по типу/степени
  personGap: 70, // зазор под ролями (место для подписей связей)
  personHGap: 60, // зазор между ролями по горизонтали
  busPad: 24,
  mtsColors: ['#e51400', '#b5431e', '#c0392b', '#d32f2f'], // заливки систем МТС (если нет c4Type)
  equalGaps: true,
  arrangePorts: true, // переставлять значки портов по верхней границе системы: слева / роли / справа
  portMargin: 0.06,
};

const low = (v) => String(v || '').toLowerCase();

export function classifyC1(cell, o = C1_DEFAULTS) {
  const forced = low(cell.meta('c1Side'));
  if (['top', 'left', 'right', 'center'].includes(forced)) return forced;
  const t = low(cell.meta('c4Type'));
  const type = low(cell.meta('type'));
  const shape = low(cell.style.get('shape'));
  if (t === 'person' || t === 'role' || type === 'role' || type === 'person' || shape.includes('person')) return 'top';
  if (t.includes('mts')) return 'right';
  if (t.startsWith('external') || type === 'external') return 'left';
  const fill = low(cell.style.get('fillColor'));
  if (o.mtsColors.map(low).includes(fill) || isRed(fill)) return 'right';
  return 'center';
}

function isRed(hex) {
  const m = /^#?([0-9a-f]{6})$/.exec(hex);
  if (!m) return false;
  const n = parseInt(m[1], 16);
  const r = n >> 16;
  const g = (n >> 8) & 255;
  const b = n & 255;
  return r > 170 && g < 110 && b < 90;
}

export function layoutC1(page, options = {}) {
  const o = { ...C1_DEFAULTS, ...options };
  const P0 = collectParticipants(page, { ...o, exclude: null });
  const unit = (n) => P0.groupOf.get(n) || n;
  const units = [...new Set(P0.nodes.map(unit))];
  const side = new Map(units.map((u) => [u, classifyC1(page.byId.get(u), o)]));
  // система в фокусе
  let center = o.center && side.has(o.center) ? o.center : o.center && P0.groupOf.has(o.center) ? P0.groupOf.get(o.center) : null;
  if (!center) {
    const cands = units.filter((u) => side.get(u) === 'center');
    const deg = new Map(units.map((u) => [u, 0]));
    for (const e of P0.edges) {
      deg.set(unit(e.s), (deg.get(unit(e.s)) || 0) + 1);
      deg.set(unit(e.t), (deg.get(unit(e.t)) || 0) + 1);
    }
    const pool = cands.length ? cands : units.filter((u) => side.get(u) !== 'top');
    center = pool.sort((a, b) => deg.get(b) - deg.get(a))[0];
  }
  side.set(center, 'center');
  const persons = units.filter((u) => side.get(u) === 'top');
  const left = units.filter((u) => side.get(u) === 'left');
  const right = units.filter((u) => side.get(u) === 'right');
  const mid = units.filter((u) => side.get(u) === 'center');

  // связи ролей с системой в фокусе
  const personSet = new Set(persons);
  const centerNodes = new Set(P0.groups.has(center) ? P0.groups.get(center) : [center]);
  const owner = (id) => {
    let c = page.byId.get(id);
    while (c && !personSet.has(c.id) && !centerNodes.has(c.id) && c.id !== center) c = page.byId.get(c.parentId);
    return c ? c.id : null;
  };
  const personEdges = [];
  const skipped = [];
  for (const e of page.cells) {
    if (!e.isEdge || !e.source || !e.target) continue;
    const s = owner(e.source);
    const t = owner(e.target);
    const sp = personSet.has(s);
    const tp = personSet.has(t);
    if (!sp && !tp) continue;
    if (sp && tp) {
      skipped.push({ id: e.id, reason: 'связь между ролями' });
      continue;
    }
    const other = sp ? t : s;
    if (!other || (!centerNodes.has(other) && other !== center)) {
      skipped.push({ id: e.id, reason: 'роль связана не с системой в фокусе' });
      continue;
    }
    personEdges.push({ cell: e, person: sp ? s : t, terminal: sp ? e.target : e.source, personIsSource: sp });
  }
  const personH = Math.max(0, ...persons.map((id) => page.byId.get(id).rect.height));
  const busH = personEdges.length ? o.busPad + personEdges.length * o.lane : 0;
  const reserveTop = persons.length ? personH + o.personGap + busH : 0;

  // --- порты на верхней границе системы: слева — порты связей из левой колонки, в середине — входы ролей,
  //     справа — порты связей из правой колонки (МТС), затем порты без связей. Порядок внутри группы — исходный.
  //     Меняется только положение значка порта (relative x); id порта и цели связей сохраняются.
  const roleSlots = new Map(); // узел системы -> доли x для входов ролей
  const movedPorts = [];
  if (o.arrangePorts) {
    for (const m of centerNodes) {
      const mc = page.byId.get(m);
      if (!mc || !mc.isVertex) continue;
      const ports = page.children(m).filter((k) => k.isVertex && k.isRelative && k.rect.y < 0.01);
      const roleDirect = personEdges.filter((pe) => pe.terminal === m).length;
      if (!ports.length) continue;
      const groupOfPort = new Map();
      for (const pt of ports) {
        const sides = new Set();
        for (const e of P0.edges) {
          if (e.decoT === pt.id) sides.add(side.get(unit(e.s)));
          if (e.decoS === pt.id) sides.add(side.get(unit(e.t)));
        }
        if (personEdges.some((pe) => pe.terminal === pt.id)) sides.add('top');
        groupOfPort.set(pt.id, sides.has('top') ? 'T' : sides.has('left') && !sides.has('right') ? 'L' : sides.has('right') ? 'R' : sides.has('left') ? 'L' : 'N');
      }
      const byX = (a, b) => a.rect.x - b.rect.x;
      const L = ports.filter((pt) => groupOfPort.get(pt.id) === 'L').sort(byX);
      const T = ports.filter((pt) => groupOfPort.get(pt.id) === 'T').sort(byX);
      const R = ports.filter((pt) => groupOfPort.get(pt.id) === 'R').sort(byX);
      const N = ports.filter((pt) => groupOfPort.get(pt.id) === 'N').sort(byX);
      const slots = [...L.map((x) => ['port', x]), ...T.map((x) => ['port', x]), ...Array.from({ length: roleDirect }, () => ['role']), ...R.map((x) => ['port', x]), ...N.map((x) => ['port', x])];
      const w = mc.rect.width;
      const fr = [];
      slots.forEach(([kind, pt], i) => {
        const f = o.portMargin + ((1 - 2 * o.portMargin) * (i + 0.5)) / slots.length;
        if (kind === 'role') {
          fr.push(f);
          return;
        }
        const rr = pt.rect;
        const nx = Math.round((f - (pt.offset.x + rr.width / 2) / w) * 1000) / 1000;
        if (Math.abs(nx - rr.x) > 0.0005) movedPorts.push(pt.id);
        pt.ensureGeometry().setAttr('x', String(nx));
      });
      roleSlots.set(m, fr);
    }
  }

  // порядок в боковых колонках: узлы, связанные с портами на верхней границе системы, — наверх,
  // по положению порта слева направо; остальные — в порядке документа
  const orderHint = new Map();
  const docIdx = new Map(page.cells.map((c, i) => [c.id, i]));
  for (const colIds of [left, right]) {
    const key = new Map();
    for (const u of colIds) {
      let best = Infinity;
      for (const e of P0.edges) {
        const other = unit(e.s) === u ? e.decoT : unit(e.t) === u ? e.decoS : null;
        if (!other) continue;
        const d = page.byId.get(other);
        if (d.isRelative && d.rect.y < 0.01) best = Math.min(best, d.rect.x);
      }
      key.set(u, best);
    }
    const sorted = [...colIds].sort((a, b) => {
      const ka = key.get(a);
      const kb = key.get(b);
      if (ka !== kb) return ka === Infinity ? 1 : kb === Infinity ? -1 : ka - kb;
      return docIdx.get(a) - docIdx.get(b);
    });
    sorted.forEach((u, i) => orderHint.set(u, i));
  }
  const columns = [left, mid, right].filter((c) => c.length);
  const r = layoutColumns(page, { ...o, columns, exclude: personSet, reserveTop, align: 'center', orderHint });
  if (!persons.length) return { ...r, layout: 'c1', persons: 0, left: left.length, right: right.length, center };

  // --- роли: строка над системой в фокусе
  const cRect = page.absRect(center);
  const cx = cRect.x + cRect.width / 2;
  const docIndex = new Map(page.cells.map((c, i) => [c.id, i]));
  persons.sort((a, b) => page.absRect(a).x - page.absRect(b).x || docIndex.get(a) - docIndex.get(b));
  const widths = persons.map((id) => page.byId.get(id).rect.width);
  const rowW = widths.reduce((a, b) => a + b, 0) + (persons.length - 1) * o.personHGap;
  const busTop = r.bounds.top - o.busPad / 2 - (personEdges.length - 1) * o.lane; // верхний уровень шины
  const personY = busTop - o.personGap - personH;
  let px = cx - rowW / 2;
  const pRect = new Map();
  persons.forEach((id, i) => {
    const rr = page.byId.get(id).rect;
    const y = personY + (personH - rr.height);
    page.byId.get(id).setRect({ x: px, y, width: rr.width, height: rr.height });
    pRect.set(id, { x: px, y, w: rr.width, h: rr.height });
    px += widths[i] + o.personHGap;
  });

  // --- точки входа в верх системы: вне занятых портами участков
  const groupByTerminal = new Map();
  for (const pe of personEdges) {
    const term = page.byId.get(pe.terminal);
    if (!groupByTerminal.has(term.id)) groupByTerminal.set(term.id, []);
    groupByTerminal.get(term.id).push(pe);
  }
  for (const [termId, list] of groupByTerminal) {
    const term = page.byId.get(termId);
    const tr = page.absRect(termId);
    if (term.isRelative) {
      list.forEach((pe) => {
        pe.entry = { x: tr.x + tr.width / 2, y: tr.y, fx: 0.5 };
      });
      continue;
    }
    list.sort((a, b) => pRect.get(a.person).x - pRect.get(b.person).x);
    const pre = roleSlots.get(termId);
    if (pre && pre.length === list.length) {
      list.forEach((pe, i) => {
        pe.entry = { x: tr.x + tr.width * pre[i], y: tr.y, fx: pre[i] };
      });
      continue;
    }
    // занятые портами доли ширины верхней границы
    const busy = page
      .children(termId)
      .filter((k) => k.isVertex && k.isRelative && k.rect.y < 0.01)
      .map((k) => k.rect.x);
    let lo = 0.08;
    let hi = 0.92;
    if (busy.length) {
      const bMin = Math.min(...busy) - 0.06;
      const bMax = Math.max(...busy) + 0.06;
      if (bMin - lo >= hi - bMax) hi = Math.max(lo + 0.05, bMin);
      else lo = Math.min(hi - 0.05, bMax);
    }
    list.sort((a, b) => pRect.get(a.person).x - pRect.get(b.person).x);
    list.forEach((pe, i) => {
      const fx = lo + ((hi - lo) * (i + 1)) / (list.length + 1);
      pe.entry = { x: tr.x + tr.width * fx, y: tr.y, fx };
    });
  }

  // --- уровни шины: порядок с минимумом пересечений (перебор для небольшого числа ролей)
  {
    const geo = personEdges.map((pe) => {
      const pr = pRect.get(pe.person);
      return { pe, px: pr.x + pr.w / 2, top: pr.y + pr.h, ex: pe.entry.x, ey: pe.entry.y };
    });
    const crossings = (ord) => {
      let n = 0;
      const lv = new Map(ord.map((g, i) => [g, busTop + i * o.lane]));
      for (const a of ord) {
        const ya = lv.get(a);
        const lo = Math.min(a.px, a.ex);
        const hi = Math.max(a.px, a.ex);
        for (const b of ord) {
          if (a === b) continue;
          const yb = lv.get(b);
          if (b.px > lo && b.px < hi && ya > b.top && ya < yb) n++; // через верхнюю вертикаль b
          if (b.ex > lo && b.ex < hi && ya > yb && ya < b.ey) n++; // через нижнюю вертикаль b
        }
      }
      return n;
    };
    let best = geo.slice().sort((a, b) => Math.abs(b.px - b.ex) - Math.abs(a.px - a.ex));
    let bestN = crossings(best);
    const permute = (arr, k, cb) => {
      if (k === arr.length) return cb(arr);
      for (let i = k; i < arr.length; i++) {
        [arr[k], arr[i]] = [arr[i], arr[k]];
        permute(arr, k + 1, cb);
        [arr[k], arr[i]] = [arr[i], arr[k]];
      }
    };
    if (geo.length <= 7 && bestN > 0) {
      permute(geo.slice(), 0, (arr) => {
        const n = crossings(arr);
        if (n < bestN) {
          bestN = n;
          best = arr.slice();
        }
      });
    }
    personEdges.length = 0;
    best.forEach((g) => personEdges.push(g.pe));
  }
  personEdges.forEach((pe, i) => {
    const pr = pRect.get(pe.person);
    const pxc = pr.x + pr.w / 2;
    const yb = busTop + i * o.lane;
    const pts = [
      [pxc, yb],
      [pe.entry.x, yb],
    ];
    const pPoint = [pxc, pr.y + pr.h];
    const tPoint = [pe.entry.x, pe.entry.y];
    const path = pe.personIsSource ? [pPoint, ...pts, tPoint] : [tPoint, ...pts.slice().reverse(), pPoint];
    const firstDrop = Math.abs(yb - (pr.y + pr.h));
    const lx = pe.personIsSource ? labelPos(path, firstDrop / 2) : labelPos(path, pathLen(path) - firstDrop / 2);
    pe.cell.setEdgeGeometry(pe.personIsSource ? pts : pts.slice().reverse(), lx);
    const st = pe.cell.style;
    if (o.edgeStyle === 'none') st.delete('edgeStyle');
    const personEnd = pe.personIsSource ? 'exit' : 'entry';
    const termEnd = pe.personIsSource ? 'entry' : 'exit';
    st.set(personEnd + 'X', '0.5');
    st.set(personEnd + 'Y', '1');
    st.set(termEnd + 'X', String(Math.round(pe.entry.fx * 1000) / 1000));
    st.set(termEnd + 'Y', '0');
    for (const k of ['exitDx', 'exitDy', 'entryDx', 'entryDy']) st.set(k, '0');
    pe.cell.style = st;
  });
  return {
    ...r,
    layout: 'c1',
    center,
    persons: persons.length,
    left: left.length,
    right: right.length,
    personEdges: personEdges.length,
    movedPorts,
    skippedEdges: [...(r.skippedEdges || []).filter((x) => !personEdges.some((pe) => pe.cell.id === x.id)), ...skipped]
  };
}
