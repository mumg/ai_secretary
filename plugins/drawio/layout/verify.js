/**
 * Проверка семантических инвариантов раскладки: между входом и выходом изменилась только геометрия.
 *
 * Разрешено менять:
 *   - вершины: mxGeometry x, y, width, height (у портов с relative="1" — только x вдоль границы);
 *   - связи: точки излома (Array as="points"), положение подписи (mxGeometry x/y, offset),
 *     ключи стиля маршрутизации (ROUTING_STYLE_KEYS).
 * Запрещено: добавлять/удалять ячейки, менять id, parent, source, target, vertex/edge, подписи,
 * атрибуты метаданных (<object>), прочие ключи стиля, страницы.
 */
import { DrawioDocument, parseStyle } from './drawio.js';

export const ROUTING_STYLE_KEYS = new Set([
  'exitX', 'exitY', 'exitDx', 'exitDy', 'exitPerimeter',
  'entryX', 'entryY', 'entryDx', 'entryDy', 'entryPerimeter',
  'edgeStyle', 'elbow',
]);

function attrsOf(el) {
  const m = new Map();
  if (el) for (const a of el.attrs) m.set(a.name, a.raw);
  return m;
}

function diffMaps(a, b, ignore = new Set()) {
  const out = [];
  for (const k of new Set([...a.keys(), ...b.keys()])) {
    if (ignore.has(k)) continue;
    if (a.get(k) !== b.get(k)) out.push(k);
  }
  return out;
}

const CELL_IGNORE = new Set(['style']); // стиль сравнивается по ключам отдельно

export function verifySemantics(beforeXml, afterXml) {
  const A = new DrawioDocument(beforeXml);
  const B = new DrawioDocument(afterXml);
  const violations = [];
  const v = (page, cell, what) => violations.push({ page, cell, what });
  if (A.pages.length !== B.pages.length) v('-', '-', `число страниц ${A.pages.length} → ${B.pages.length}`);
  A.pages.forEach((pa, i) => {
    const pb = B.pages[i];
    if (!pb) return;
    if (pa.name !== pb.name) v(pa.name, '-', `имя страницы → ${pb.name}`);
    const idsA = new Set(pa.cells.map((c) => c.id));
    const idsB = new Set(pb.cells.map((c) => c.id));
    for (const id of idsA) if (!idsB.has(id)) v(pa.name, id, 'ячейка удалена');
    for (const id of idsB) if (!idsA.has(id)) v(pa.name, id, 'ячейка добавлена');
    for (const ca of pa.cells) {
      const cb = pb.byId.get(ca.id);
      if (!cb) continue;
      // обёртка <object>/<UserObject>: все атрибуты (метаданные, подпись) неизменны
      if (!!ca.wrapper !== !!cb.wrapper) v(pa.name, ca.id, 'изменена обёртка object/UserObject');
      if (ca.wrapper && cb.wrapper) {
        const d = diffMaps(attrsOf(ca.wrapper), attrsOf(cb.wrapper));
        if (d.length) v(pa.name, ca.id, `изменены атрибуты метаданных: ${d.join(', ')}`);
      }
      // mxCell: id, parent, source, target, vertex, edge, value…
      const d = diffMaps(attrsOf(ca.el), attrsOf(cb.el), CELL_IGNORE);
      if (d.length) v(pa.name, ca.id, `изменены атрибуты mxCell: ${d.join(', ')}`);
      // стиль: меняться могут только ключи маршрутизации у связей
      const sa = parseStyle(ca.el.getAttr('style') || '');
      const sb = parseStyle(cb.el.getAttr('style') || '');
      const ds = diffMaps(sa, sb).filter((k) => !(ca.isEdge && ROUTING_STYLE_KEYS.has(k)));
      if (ds.length) v(pa.name, ca.id, `изменены ключи стиля: ${ds.join(', ')}`);
      // геометрия портов: только x вдоль границы
      if (ca.isVertex && ca.isRelative) {
        const ga = ca.geometry;
        const gb = cb.geometry;
        if (!cb.isRelative) v(pa.name, ca.id, 'порт потерял relative-геометрию');
        else if ((ga.getAttr('y') || '0') !== (gb.getAttr('y') || '0')) v(pa.name, ca.id, 'порт перенесён на другую сторону (изменён y)');
        else if (ga.getAttr('width') !== gb.getAttr('width') || ga.getAttr('height') !== gb.getAttr('height')) v(pa.name, ca.id, 'изменён размер порта');
      }
    }
  });
  return { ok: violations.length === 0, violations };
}
