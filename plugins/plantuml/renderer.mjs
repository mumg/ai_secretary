import {ToolInputError} from '../../plugin-sdk/tools.mjs';
import vm from 'node:vm';
import {DOMImplementation, DOMParser, XMLSerializer} from '@xmldom/xmldom';
import opentype from 'opentype.js';
import {Resvg, initWasm} from '@resvg/resvg-wasm';

export const MAX_SOURCE_LENGTH = 50000;
const MAX_SVG_BYTES = 8 << 20;
const MAX_PNG_BYTES = 4 << 20;
let rasterReady;

function browserDocument(font) {
  const document = new DOMImplementation().createDocument(null, 'html', null);
  const measurements = new Map();
  function measure(text, fontCSS) {
    const size = Number(/([\d.]+)px/.exec(fontCSS)?.[1] || 14);
    const key = `${size}:${text}`;
    if (measurements.has(key)) return measurements.get(key);
    const box = font.getPath(String(text), 0, 0, size).getBoundingBox();
    const result = {
      width: font.getAdvanceWidth(String(text), size),
      actualBoundingBoxAscent: Math.max(0, -box.y1),
      actualBoundingBoxDescent: Math.max(0, box.y2),
      fontBoundingBoxAscent: font.ascender / font.unitsPerEm * size,
      fontBoundingBoxDescent: -font.descender / font.unitsPerEm * size,
    };
    measurements.set(key, result);
    return result;
  }
  const create = document.createElementNS.bind(document);
  document.createElementNS = (namespace, name) => {
    const element = create(namespace, name);
    element.style = {};
    element.getBBox = () => {
      const size = Number(element.getAttribute('font-size') || 14);
      const m = measure(element.textContent, `${size}px Arimo`);
      return {x: 0, y: -m.actualBoundingBoxAscent, width: m.width,
        height: m.actualBoundingBoxAscent + m.actualBoundingBoxDescent};
    };
    return element;
  };
  document.createElement = name => {
    const element = document.createElementNS(null, name);
    if (name === 'canvas') {
      element.getContext = () => ({font: '14px Arimo', measureText(text) {return measure(text, this.font);}});
    }
    return element;
  };
  document.head = document.createElement('head');
  document.body = document.createElement('body');
  document.baseURI = 'https://offline.invalid/';
  document.documentElement.appendChild(document.head);
  document.documentElement.appendChild(document.body);
  return document;
}

