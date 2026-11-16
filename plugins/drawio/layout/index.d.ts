export type Algorithm = 'columns' | 'ring' | 'c1' | 'c2';
export type PageSelector = number | string | Array<number | string> | ((page: Page, index: number) => boolean);

export interface ColumnOptions {
  x0?: number;
  y0?: number;
  /** вертикальный зазор между узлами колонки */
  vgap?: number;
  /** шаг полос в коридоре */
  lane?: number;
  lanePad?: number;
  minGap?: number;
  charWidth?: number;
  minLabelZone?: number;
  maxLabelZone?: number;
  /** минимальный шаг портов на стороне узла */
  port?: number;
  portPad?: number;
  growHeight?: boolean;
  align?: 'top' | 'center';
  centerInColumn?: boolean;
  /** контейнеры верхнего уровня становятся границами колонки */
  groups?: boolean;
  groupPad?: number;
  groupLabel?: number;
  channelPad?: number;
  sweeps?: number;
  /** явное разбиение узлов по колонкам */
  columns?: string[][] | null;
  includeText?: boolean;
  edgeStyle?: 'none' | 'keep';
  labelPosition?: boolean;
  /** контейнер без детей, геометрически охватывающий узлы, тоже считается границей колонки */
  geometricGroups?: boolean;
  /** не перекрывать неучаствующие фигуры (заголовки, легенды) */
  avoidFixed?: 'below' | 'right' | 'none';
  fixedGap?: number;
  /** зазор между узлом и первым уровнем подхода к порту */
  decoPad?: number;
  /** высота строки подписи связи; задаёт шаг уровней подхода к портам */
  lineHeight?: number;
}

export interface RingOptions {
  center?: string | null;
  gap?: number;
  ratio?: number;
  margin?: number;
  startAngle?: number;
  labelOffset?: number;
  includeText?: boolean;
}

export interface C1Options extends ColumnOptions {
  /** id системы в фокусе или границы продукта */
  center?: string | null;
  personGap?: number;
  personHGap?: number;
  busPad?: number;
  /** заливки систем МТС, если у узла нет c4Type */
  mtsColors?: string[];
  equalGaps?: boolean;
  /** переставлять значки портов по верхней границе: слева — из левой колонки, в середине — роли, справа — из правой */
  arrangePorts?: boolean;
  portMargin?: number;
}

export interface C2Options {
  /** id границы системы; иначе определяется по systemBoundary / числу детей */
  system?: string | null;
  columnsCount?: number | null;
  aspect?: number;
  maxColumns?: number;
  lane?: number;
  chPad?: number;
  minChannel?: number;
  minCorridor?: number;
  boundaryPad?: number;
  boundaryLabel?: number;
  extVGap?: number;
  extHGap?: number;
  userGap?: number;
  bottomGap?: number;
  userHGap?: number;
  charWidth?: number;
  minLabelZone?: number;
  maxLabelZone?: number;
  sweeps?: number;
  includeText?: boolean;
  edgeStyle?: 'none' | 'keep';
  avoidFixed?: ColumnOptions['avoidFixed'];
  fixedGap?: number;
}

export interface LayoutOptions extends ColumnOptions, RingOptions, C1Options, C2Options {
  algorithm?: Algorithm;
  pages?: PageSelector;
  pageOptions?: Record<string, (ColumnOptions | RingOptions | C1Options | C2Options) & { algorithm?: Algorithm }>;
  compress?: boolean;
  check?: boolean;
  /** раскладывать и страницы с autolayout="off" */
  force?: boolean;
}

export interface CheckResult {
  page: string;
  edgeHits: Array<{ edge: string; vertex: string; segment: number }>;
  /** число пересечений линий между собой (метрика читаемости) */
  edgeCrossings: number;
  overlaps: Array<[string, string]>;
  ok: boolean;
}

