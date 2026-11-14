/**
 * Модель документа draw.io: страницы (<diagram>), ячейки (<mxCell> с обёртками <object>/<UserObject>),
 * стили и геометрия. Поддерживаются несжатые и сжатые (deflate + base64) страницы.
 */
// Host adaptation: bounded browser/Node codec, no Buffer or native modules.
import { inflatePage, compressPage } from '../document/xml.ts';
import { Element, parseXml, serializeElement, serializeXml } from './xml.js';

/* ------------------------------------------------------------------ стиль */
export function parseStyle(s) {
  const map = new Map();
  if (!s) return map;
  for (const part of s.split(';')) {
    if (!part) continue;
    const eq = part.indexOf('=');
    if (eq === -1) map.set(part, null); // «голое» имя стиля, например text или ellipse
    else map.set(part.slice(0, eq), part.slice(eq + 1));
  }
  return map;
}

export function stringifyStyle(map) {
  const parts = [];
  for (const [k, v] of map) parts.push(v === null ? k : `${k}=${v}`);
  return parts.length ? parts.join(';') + ';' : '';
}

/* ------------------------------------------------------------------ сжатие */
export const decompressDiagram = inflatePage;
export const compressDiagram = compressPage;

/* ------------------------------------------------------------------ ячейки */
export class Cell {
  constructor(wrapper, mxCell) {
    this.wrapper = wrapper; // <object>/<UserObject> или null
    this.el = mxCell; // <mxCell>
  }

  get id() {
    return (this.wrapper || this.el).getAttr('id');
  }

  get parentId() {
    return this.el.getAttr('parent');
  }

  get isVertex() {
    return this.el.getAttr('vertex') === '1';
  }

  get isEdge() {
    return this.el.getAttr('edge') === '1';
  }

  get source() {
    return this.el.getAttr('source');
  }

  get target() {
    return this.el.getAttr('target');
  }

  /** атрибут обёртки (метаданные) или ключ стиля */
  meta(name) {
    if (this.wrapper && this.wrapper.hasAttr(name)) return this.wrapper.getAttr(name);
    const st = this.style;
    return st.has(name) ? st.get(name) : undefined;
  }

  get label() {
    return (this.wrapper ? this.wrapper.getAttr('label') : this.el.getAttr('value')) || '';
  }

  /** подпись с подставленными плейсхолдерами %name% (placeholders="1") */
  get resolvedLabel() {
    const raw = this.label;
    if (!this.wrapper || this.wrapper.getAttr('placeholders') !== '1') return raw;
    return raw.replace(/%(\w+)%/g, (m, k) => {
      if (k === 'id') return this.id;
      const v = this.wrapper.getAttr(k);
      return v === undefined ? m : v;
    });
  }

  /** геометрия задана относительно родителя (порты, значки на границе фигуры) */
  get isRelative() {
    const g = this.geometry;
    return !!g && g.getAttr('relative') === '1';
  }

  get offset() {
    const g = this.geometry;
    const o = g && g.elements('mxPoint').find((x) => x.getAttr('as') === 'offset');
    return { x: Number((o && o.getAttr('x')) || 0), y: Number((o && o.getAttr('y')) || 0) };
  }

  get style() {
    return parseStyle(this.el.getAttr('style') || '');
  }

  set style(map) {
    this.el.setAttr('style', stringifyStyle(map));
  }

  get geometry() {
    return this.el.firstElement('mxGeometry');
  }

  ensureGeometry() {
    let g = this.geometry;
    if (!g) {
      g = new Element('mxGeometry', [], [], true);
      g.setAttr('as', 'geometry');
      this.el.append(g);
    }
    return g;
  }

  /** геометрия вершины относительно родителя */
  get rect() {
    const g = this.geometry;
    const num = (k, d = 0) => {
      const v = g && g.getAttr(k);
      return v === undefined || v === '' ? d : Number(v);
    };
    return { x: num('x'), y: num('y'), width: num('width', 120), height: num('height', 60) };
  }

  setRect({ x, y, width, height }) {
    const g = this.ensureGeometry();
    g.setAttr('x', round(x));
    g.setAttr('y', round(y));
    g.setAttr('width', round(width));
    g.setAttr('height', round(height));
  }