function validateSource(source) {
  if (typeof source !== 'string' || !source.trim() || source.length > MAX_SOURCE_LENGTH || source.includes('\0')) {
    throw new ToolInputError(`PlantUML source must contain 1–${MAX_SOURCE_LENGTH} characters`);
  }
  const lines = source.replace(/^\uFEFF/, '').replace(/\r\n?/g, '\n').split('\n');
  if (lines.length > 2000) throw new ToolInputError('PlantUML source exceeds 2000 lines');
  const starts = lines.filter(line => /^\s*@start\w+\b/i.test(line));
  const ends = lines.filter(line => /^\s*@end\w+\b/i.test(line));
  const kind = /^\s*@start(\w+)/i.exec(starts[0] || '')?.[1].toLowerCase();
  if (starts.length !== 1 || ends.length !== 1 || !new RegExp(`^\\s*@end${kind}\\s*$`, 'i').test(ends[0])) {
    throw new ToolInputError('Supply one complete diagram with matching @start… and @end… markers');
  }
  // This offline package deliberately supplies no filesystem or remote includes.
  if (/^\s*!include\w*\b/im.test(source) || /%load_(?:json|yaml|xml|text)\s*\(/i.test(source)) {
    throw new ToolInputError('External includes and data loading are unavailable; supply a self-contained diagram');
  }
  return lines;
}

export function createRenderer(resources, {timeoutMs = 15000} = {}) {
  if (!resources) throw new Error('PlantUML runtime resources were not bundled');
  const fontBytes = Buffer.from(resources.font, 'base64');
  const font = opentype.parse(fontBytes.buffer.slice(fontBytes.byteOffset, fontBytes.byteOffset + fontBytes.byteLength));
  const engine = new vm.Script(resources.engine, {filename: 'plantuml-core.js'});
  const graphics = new vm.Script(resources.graphics, {filename: 'plantuml-viz.js'});
  const libraries = new vm.Script(resources.libraries, {filename: 'plantuml-libraries.js'});

  async function renderSVG(source, {dark = false, signal} = {}) {
    const lines = validateSource(source);
    if (typeof dark !== 'boolean') throw new ToolInputError('dark must be boolean');
    signal?.throwIfAborted();
    return new Promise((resolve, reject) => {
      let settled = false;
      const pending = new Set();
      const deadline = Date.now() + timeoutMs;
      const finish = (error, svg) => {
        if (settled) return;
        settled = true;
        clearTimeout(expiry);
        for (const timer of pending) clearTimeout(timer);
        signal?.removeEventListener('abort', abort);
        if (error) reject(error); else resolve(svg);
      };
      const abort = () => finish(signal.reason || new Error('Rendering cancelled'));
      const expiry = setTimeout(() => finish(new Error('PlantUML rendering timed out')), timeoutMs);
      const context = vm.createContext({
        document: browserDocument(font), DOMParser, XMLSerializer,
        URL, TextDecoder, TextEncoder, atob, btoa, crypto: globalThis.crypto,
        console: {log() {}, info() {}, warn() {}, error() {}},
        setTimeout(callback, delay = 0, ...args) {
          const timer = setTimeout(() => {
            pending.delete(timer);
            if (settled) return;
            context.__callback = callback;
            context.__callbackArgs = args;
            try {run('__callback(...__callbackArgs)');} catch (error) {finish(error);}
          }, Math.min(Math.max(Number(delay) || 0, 0), timeoutMs));
          pending.add(timer);
          return timer;
        },
        clearTimeout(timer) {pending.delete(timer); clearTimeout(timer);},
        PLANTUML_FILE_LOADER(_name, _parent, _ok, fail) {fail('External files are unavailable'); return true;},
        PLANTUML_STDLIB_LOADER(_name, _ok, fail) {fail('This library is not bundled'); return true;},
        __lines: lines, __options: {dark, maxSvgSize: 8192},
        __success: svg => finish(null, svg),
        __failure: message => finish(new ToolInputError(String(message))),
      });
      context.window = context;
      context.self = context;
      function run(script) {
        const remaining = deadline - Date.now();
        if (remaining <= 0) throw new Error('PlantUML rendering timed out');
        return typeof script === 'string'
          ? vm.runInContext(script, context, {timeout: remaining})
          : script.runInContext(context, {timeout: remaining});
      }
      signal?.addEventListener('abort', abort, {once: true});
      try {
        run(graphics);
        run(libraries);
        run(engine);
        // Initialize Graphviz before supplying user source. Otherwise upstream
        // resumes parsing in a Promise callback outside vm's execution timeout.
        Promise.resolve(run('Viz.instance()')).then(viz => {
          if (settled) return;
          context.__plantumlVizInstance = viz;
          try {run('PlantUMLCore.renderToString(__lines, __success, __failure, __options)');}
          catch (error) {finish(error);}
        }, () => finish(new Error('Could not initialize bundled Graphviz')));
      } catch (error) {finish(error);}
    });
  }

  return async (source, {width = 1600, ...options} = {}) => {
    if (!Number.isInteger(width) || width < 320 || width > 2048) throw new ToolInputError('width must be an integer from 320 to 2048');
    const svg = await renderSVG(source, options);
    if (typeof svg !== 'string' || Buffer.byteLength(svg) > MAX_SVG_BYTES) throw new Error('Invalid or oversized PlantUML SVG');
    options.signal?.throwIfAborted();
    const document = new DOMParser().parseFromString(svg, 'image/svg+xml');
    const root = document.documentElement;
    if (root?.localName !== 'svg') throw new Error('PlantUML did not return SVG');
    // The upstream API also reports syntax failures as successful error-picture SVGs.
    const labels = Array.from(root.getElementsByTagName('text'), element => element.textContent);
    const errorLocation = labels.slice(0, 5).join('\n').match(/\[From textarea \(line (\d+)\)\s*\]/);
    if (labels[0]?.startsWith('PlantUML version ') && errorLocation) {
      throw new ToolInputError(`Invalid PlantUML diagram at line ${errorLocation[1]}`);
    }
    const originalWidth = parseFloat(root.getAttribute('width'));
    const originalHeight = parseFloat(root.getAttribute('height'));
    if (![originalWidth, originalHeight].every(n => Number.isFinite(n) && n > 0 && n <= 8192)) throw new ToolInputError('Invalid diagram dimensions');
    // Both dimensions and the decoded pixel count stay within the existing host limits.
    const scale = Math.min(width / originalWidth, 4096 / originalHeight, Math.sqrt(8294400 / (originalWidth * originalHeight)), 2);
    rasterReady ??= initWasm(Buffer.from(resources.wasm, 'base64'));
    await rasterReady;
    const raster = new Resvg(svg, {background: options.dark ? '#181818' : '#ffffff',
      font: {fontBuffers: [fontBytes], defaultFontFamily: 'Arimo', sansSerifFamily: 'Arimo', serifFamily: 'Arimo', monospaceFamily: 'Arimo'},
      fitTo: {mode: 'zoom', value: scale}});
    let image;
    try {
      image = raster.render();
      const png = Buffer.from(image.asPng());
      if (!png.length || png.length > MAX_PNG_BYTES) throw new ToolInputError('Preview exceeds 4 MiB');
      options.signal?.throwIfAborted();
      return {png, width: image.width, height: image.height};
    } finally {image?.free(); raster.free();}
  };
}
