// Adapter for the vendored c4-autolayout engine. Document validation stays in engine.mjs.
import {
  DrawioDocument, layoutColumns, layoutC1, layoutC2, layoutRing,
  isPageOptedOut, checkPage, verifySemantics, serializeXml,
} from './layout/index.js';

export const defaults = { algorithm: 'auto' };
const integer = (minimum, maximum) => ({ type: 'integer', minimum, maximum });
export const optionProperties = {
  algorithm: { type: 'string', enum: ['auto', 'columns', 'c1', 'c2', 'ring'] },
  vgap: integer(8, 1000), lane: integer(4, 100), minGap: integer(20, 1500),
  groupPad: integer(8, 300), groupLabel: integer(10, 200),
  columnsCount: integer(1, 32), maxColumns: integer(1, 32),
  boundaryPad: integer(8, 300), boundaryLabel: integer(10, 200),
  userGap: integer(20, 1000), personGap: integer(20, 1000), sweeps: integer(0, 12),
  center: { type: 'string', pattern: '^[\\w:.-]{1,120}$' },
  system: { type: 'string', pattern: '^[\\w:.-]{1,120}$' },
  avoidFixed: { type: 'string', enum: ['below', 'right', 'none'] },
  force: { type: 'boolean', description: 'Явно разрешить раскладку страниц с autolayout="off" на слое.' },
};
const legacy = {
  seed: integer(0, 2147483647), nodeGap: integer(20, 500), bandGap: integer(30, 1000),
  edgeSpacing: integer(8, 100), boundaryPadding: integer(20, 300), titleStrip: integer(20, 150),
  multiStart: integer(1, 12), maxRowWidth: integer(400, 12000), rowGap: integer(20, 500),
  busThreshold: integer(2, 30), clearance: integer(8, 50),
};
const aliases = {
  nodeGap: ['vgap'], bandGap: ['minGap'], edgeSpacing: ['lane'],
  boundaryPadding: ['groupPad', 'boundaryPad'], titleStrip: ['groupLabel', 'boundaryLabel'], rowGap: ['vgap'],
};
for (const [key, schema] of Object.entries(legacy)) optionProperties[key] = {
  ...schema, deprecated: true,
  description: aliases[key] ? `Совместимость: используйте ${aliases[key].join(' / ')}.` : 'Параметр прежнего движка; не влияет на новую раскладку, отмечается в предупреждениях.',
};
export function layoutOptions(value = {}) {
  if (!value || typeof value !== 'object' || Array.isArray(value)) throw Error('Invalid layout options');
  for (const [key, v] of Object.entries(value)) {
    const rule = Object.hasOwn(optionProperties, key) && optionProperties[key];
    if (!rule || (rule.type === 'integer' ? !Number.isInteger(v) || v < rule.minimum || v > rule.maximum : typeof v !== rule.type)
      || rule.enum && !rule.enum.includes(v) || rule.pattern && !new RegExp(rule.pattern).test(v))
      throw Error(`Invalid layout option: ${key}`);
  }
  return { ...defaults, ...value };
}
function nativeOptions(value) {
  const result = Object.fromEntries(Object.entries(value).filter(([key]) => !Object.hasOwn(legacy, key) && key !== 'algorithm' && key !== 'force'));
  for (const [key, targets] of Object.entries(aliases))
    if (value[key] !== undefined) for (const target of targets) if (result[target] === undefined) result[target] = value[key];
  return result;
}
const low = (value) => String(value || '').toLowerCase();
export function detectAlgorithm(page) {
  const title = low(page.name);
  const vertices = page.cells.filter((c) => c.isVertex && !c.isRelative);
  if (/(?:^|[^a-z0-9])c2(?:[^a-z0-9]|$)|container|контейнер/i.test(title)) return 'c2';
  if (/(?:^|[^a-z0-9])c1(?:[^a-z0-9]|$)|context|контекст/i.test(title)) return 'c1';
  if (vertices.some((c) => ['product', 'software system'].includes(low(c.meta('c4Type'))) || c.meta('c1Side') !== undefined)) return 'c1';
  const boundaries = new Set(vertices.filter((c) => ['systemboundary', 'boundary'].includes(low(c.meta('type'))) || ['systemboundary', 'boundary'].includes(low(c.meta('c4Type')))).map((c) => c.id));
  if (vertices.some((c) => boundaries.has(c.parentId) && !c.style.has('text'))) return 'c2';
  if (vertices.some((c) => /^(person|role)$/.test(low(c.meta('c4Type'))) || low(c.style.get('shape')).includes('person'))
    && vertices.some((c) => /system|product|external/.test(low(c.meta('c4Type'))))) return 'c1';
  return 'columns';
}
function measurements(page) {
  const check = checkPage(page);
  const vertices = page.cells.filter((c) => c.isVertex && !c.isRelative);
  const rects = vertices.map((c) => page.absRect(c.id));
  let totalEdgeLength = 0, bends = 0, diagonalSegments = 0;
  for (const e of page.cells) {
    if (!e.isEdge || !page.byId.has(e.source) || !page.byId.has(e.target)) continue;
    const s = page.absRect(e.source), t = page.absRect(e.target), style = e.style;
    const pin = (r, prefix) => [r.x + r.width * Number(style.get(prefix + 'X') ?? 0.5), r.y + r.height * Number(style.get(prefix + 'Y') ?? 0.5)];
    const p = page.byId.get(e.parentId);
    const origin = p?.isVertex ? page.absRect(p.id) : { x: 0, y: 0 };
    const array = e.geometry?.elements('Array').find((a) => a.getAttr('as') === 'points');
    const points = array ? array.elements('mxPoint').map((p) => [Number(p.getAttr('x') || 0) + origin.x, Number(p.getAttr('y') || 0) + origin.y]) : [];
    const path = [pin(s, 'exit'), ...points, pin(t, 'entry')];
    bends += points.length;
    for (let i = 1; i < path.length; i++) {
      const dx = path[i][0] - path[i - 1][0], dy = path[i][1] - path[i - 1][1];
      totalEdgeLength += Math.hypot(dx, dy);
      if (Math.abs(dx) > 0.1 && Math.abs(dy) > 0.1) diagonalSegments++;
    }
  }
  return {
    check, diagonalSegments,
    metrics: {
      crossings: check.edgeCrossings, nodeOverlaps: check.edgeHits.length, nodeIntersections: check.overlaps.length,
      totalEdgeLength, bends,
      width: rects.length ? Math.max(...rects.map((r) => r.x + r.width)) - Math.min(...rects.map((r) => r.x)) : 0,
      height: rects.length ? Math.max(...rects.map((r) => r.y + r.height)) - Math.min(...rects.map((r) => r.y)) : 0,
    },
  };
}
const algorithms = { columns: layoutColumns, c1: layoutC1, c2: layoutC2, ring: layoutRing };
export function layoutDocument(xml, indexes, value = {}) {
  const options = layoutOptions(value), native = nativeOptions(options), doc = new DrawioDocument(xml), reports = [];
  const ignoredOptions = Object.keys(value).filter((k) => Object.hasOwn(legacy, k) && !Object.hasOwn(aliases, k));
  let changed = false;
  for (const index of indexes) {
    const page = doc.pages[index];
    if (isPageOptedOut(page) && !options.force) {
      reports.push({ page: index, id: page.id, name: page.name, skipped: true, warnings: ['Страница пропущена: autolayout="off" на слое.'] });
      continue;
    }
    const vertices = page.cells.filter((c) => c.isVertex), edges = page.cells.filter((c) => c.isEdge);
    if (vertices.length > 500 || edges.length > 800) throw Error('Layout limit: 500 nodes and 800 edges per page');
    const detected = detectAlgorithm(page), algorithm = options.algorithm === 'auto' ? detected : options.algorithm;
    if (algorithm === 'ring' && detected === 'c1') throw Error('Для системного контекста C1 используйте c1: кольцевая раскладка не подходит.');
    const before = measurements(page);
    const details = algorithms[algorithm](page, native);
    const after = measurements(page);
    page.commit(); // Other pages, including compressed ones, retain their original representation.
    changed = true;
    reports.push({
      ...details, page: index, id: page.id, name: page.name, engine: 'c4-autolayout@1.2.0', algorithm,
      nodes: vertices.length, edges: edges.length, routed_edges: details.edges,
      before: before.metrics, after: after.metrics, check: after.check, diagonal_segments: after.diagonalSegments,
      warnings: [
        ...(details.skippedEdges || []).map((e) => `Связь ${e.id} сохранена без раскладки: ${e.reason}.`),
        ...(after.check.edgeHits.length ? [`Проходы связей через фигуры: ${after.check.edgeHits.length}. Проверьте предпросмотр.`] : []),
        ...(after.check.overlaps.length ? [`Наложения фигур: ${after.check.overlaps.length}. Проверьте предпросмотр.`] : []),
        ...(after.check.edgeCrossings ? [`Пересечения линий: ${after.check.edgeCrossings}.`] : []),
        ...(ignoredOptions.length ? [`Параметры прежнего движка больше не используются: ${ignoredOptions.join(', ')}.`] : []),
      ],
    });
  }
  const result = changed ? serializeXml(doc.doc) : xml;
  const semantics = verifySemantics(xml, result);
  if (!semantics.ok) throw Error('Раскладка изменила содержание диаграммы: ' + semantics.violations.slice(0, 3).map((v) => `${v.cell}: ${v.what}`).join('; '));
  return { xml: result, reports, semantics };
}