  /** точки излома ребра; points = [[x,y],...] или null */
  setEdgeGeometry(points, labelX = 0) {
    const g = this.ensureGeometry();
    g.setAttr('relative', '1');
    g.setAttr('as', 'geometry');
    if (labelX) g.setAttr('x', round(labelX, 3));
    else g.removeAttr('x');
    g.removeAttr('y');
    for (const a of g.elements('Array')) if (a.getAttr('as') === 'points') g.removeChild(a);
    for (const p of g.elements('mxPoint')) if (p.getAttr('as') === 'offset') g.removeChild(p);
    if (points && points.length) {
      const arr = new Element('Array', [], [], false);
      arr.setAttr('as', 'points');
      for (const [x, y] of points) {
        const p = new Element('mxPoint', [], [], true);
        p.setAttr('x', round(x));
        p.setAttr('y', round(y));
        arr.append(p);
      }
      g.append(arr);
    }
  }
}

function round(v, d = 0) {
  const k = 10 ** d;
  return String(Math.round(v * k) / k);
}

/* ------------------------------------------------------------------ страница */
export class Page {
  constructor(diagramEl, modelEl, compressed) {
    this.diagram = diagramEl; // <diagram> или null для «голого» mxGraphModel
    this.model = modelEl; // <mxGraphModel>
    this.compressed = compressed;
    this.cells = [];
    this.byId = new Map();
    const root = modelEl.firstElement('root');
    if (!root) throw new Error('В mxGraphModel нет <root>');
    for (const el of root.elements()) {
      let cell;
      if (el.name === 'mxCell') cell = new Cell(null, el);
      else {
        const inner = el.firstElement('mxCell');
        if (!inner) continue;
        cell = new Cell(el, inner);
      }
      this.cells.push(cell);
      if (cell.id) this.byId.set(cell.id, cell);
    }
  }

  get name() {
    return this.diagram ? this.diagram.getAttr('name') || '' : '';
  }

  get id() {
    return this.diagram ? this.diagram.getAttr('id') || '' : '';
  }

  /** слои: ячейки с parent = корневая ячейка (обычно id="1") */
  get layerIds() {
    const rootIds = new Set(this.cells.filter((c) => !c.parentId).map((c) => c.id));
    return new Set(this.cells.filter((c) => rootIds.has(c.parentId) && !c.isVertex && !c.isEdge).map((c) => c.id));
  }

  children(id) {
    return this.cells.filter((c) => c.parentId === id);
  }

  /** абсолютные координаты вершины (с учётом вложенности и относительной геометрии) */
  absRect(id) {
    const c = this.byId.get(id);
    const r = c.rect;
    if (c.isVertex && c.isRelative) {
      const p = this.byId.get(c.parentId);
      if (p && p.isVertex) {
        const pr = this.absRect(p.id);
        const off = c.offset;
        return { x: pr.x + r.x * pr.width + off.x, y: pr.y + r.y * pr.height + off.y, width: r.width, height: r.height };
      }
    }
    let x = r.x;
    let y = r.y;
    let p = this.byId.get(c.parentId);
    const layers = this.layerIds;
    while (p && p.isVertex && !layers.has(p.id)) {
      const pr = p.rect;
      x += pr.x;
      y += pr.y;
      p = this.byId.get(p.parentId);
    }
    return { x, y, width: r.width, height: r.height };
  }

  /** записать модель обратно в <diagram> (с исходным способом хранения или принудительно) */
  commit(compress) {
    if (!this.diagram) return;
    const doCompress = compress === undefined ? this.compressed : compress;
    // несжатая страница остаётся несжатой: модель уже лежит в <diagram>, пробелы и форматирование сохраняются
    if (!doCompress && !this.compressed) return;
    if (doCompress) {
      const xml = serializeElement(this.model);
      this.diagram.children = [{ type: 'text', value: compressDiagram(xml) }];
    } else {
      this.diagram.children = [];
      this.diagram.append(this.model);
    }
  }
}

/* ------------------------------------------------------------------ документ */
export class DrawioDocument {
  constructor(xml) {
    this.doc = parseXml(xml);
    this.pages = [];
    const root = this.doc.root;
    if (root.name === 'mxfile') {
      for (const d of root.elements('diagram')) {
        let model = d.firstElement('mxGraphModel');
        let compressed = false;
        if (!model) {
          const text = d.textContent().trim();
          if (!text) continue;
          const inner = parseXml(decompressDiagram(text));
          model = inner.root;
          compressed = true;
        }
        model.parent = d;
        this.pages.push(new Page(d, model, compressed));
      }
    } else if (root.name === 'mxGraphModel') {
      this.pages.push(new Page(null, root, false));
    } else {
      throw new Error(`Неизвестный корневой элемент <${root.name}>: ожидается mxfile или mxGraphModel`);
    }
  }

  toXml({ compress } = {}) {
    for (const p of this.pages) p.commit(compress);
    return serializeXml(this.doc);
  }
}
