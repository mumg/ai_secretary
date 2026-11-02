import {ToolInputError} from '../../plugin-sdk/tools.mjs';
import vm from 'node:vm';
import {Resvg, initWasm} from '@resvg/resvg-wasm';
import {prepareSVG} from './svg.mjs';

export const MAX_SOURCE_LENGTH = 50000;
let rasterReady;

function normalizeSource(source) {
  if (typeof source !== 'string' || !source.trim() || source.length > MAX_SOURCE_LENGTH || source.includes('\0')) {
    throw new ToolInputError(`Mermaid source must contain 1–${MAX_SOURCE_LENGTH} characters`);
  }
  source = source.replace(/^\uFEFF/, '').replace(/\r\n?/g, '\n').trim();
  const fence = /^```(?:mermaid)?\s*\n([\s\S]*?)\n```\s*$/i.exec(source);
  if (fence) source = fence[1];
  if (source.split('\n').length > 2000) throw new ToolInputError('Mermaid source exceeds 2000 lines');
  if (/^\s*(?:%%\{|---\s*$|click\s)/m.test(source)) throw new ToolInputError('Configuration directives, frontmatter and click handlers are unavailable');
  const first = source.split('\n').find(line => line.trim() && !line.trim().startsWith('%%'))?.trim() || '';
  if (!/^(?:(?:flowchart|graph)\s+(?:TD|TB|LR|RL|BT)(?:\s|;|$)|sequenceDiagram\b|stateDiagram(?:-v2)?\b|classDiagram\b|erDiagram\b|xychart-beta\b)/i.test(first)) {
    throw new ToolInputError('Supported Mermaid diagrams: flowchart, graph, sequenceDiagram, stateDiagram-v2, classDiagram, erDiagram, xychart-beta');
  }
  // The upstream renderer expects newline-separated statements. Expand standard
  // semicolon separators without touching quoted labels or entity references.
  let result = '', quoted = false;
  for (let i = 0; i < source.length; i++) {
    const char = source[i];
    if (!quoted && source.startsWith('%%', i) && !source.slice(source.lastIndexOf('\n', i - 1) + 1, i).trim()) {
      const newline = source.indexOf('\n', i);
      i = newline < 0 ? source.length : newline;
      result += '\n';
      continue;
    }
    if (char === '"' && source[i - 1] !== '\\') quoted = !quoted;
    if (char === ';' && !quoted && !/(&#?\w+|#\d+)$/.test(result)) result += '\n';
    else result += char;
  }
  if (quoted) throw new ToolInputError('Unterminated quoted Mermaid label');
  if (/^(graph|flowchart)\b/i.test(first)) {
    const stack = [];
    let labelQuote = false;
    for (let i = 0; i < result.length; i++) {
      const char = result[i];
      if (char === '"' && result[i - 1] !== '\\') labelQuote = !labelQuote;
      if (labelQuote) continue;
      if ('[({'.includes(char)) stack.push(char);
      // Mermaid also has asymmetric nodes such as A>Text], with no '[' opener.
      if ('])}'.includes(char) && stack.length && stack.pop() !== {']': '[', ')': '(', '}': '{'}[char]) throw new ToolInputError('Unbalanced flowchart label delimiters');
    }
    if (stack.length) throw new ToolInputError('Unbalanced flowchart label delimiters');
    if (/(?:-->|---|-\.->|==>)\s*$/m.test(result)) throw new ToolInputError('Flowchart edge is missing its target');
  }
  return result;
}

export function createRenderer(resources, {timeoutMs = 15000} = {}) {
  if (!resources) throw new Error('Mermaid runtime resources were not bundled');
  const engine = new vm.Script(resources.engine, {filename: 'beautiful-mermaid.js'});
  const font = Buffer.from(resources.font, 'base64');
  return async (source, {dark = false, width = 1600, signal} = {}) => {
    if (typeof dark !== 'boolean') throw new ToolInputError('dark must be boolean');
    if (!Number.isInteger(width) || width < 320 || width > 2048) throw new ToolInputError('width must be an integer from 320 to 2048');
    source = normalizeSource(source);
    signal?.throwIfAborted();
    const background = dark ? '#18181b' : '#ffffff';
    const context = vm.createContext({Buffer, __source: source, __options: {bg: background, fg: dark ? '#fafafa' : '#27272a',
      font: 'Arimo', interactive: false}, console: {log() {}, warn() {}, error() {}},
      // ELK's synchronous adapter drains its own zero-delay queue. Its optional
      // housekeeping timers must not leave work running after this call.
      setTimeout() {return 0;}, clearTimeout() {}});
    const deadline = Date.now() + timeoutMs;
    const remaining = () => Math.max(1, deadline - Date.now());
    vm.runInContext('globalThis.global = globalThis', context, {timeout: remaining()});
    engine.runInContext(context, {timeout: remaining()});
    const raw = vm.runInContext('MermaidEngine.renderMermaidSVG(__source, __options)', context, {timeout: remaining()});
    signal?.throwIfAborted();
    const candidate = prepareSVG(raw);
    const scale = Math.min(width / candidate.width, 4096 / candidate.height,
      Math.sqrt(8294400 / (candidate.width * candidate.height)), 2);
    rasterReady ??= initWasm(Buffer.from(resources.wasm, 'base64'));
    await rasterReady;
    signal?.throwIfAborted();
    const raster = new Resvg(candidate.svg, {background, fitTo: {mode: 'zoom', value: scale},
      font: {fontBuffers: [font], defaultFontFamily: 'Arimo', sansSerifFamily: 'Arimo', monospaceFamily: 'Arimo'}});
    let image;
    try {
      image = raster.render();
      const png = Buffer.from(image.asPng());
      if (!png.length || png.length > 4 << 20) throw new ToolInputError('Preview exceeds 4 MiB');
      if (image.width > 4096 || image.height > 4096 || image.width * image.height > 8294400) throw new ToolInputError('Preview dimensions exceed host limits');
      signal?.throwIfAborted();
      return {png, width: image.width, height: image.height};
    } finally {image?.free(); raster.free();}
  };
}
