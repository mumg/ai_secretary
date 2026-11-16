/**
 * Назначение дорожек (tracks) в канале по правилу «вложенных вееров».
 *
 * Канал — полоса между двумя сторонами A и B (коридор колонок: A — левая колонка, B — правая;
 * горизонтальный коридор между ярусами: A — верхний ярус, B — нижний). Сегмент связи в канале — интервал
 * [lo, hi] вдоль канала и «отводы» на концах: отвод в сторону A (позиции в массиве A) или B (массив B).
 *
 * Дорожка 0 — ближайшая к стороне A. Если сегмент i ближе к A, чем j, пересечения возникают:
 *   - отвод j в сторону A проходит через дорожку i, если его позиция внутри интервала i;
 *   - отвод i в сторону B проходит через дорожку j, если его позиция внутри интервала j.
 * Порядок строится вставкой каждого сегмента в позицию с минимальной стоимостью; затем сегменты
 * с непересекающимися интервалами упаковываются в общие дорожки.
 */
export function assignTracks(items, { near = 7, gap = 7 } = {}) {
  const eps = 0.5;
  const inSpan = (y, s) => y > s.lo - near + eps && y < s.hi + near - eps;
  const cost = (i, j) => j.A.filter((y) => inSpan(y, i)).length + i.B.filter((y) => inSpan(y, j)).length;
  const order = [];
  const seed = [...items].sort((a, b) => a.hi - a.lo - (b.hi - b.lo) || a.lo - b.lo);
  for (const it of seed) {
    let best = 0;
    let bestCost = Infinity;
    for (let pos = 0; pos <= order.length; pos++) {
      let c = 0;
      for (let k = 0; k < order.length; k++) c += k < pos ? cost(order[k], it) : cost(it, order[k]);
      if (c < bestCost) {
        bestCost = c;
        best = pos;
      }
    }
    order.splice(best, 0, it);
  }
  const track = new Map();
  order.forEach((it, k) => {
    let t = 0;
    for (let m = 0; m < k; m++) {
      const q = order[m];
      if (it.lo < q.hi + gap && q.lo < it.hi + gap) t = Math.max(t, track.get(q.key) + 1);
    }
    track.set(it.key, t);
  });
  const count = order.length ? Math.max(...track.values()) + 1 : 0;
  return { track, count };
}
