import { ToolInputError } from "../../plugin-sdk/tools.mjs";
import vm from "node:vm";
import { Resvg, initWasm } from "@resvg/resvg-wasm";
import { prepareSVG } from "./svg.mjs";
import { browserWindow } from "./dom.mjs";

export const MAX_SOURCE_LENGTH = 50000;
let rasterReady;

function normalizeSource(source) {
  if (
    typeof source !== "string" ||
    !source.trim() ||
    source.length > MAX_SOURCE_LENGTH ||
    source.includes("\0")
  ) {
    throw new ToolInputError(
      `Mermaid source must contain 1–${MAX_SOURCE_LENGTH} characters`,
    );
  }
  source = source
    .replace(/^\uFEFF/, "")
    .replace(/\r\n?/g, "\n")
    .trim();
  const fence = /^```(?:mermaid)?\s*\n([\s\S]*?)\n```\s*$/i.exec(source);
  if (fence) source = fence[1];
  if (source.split("\n").length > 2000)
    throw new ToolInputError("Mermaid source exceeds 2000 lines");
  if (/^\s*(?:%%\{|---\s*$|click\s)/m.test(source))
    throw new ToolInputError(
      "Configuration directives, frontmatter and click handlers are unavailable",
    );
  return source;
}

export function createRenderer(resources, { timeoutMs = 15000 } = {}) {
  if (!resources) throw new Error("Mermaid runtime resources were not bundled");
  const engine = new vm.Script(resources.engine, { filename: "mermaid.js" });
  const font = Buffer.from(resources.font, "base64");
  return async (source, { dark = false, width = 1600, signal } = {}) => {
    if (typeof dark !== "boolean")
      throw new ToolInputError("dark must be boolean");
    if (!Number.isInteger(width) || width < 320 || width > 2048)
      throw new ToolInputError("width must be an integer from 320 to 2048");
    source = normalizeSource(source);
    signal?.throwIfAborted();
    const background = dark ? "#18181b" : "#ffffff";
    rasterReady ??= initWasm(Buffer.from(resources.wasm, "base64"));
    await rasterReady;
    const deadline = Date.now() + timeoutMs;
    const remaining = () => {
      if (Date.now() >= deadline)
        throw new Error("Mermaid rendering timed out");
      return Math.max(1, deadline - Date.now());
    };
    const { window } = browserWindow(font, remaining);
    const domTypes = Object.fromEntries(
      Object.getOwnPropertyNames(window)
        .filter((name) =>
          /^(HTML|SVG|DOM|CSS)|^(Node|Element|Document|Text|Comment|Event|XMLSerializer|DOMParser|MutationObserver)$/.test(
            name,
          ),
        )
        .map((name) => [name, window[name]]),
    );
    const context = vm.createContext({
      ...domTypes,
      window,
      document: window.document,
      navigator: window.navigator,
      URL,
      TextEncoder,
      TextDecoder,
      atob,
      btoa,
      structuredClone,
      setTimeout,
      clearTimeout,
      performance,
      screen: { availWidth: 1600, availHeight: 900, width: 1600, height: 900 },
      getComputedStyle: window.getComputedStyle.bind(window),
    });
    context.__source = source;
    context.__options = {
      startOnLoad: false,
      securityLevel: "strict",
      htmlLabels: false,
      theme: dark ? "dark" : "default",
      fontFamily: "Arimo",
      flowchart: { htmlLabels: false },
      journey: { textPlacement: "tspan" },
      deterministicIds: true,
      deterministicIDSeed: "secretary-mermaid",
      maxTextSize: MAX_SOURCE_LENGTH,
    };
    context.console = {
      log() {},
      warn() {},
      error() {},
      info() {},
      debug() {},
    };
    let raw,
      renderError,
      settled = false,
      active = true;
    const timers = new Set();
    const invoke = (callback, args) => {
      if (!active || settled) return;
      context.__callback = callback;
      context.__callbackArgs = args;
      try {
        return vm.runInContext("__callback(...__callbackArgs)", context, {
          timeout: remaining(),
        });
      } catch (error) {
        renderError = error;
        settled = true;
      } finally {
        delete context.__callback;
        delete context.__callbackArgs;
      }
    };
    const wrap = (callback) =>
      typeof callback === "function"
        ? (...args) => invoke(callback, args)
        : callback;
    class RenderPromise extends Promise {
      then(resolve, reject) {
        return super.then(wrap(resolve), wrap(reject));
      }
    }
    context.Promise = RenderPromise;
    context.setTimeout = (callback, delay = 0, ...args) => {
      if (typeof callback !== "function")
        throw new Error("String timers are unavailable");
      const timer = setTimeout(
        () => {
          timers.delete(timer);
          invoke(callback, args);
        },
        Math.min(Math.max(Number(delay) || 0, 0), timeoutMs),
      );
      timers.add(timer);
      return timer;
    };
    context.clearTimeout = (timer) => {
      timers.delete(timer);
      clearTimeout(timer);
    };
    window.setTimeout = context.setTimeout;
    window.clearTimeout = context.clearTimeout;
    context.__done = (result) => {
      raw = result.svg;
      settled = true;
    };
    context.__failed = (error) => {
      renderError = error;
      settled = true;
    };
    try {
      engine.runInContext(context, { timeout: remaining() });
      vm.runInContext(
        'MermaidEngine.mermaid.initialize(__options);MermaidEngine.mermaid.render("secretary-diagram",__source).then(__done,__failed)',
        context,
        { timeout: remaining() },
      );
      while (!settled) {
        signal?.throwIfAborted();
        remaining();
        await new Promise((resolve) => setTimeout(resolve, 1));
        vm.runInContext("", context, { timeout: remaining() });
      }
      if (renderError) throw renderError;
    } finally {
      active = false;
      for (const timer of timers) clearTimeout(timer);
      window.close();
    }
    signal?.throwIfAborted();
    const candidate = prepareSVG(raw);
    const scale = Math.min(
      width / candidate.width,
      4096 / candidate.height,
      Math.sqrt(8294400 / (candidate.width * candidate.height)),
      2,
    );
    rasterReady ??= initWasm(Buffer.from(resources.wasm, "base64"));
    await rasterReady;
    signal?.throwIfAborted();
    const raster = new Resvg(candidate.svg, {
      background,
      fitTo: { mode: "zoom", value: scale },
      font: {
        fontBuffers: [font],
        defaultFontFamily: "Arimo",
        sansSerifFamily: "Arimo",
        monospaceFamily: "Arimo",
      },
    });
    let image;
    try {
      image = raster.render();
      const png = Buffer.from(image.asPng());
      if (!png.length || png.length > 4 << 20)
        throw new ToolInputError("Preview exceeds 4 MiB");
      if (
        image.width > 4096 ||
        image.height > 4096 ||
        image.width * image.height > 8294400
      )
        throw new ToolInputError("Preview dimensions exceed host limits");
      signal?.throwIfAborted();
      return { png, width: image.width, height: image.height };
    } finally {
      image?.free();
      raster.free();
    }
  };
}
