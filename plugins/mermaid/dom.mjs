import { JSDOM, VirtualConsole } from "jsdom";
import opentype from "opentype.js";
import { Resvg } from "@resvg/resvg-wasm";

// The official engine owns parsing and layout. This adapter supplies the DOM
// and local font/SVG geometry measurements normally provided by a browser.
export function browserWindow(fontBytes, checkDeadline) {
  const font = opentype.parse(
    fontBytes.buffer.slice(
      fontBytes.byteOffset,
      fontBytes.byteOffset + fontBytes.byteLength,
    ),
  );
  const dom = new JSDOM("<!doctype html><html><body></body></html>", {
    url: "https://offline.invalid/",
    runScripts: "outside-only",
    virtualConsole: new VirtualConsole(),
  });
  const window = dom.window;
  Object.defineProperty(window.HTMLElement.prototype, "offsetWidth", {
    get() {
      return Number.parseFloat(this.style.width) || 1600;
    },
  });
  Object.defineProperty(window.HTMLElement.prototype, "offsetHeight", {
    get() {
      return Number.parseFloat(this.style.height) || 900;
    },
  });

  const unavailable = () => {
    throw new Error("External resources are unavailable");
  };
  window.fetch = unavailable;
  window.XMLHttpRequest = class {
    constructor() {
      unavailable();
    }
  };
  window.WebSocket = class {
    constructor() {
      unavailable();
    }
  };
  window.EventSource = class {
    constructor() {
      unavailable();
    }
  };
  const fontSize = (element) => {
    if (!element) return 16;
    const value = window.getComputedStyle(element).fontSize || "16px";
    const number = Number.parseFloat(value) || 16;
    if (value.endsWith("px")) return number;
    if (value.endsWith("rem")) return number * 16;
    let parent = element.parentElement;
    while (parent && window.getComputedStyle(parent).fontSize === value)
      parent = parent.parentElement;
    if (value.endsWith("em")) return number * fontSize(parent);
    if (value.endsWith("%")) return (number / 100) * fontSize(parent);
    return number;
  };
  const measure = (text, size) => ({
    width: font.getAdvanceWidth(String(text), size),
    actualBoundingBoxAscent: size * 0.8,
    actualBoundingBoxDescent: size * 0.2,
  });
  window.HTMLCanvasElement.prototype.getContext = function () {
    return {
      font: "16px Arimo",
      measureText(text) {
        return measure(text, Number(/([\d.]+)px/.exec(this.font)?.[1] || 16));
      },
    };
  };
  const textLength = function () {
    checkDeadline();
    return measure(this.textContent, fontSize(this)).width;
  };
  const substringLength = function (start, length) {
    return measure(
      this.textContent.slice(start, start + length),
      fontSize(this),
    ).width;
  };
  const boundingBox = function () {
    checkDeadline();
    const clone = this.cloneNode(true);
    clone.removeAttribute("transform");
    clone.setAttribute("font-family", "Arimo");
    clone.setAttribute("font-size", String(fontSize(this)));
    const originals = [this, ...this.querySelectorAll("*")],
      clones = [clone, ...clone.querySelectorAll("*")];
    originals.forEach((element, index) =>
      clones[index].style?.setProperty("font-size", `${fontSize(element)}px`),
    );
    const svg = this.closest("svg");
    const styles = svg
      ? [...svg.querySelectorAll("style,defs")]
          .map((el) => el.outerHTML)
          .join("")
      : "";
    const renderer = new Resvg(
      `<svg xmlns="http://www.w3.org/2000/svg" width="20000" height="20000">${styles}${clone.outerHTML}</svg>`,
      { font: { fontBuffers: [fontBytes], defaultFontFamily: "Arimo" } },
    );
    try {
      const box = renderer.getBBox();
      if (!box) return { x: 0, y: 0, width: 0, height: 0 };
      try {
        return { x: box.x, y: box.y, width: box.width, height: box.height };
      } finally {
        box.free();
      }
    } finally {
      renderer.free();
    }
  };
  for (const name of [
    "SVGElement",
    "SVGGraphicsElement",
    "SVGTextContentElement",
    "SVGTextElement",
    "SVGTSpanElement",
  ]) {
    const proto = window[name]?.prototype;
    if (proto) {
      proto.getBBox = boundingBox;
      proto.getBoundingClientRect = function () {
        const b = boundingBox.call(this);
        return new window.DOMRect(b.x, b.y, b.width, b.height);
      };
      proto.getComputedTextLength = textLength;
      proto.getSubStringLength = substringLength;
    }
  }
  return { window };
}
