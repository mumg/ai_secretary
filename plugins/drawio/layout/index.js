/**
 * c4-autolayout — авто-раскладка C4-схем draw.io: c1 (контекст), c2 (контейнеры), колонки, кольцо.
 * Вход: XML (.drawio / mxGraphModel). Выход: XML с новой геометрией.
 */
import { DrawioDocument } from './drawio.js';
import { layoutColumns, COLUMN_DEFAULTS } from './layout/columns.js';
import { layoutRing, RING_DEFAULTS } from './layout/ring.js';
import { layoutC1, classifyC1, C1_DEFAULTS } from './layout/c1.js';
import { layoutC2, tierOf, C2_DEFAULTS } from './layout/c2.js';
import { checkPage } from './check.js';
import { verifySemantics, ROUTING_STYLE_KEYS } from './verify.js';

export { DrawioDocument, Page, Cell, parseStyle, stringifyStyle, compressDiagram, decompressDiagram } from './drawio.js';
export { parseXml, serializeXml } from './xml.js';
export { layoutColumns, layoutRing, layoutC1, layoutC2, classifyC1, tierOf, checkPage, verifySemantics, ROUTING_STYLE_KEYS, COLUMN_DEFAULTS, RING_DEFAULTS, C1_DEFAULTS, C2_DEFAULTS };

const ALGORITHMS = { columns: layoutColumns, ring: layoutRing, c1: layoutC1, c2: layoutC2 };

/** страница исключена из авто-раскладки: метаданные слоя autolayout="off" (Edit Data у слоя в draw.io) */
export function isPageOptedOut(page) {
  return page.cells.some((c) => page.layerIds.has(c.id) && String(c.meta('autolayout') || '').toLowerCase() === 'off');
}

function selectPages(doc, pages) {
  if (pages === undefined || pages === null) return doc.pages;
  if (typeof pages === 'function') return doc.pages.filter((p, i) => pages(p, i));
  const wanted = Array.isArray(pages) ? pages : [pages];
  return doc.pages.filter((p, i) => wanted.some((w) => w === i || w === p.name || w === p.id));
}

/**
 * Разложить схему и вернуть XML и отчёт.
 * @param {string} xml
 * @param {object} [options]
 * @param {'columns'|'ring'|'c1'|'c2'} [options.algorithm='columns']
 * @param {number|string|Array|Function} [options.pages] страницы: индекс, имя, id, список или предикат
 * @param {object} [options.pageOptions] опции по имени/id страницы: { 'C1': {algorithm:'ring'} }
 * @param {boolean} [options.compress] сжать страницы при записи (по умолчанию — как во входе)
 * @param {boolean} [options.check=true] проверить пересечения после раскладки
 * @param {boolean} [options.verify=true] проверить семантические инварианты (изменена только геометрия)
 */
export function layoutDrawioWithReport(xml, options = {}) {
  const { algorithm = 'columns', pages, pageOptions = {}, compress, check = true, verify = true, force, ...rest } = options;
  const doc = new DrawioDocument(xml);
  const report = [];
  for (const page of selectPages(doc, pages)) {
    if (!options.force && isPageOptedOut(page)) {
      report.push({ page: page.name, skipped: 'autolayout="off" на слое' });
      continue;
    }
    const po = { ...rest, ...(pageOptions[page.name] || pageOptions[page.id] || {}) };
    const alg = po.algorithm || algorithm;
    delete po.algorithm;
    const fn = ALGORITHMS[alg];
    if (!fn) throw new Error(`Неизвестный алгоритм раскладки: ${alg}`);
    const r = fn(page, po);
    report.push({ page: page.name, algorithm: alg, ...r, check: check ? checkPage(page) : undefined });
  }
  const out = doc.toXml({ compress });
  return { xml: out, report, semantics: verify ? verifySemantics(xml, out) : undefined };
}

/** Разложить схему: XML на входе → XML на выходе */
export function layoutDrawio(xml, options = {}) {
  return layoutDrawioWithReport(xml, options).xml;
}

/** Проверить уже разложенную схему без изменений */
export function checkDrawio(xml, { pages } = {}) {
  const doc = new DrawioDocument(xml);
  return selectPages(doc, pages).map((p) => checkPage(p));
}

export default layoutDrawio;
