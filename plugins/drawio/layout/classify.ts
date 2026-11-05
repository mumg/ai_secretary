import type { DCell } from './model.js';
import { styleGet } from './model.js';

/** Читаемое имя ячейки: c4Name обёртки либо value без разметки. */
export function cellLabel(cell: DCell): string {
  const c4 = cell.attrs['c4Name'];
  if (c4 && c4.trim().length > 0) return c4.trim();
  return (cell.value ?? '')
    .replace(/<[^>]*>/g, ' ')
    .replace(/&[a-z#0-9]+;/gi, ' ')
    .replace(/\s+/g, ' ')
    .trim();
}

/** Семантика по имени: «DB X»/«X DB»/«БД X» → БД; фронты/админки → UI. */
function kindFromLabel(label: string): NodeKind | null {
  const l = label.toLowerCase();
  if (
    l.startsWith('db ') ||
    l.startsWith('db\u00a0') ||
    l.startsWith('бд ') ||
    l.startsWith('бд.') ||
    l.endsWith(' db') ||
    /\sdb\s/.test(l)
  ) {
    return 'db';
  }
  if (
    l.includes('frontend') ||
    l.includes('фронтенд') ||
    l.includes('веб-приложение') ||
    /(^\|\s)(msa|spa)\s/.test(l)
  ) {
    return 'ui';
  }
  // админ-панели: «X admin», «admin X», «панель администрирования»
  if (
    /(^|\s)admin(\s|$)/.test(l) ||
    l.includes('админ') ||
    l.includes('backoffice') ||
    l.includes('back-office')
  ) {
    return 'ui';
  }
  return null;
}

export type NodeKind =
  | 'person'
  | 'boundary'
  | 'system'
  | 'service'
  | 'ui'
  | 'db'
  | 'external'
  | 'mts'
  | 'port'
  | 'marker'
  | 'excluded';

export interface ClassifyResult {
  kind: NodeKind;
  reason: string;
}

function getStyleShape(cell: DCell): string | undefined {
  const shape = styleGet(cell.style, 'shape');
  return shape ? shape.toLowerCase() : undefined;
}

/**
 * Классификация вершины C4-семантики. Порядок правил значим.
 * Источники семантики: атрибуты object-обёртки (type, c4Type, is_external) и стиль mxCell.
 */
export function classifyVertex(cell: DCell): ClassifyResult {
  const t = (cell.attrs['type'] ?? '').toLowerCase();
  const c4 = (cell.attrs['c4Type'] ?? '').toLowerCase();
  const shape = getStyleShape(cell);

  // --- атрибуты archops-формата ---
  if (t === 'port') return { kind: 'port', reason: 'attrs.type=port' };
  if (t === 'product' || t === 'systemboundary') return { kind: 'boundary', reason: `attrs.type=${t}` };
  if (t === 'role' || c4 === 'person' || c4 === 'role') return { kind: 'person', reason: 'attrs role/person' };
  if (t === 'external' || cell.attrs['is_external'] === '1' || c4.startsWith('external')) {
    // корпоративные системы (МТС/банк, красные) vs внешние (серые):
    // c4Type externalMTSSystem/externalBankSystem либо id BI_*
    const corporate =
      c4.includes('mts') ||
      c4.includes('банк') ||
      /^BI_\d/.test(cell.id) ||
      cell.attrs['is_corporate'] === '1';
    return corporate
      ? { kind: 'mts', reason: 'corporate external (MTS/банк)' }
      : { kind: 'external', reason: 'external' };
  }
  if (t === 'system' || c4 === 'software system') return { kind: 'system', reason: 'attrs system' };
  // контейнеры уточняем по имени: «DB X» → БД, фронты/админки → UI
  if (t === 'container') {
    const byName = kindFromLabel(cellLabel(cell));
    if (byName) return { kind: byName, reason: `container label=${cellLabel(cell).slice(0, 20)}` };
    return { kind: 'service', reason: 'attrs container' };
  }

  // --- c4Type в hand-made файлах ---
  if (c4 === 'person') return { kind: 'person', reason: 'c4Type=Person' };
  if (c4 === 'external system' || c4 === 'external mtsssystem' || c4 === 'external bank system') {
    return { kind: 'external', reason: `c4Type=${c4}` };
  }
  if (c4 === 'system boundary' || c4 === 'product') return { kind: 'boundary', reason: `c4Type=${c4}` };
  if (c4.includes('database')) return { kind: 'db', reason: `c4Type=${c4}` };

  // --- стилевые признаки ---
  if (shape && shape.includes('person')) return { kind: 'person', reason: `shape=${shape}` };
  if (shape === 'cylinder3' || shape === 'cylinder' || (shape && shape.includes('.db'))) {
    return { kind: 'db', reason: `shape=${shape}` };
  }
  if (shape && shape.includes('webbrowser')) return { kind: 'ui', reason: `shape=${shape}` };
  if (shape === 'table') return { kind: 'excluded', reason: 'shape=table (легенда)' };

  const flags = cell.style.flags;
  const entries = cell.style.entries;
  if (flags.has('text')) return { kind: 'excluded', reason: 'style text' };
  if (flags.has('edgeLabel')) return { kind: 'excluded', reason: 'edge label' };

  // граница: контур без заливки (пунктирный или сплошной)
  if (entries.get('fillColor') === 'none' && (entries.get('dashed') === '1' || flags.has('rounded') || entries.get('rounded') === '1')) {
    return { kind: 'boundary', reason: 'fillColor=none outline' };
  }
  if (entries.get('container') === '1' && entries.get('fillColor') === 'none') {
    return { kind: 'boundary', reason: 'container=1+fillColor=none' };
  }

  if (flags.has('ellipse')) {
    // компактные маркеры 40x40 ("ESB", "DC", "B"...) либо круглые сервисы
    return { kind: 'marker', reason: 'ellipse' };
  }

  // семантика по имени (после стилей — стили приоритетнее)
  const byName = kindFromLabel(cellLabel(cell));
  if (byName) return { kind: byName, reason: `label=${cellLabel(cell).slice(0, 20)}` };

  return { kind: 'service', reason: 'default box' };
}

export function classifyCell(cell: DCell): ClassifyResult {
  if (cell.isEdge) return { kind: 'excluded', reason: 'edge' };
  if (!cell.isVertex) return { kind: 'excluded', reason: 'not a vertex' };
  return classifyVertex(cell);
}
