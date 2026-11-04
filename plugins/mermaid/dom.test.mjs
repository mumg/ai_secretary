import { test } from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { browserWindow } from "./dom.mjs";

test("nested C4 text with relative font size has finite realistic widths", async () => {
  const font = await readFile(
    new URL("assets/fonts/Arimo.ttf", import.meta.url),
  );
  const { window } = browserWindow(font, () => {});
  try {
    const ns = "http://www.w3.org/2000/svg";
    const svg = window.document.createElementNS(ns, "svg");
    svg.style.fontSize = "16px";
    window.document.body.append(svg);
    const group = window.document.createElementNS(ns, "g");
    group.style.fontSize = "0.75em";
    svg.append(group);
    const text = window.document.createElementNS(ns, "text");
    group.append(text);
    const span = window.document.createElementNS(ns, "tspan");
    text.append(span);
    span.textContent = "[Container: HTTP]";
    const width = span.getComputedTextLength();
    assert.ok(
      Number.isFinite(width) && width > 80 && width < 120,
      `Invalid label width: ${width}`,
    );
    group.style.fontSize = "75%";
    assert.equal(span.getComputedTextLength(), width);
    group.style.fontSize = "0.75rem";
    assert.equal(span.getComputedTextLength(), width);
  } finally {
    window.close();
  }
});
