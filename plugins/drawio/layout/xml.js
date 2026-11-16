/**
 * Минимальный XML-парсер и сериализатор без зависимостей.
 *
 * Значения атрибутов хранятся в «сыром» (экранированном) виде, поэтому всё, что библиотека
 * не меняет (HTML-подписи, стили, метаданные), выводится байт-в-байт как во входном файле.
 * Изменённые атрибуты экранируются при записи через setAttr().
 */

const ENTITIES = { amp: '&', lt: '<', gt: '>', quot: '"', apos: "'" };

export function decodeEntities(s) {
  return s.replace(/&(#x[0-9a-fA-F]+|#\d+|\w+);/g, (m, e) => {
    if (e[0] === '#') {
      const code = e[1] === 'x' || e[1] === 'X' ? parseInt(e.slice(2), 16) : parseInt(e.slice(1), 10);
      return Number.isFinite(code) ? String.fromCodePoint(code) : m;
    }
    return Object.prototype.hasOwnProperty.call(ENTITIES, e) ? ENTITIES[e] : m;
  });
}

export function encodeAttr(s) {
  return String(s)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/\n/g, '&#xa;');
}

/** Узел-элемент. children: Element | {type:'text'|'comment'|'cdata'|'pi'|'doctype', value} */
export class Element {
  constructor(name, attrs = [], children = [], selfClosing = false) {
    this.type = 'element';
    this.name = name;
    this.attrs = attrs; // [{name, raw, quote}]
    this.children = children;
    this.selfClosing = selfClosing;
    this.parent = null;
  }

  getAttr(name) {
    const a = this.attrs.find((x) => x.name === name);
    return a ? decodeEntities(a.raw) : undefined;
  }

  hasAttr(name) {
    return this.attrs.some((x) => x.name === name);
  }

  setAttr(name, value) {
    const raw = encodeAttr(value);
    const a = this.attrs.find((x) => x.name === name);
    if (a) {
      a.raw = raw;
      a.quote = '"';
    } else {
      this.attrs.push({ name, raw, quote: '"' });
    }
  }

  removeAttr(name) {
    this.attrs = this.attrs.filter((x) => x.name !== name);
  }

  elements(name) {
    return this.children.filter((c) => c.type === 'element' && (!name || c.name === name));
  }

  firstElement(name) {
    return this.children.find((c) => c.type === 'element' && (!name || c.name === name));
  }

  append(child) {
    child.parent = this;
    this.children.push(child);
    this.selfClosing = false;
    return child;
  }

  removeChild(child) {
    this.children = this.children.filter((c) => c !== child);
  }

  /** обход в глубину */
  *walk() {
    yield this;
    for (const c of this.children) if (c.type === 'element') yield* c.walk();
  }

  textContent() {
    return this.children
      .map((c) => (c.type === 'text' ? decodeEntities(c.value) : c.type === 'cdata' ? c.value : c.type === 'element' ? c.textContent() : ''))
      .join('');
  }
}

export class XmlError extends Error {}