export interface PageReport {
  page: string;
  algorithm: Algorithm;
  nodes: number;
  edges: number;
  groups?: number;
  longEdges?: number;
  columns?: number;
  center?: string;
  boundary?: string;
  tiers?: Record<'ui' | 'service' | 'db', number>;
  grid?: { columns: number; rows: number };
  sides?: Record<'top' | 'left' | 'right' | 'bottom', number>;
  colorGroups?: Array<{ color: string; count: number; side: 'left' | 'right' | 'bottom' }>;
  skippedEdges?: Array<{ id: string; reason: string }>;
  check?: CheckResult;
}

export declare class Cell {
  readonly id: string;
  readonly parentId: string;
  readonly isVertex: boolean;
  readonly isEdge: boolean;
  readonly source: string;
  readonly target: string;
  readonly label: string;
  style: Map<string, string | null>;
  readonly rect: { x: number; y: number; width: number; height: number };
  meta(name: string): string | undefined;
  setRect(r: { x: number; y: number; width: number; height: number }): void;
  setEdgeGeometry(points: Array<[number, number]> | null, labelX?: number): void;
}

export declare class Page {
  readonly name: string;
  readonly id: string;
  readonly cells: Cell[];
  readonly byId: Map<string, Cell>;
  readonly layerIds: Set<string>;
  children(id: string): Cell[];
  absRect(id: string): { x: number; y: number; width: number; height: number };
}

export declare class DrawioDocument {
  constructor(xml: string);
  readonly pages: Page[];
  toXml(options?: { compress?: boolean }): string;
}

export declare function layoutDrawio(xml: string, options?: LayoutOptions): string;
/** страница исключена из раскладки: у слоя метаданные autolayout="off" */
export declare function isPageOptedOut(page: Page): boolean;
export interface SemanticsResult {
  ok: boolean;
  violations: Array<{ page: string; cell: string; what: string }>;
}
export declare function layoutDrawioWithReport(xml: string, options?: LayoutOptions & { verify?: boolean }): { xml: string; report: PageReport[]; semantics?: SemanticsResult };
/** вход и выход отличаются только геометрией и ключами маршрутизации связей */
export declare function verifySemantics(beforeXml: string, afterXml: string): SemanticsResult;
export declare const ROUTING_STYLE_KEYS: Set<string>;
export declare function checkDrawio(xml: string, options?: { pages?: PageSelector }): CheckResult[];
export declare function layoutColumns(page: Page, options?: ColumnOptions): Omit<PageReport, 'page' | 'algorithm' | 'check'>;
export declare function layoutRing(page: Page, options?: RingOptions): Omit<PageReport, 'page' | 'algorithm' | 'check'>;
export declare function layoutC1(page: Page, options?: C1Options): Omit<PageReport, 'page' | 'algorithm' | 'check'> & { persons: number; left: number; right: number; personEdges?: number };
export declare function layoutC2(page: Page, options?: C2Options): Omit<PageReport, 'page' | 'algorithm' | 'check'>;
/** ярус C2: c2Tier → kind → форма / c4Type; по умолчанию service */
export declare function tierOf(cell: Cell): 'ui' | 'service' | 'db';
/** сторона C1 для узла: top (роль) | left (внешняя) | right (МТС) | center; атрибут c1Side переопределяет */
export declare function classifyC1(cell: Cell, options?: C1Options): 'top' | 'left' | 'right' | 'center';
export declare function checkPage(page: Page, options?: { includeContainers?: boolean }): CheckResult;
export declare function parseStyle(style: string): Map<string, string | null>;
export declare function stringifyStyle(style: Map<string, string | null>): string;
export declare function compressDiagram(xml: string): string;
export declare function decompressDiagram(text: string): string;
export declare const COLUMN_DEFAULTS: Required<ColumnOptions>;
export declare const RING_DEFAULTS: Required<RingOptions>;
export declare const C1_DEFAULTS: Required<C1Options>;
export declare const C2_DEFAULTS: Required<C2Options>;
export default layoutDrawio;