/** Разбор XML-строки. Возвращает {prolog: [...], root: Element, epilog: [...]} */
export function parseXml(src) {
  let i = 0;
  const n = src.length;
  const top = [];
  const stack = [];
  const push = (node) => {
    if (stack.length) {
      node.parent = stack[stack.length - 1];
      stack[stack.length - 1].children.push(node);
    } else top.push(node);
  };
  if (src.charCodeAt(0) === 0xfeff) i = 1;
  while (i < n) {
    const lt = src.indexOf('<', i);
    if (lt === -1) {
      push({ type: 'text', value: src.slice(i) });
      break;
    }
    if (lt > i) push({ type: 'text', value: src.slice(i, lt) });
    i = lt;
    if (src.startsWith('<!--', i)) {
      const e = src.indexOf('-->', i + 4);
      if (e === -1) throw new XmlError('Незакрытый комментарий в позиции ' + i);
      push({ type: 'comment', value: src.slice(i + 4, e) });
      i = e + 3;
    } else if (src.startsWith('<![CDATA[', i)) {
      const e = src.indexOf(']]>', i + 9);
      if (e === -1) throw new XmlError('Незакрытая секция CDATA в позиции ' + i);
      push({ type: 'cdata', value: src.slice(i + 9, e) });
      i = e + 3;
    } else if (src.startsWith('<?', i)) {
      const e = src.indexOf('?>', i + 2);
      if (e === -1) throw new XmlError('Незакрытая инструкция обработки в позиции ' + i);
      push({ type: 'pi', value: src.slice(i + 2, e) });
      i = e + 2;
    } else if (src.startsWith('<!', i)) {
      let depth = 0;
      let j = i + 2;
      for (; j < n; j++) {
        if (src[j] === '[') depth++;
        else if (src[j] === ']') depth--;
        else if (src[j] === '>' && depth <= 0) break;
      }
      push({ type: 'doctype', value: src.slice(i + 2, j) });
      i = j + 1;
    } else if (src[i + 1] === '/') {
      const e = src.indexOf('>', i);
      if (e === -1) throw new XmlError('Незакрытый тег в позиции ' + i);
      const name = src.slice(i + 2, e).trim();
      const open = stack.pop();
      if (!open || open.name !== name) throw new XmlError(`Ожидался </${open ? open.name : '?'}>, найден </${name}> в позиции ${i}`);
      i = e + 1;
    } else {
      // открывающий тег
      let j = i + 1;
      while (j < n && !/[\s/>]/.test(src[j])) j++;
      const name = src.slice(i + 1, j);
      if (!name) throw new XmlError('Пустое имя тега в позиции ' + i);
      const attrs = [];
      let selfClosing = false;
      let tail = '';
      for (;;) {
        const ws0 = j;
        while (j < n && /\s/.test(src[j])) j++;
        const lead = src.slice(ws0, j);
        if (j >= n) throw new XmlError('Незакрытый тег <' + name + '>');
        if (src[j] === '/' && src[j + 1] === '>') {
          selfClosing = true;
          tail = lead;
          j += 2;
          break;
        }
        if (src[j] === '>') {
          tail = lead;
          j += 1;
          break;
        }
        let k = j;
        while (k < n && !/[\s=/>]/.test(src[k])) k++;
        const an = src.slice(j, k);
        while (k < n && /\s/.test(src[k])) k++;
        if (src[k] !== '=') throw new XmlError(`Атрибут ${an} без значения в теге <${name}>`);
        k++;
        while (k < n && /\s/.test(src[k])) k++;
        const q = src[k];
        if (q !== '"' && q !== "'") throw new XmlError(`Значение атрибута ${an} не в кавычках`);
        const e = src.indexOf(q, k + 1);
        if (e === -1) throw new XmlError(`Незакрытое значение атрибута ${an}`);
        attrs.push({ name: an, raw: src.slice(k + 1, e), quote: q, lead: lead || ' ' });
        j = e + 1;
      }
      const el = new Element(name, attrs, [], selfClosing);
      el.tail = tail;
      push(el);
      if (!selfClosing) stack.push(el);
      i = j;
    }
  }
  if (stack.length) throw new XmlError('Незакрытый элемент <' + stack[stack.length - 1].name + '>');
  const ri = top.findIndex((x) => x.type === 'element');
  if (ri === -1) throw new XmlError('Корневой элемент не найден');
  return { prolog: top.slice(0, ri), root: top[ri], epilog: top.slice(ri + 1) };
}

function serializeNode(node, out) {
  switch (node.type) {
    case 'text':
      out.push(node.value);
      break;
    case 'comment':
      out.push('<!--', node.value, '-->');
      break;
    case 'cdata':
      out.push('<![CDATA[', node.value, ']]>');
      break;
    case 'pi':
      out.push('<?', node.value, '?>');
      break;
    case 'doctype':
      out.push('<!', node.value, '>');
      break;
    default: {
      out.push('<', node.name);
      for (const a of node.attrs) out.push(a.lead || ' ', a.name, '=', a.quote, a.raw, a.quote);
      if (node.selfClosing && node.children.length === 0) {
        out.push(node.tail || '', '/>');
      } else {
        out.push(node.tail && !node.selfClosing ? node.tail : '', '>');
        for (const c of node.children) serializeNode(c, out);
        out.push('</', node.name, '>');
      }
    }
  }
}

export function serializeXml(doc) {
  const out = [];
  for (const p of doc.prolog) serializeNode(p, out);
  serializeNode(doc.root, out);
  for (const p of doc.epilog) serializeNode(p, out);
  return out.join('');
}

export function serializeElement(el) {
  const out = [];
  serializeNode(el, out);
  return out.join('');
}
