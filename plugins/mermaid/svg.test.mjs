import { test } from "node:test";
import assert from "node:assert/strict";
import { prepareSVG } from "./svg.mjs";

test("raster adapter resolves nested color variables and strips web-font imports", () => {
  const result = prepareSVG(
    '<svg xmlns="http://www.w3.org/2000/svg" width="200" height="100" style="--bg:#ffffff;--fg:#000000"><style>@import url(https://example.invalid/font); svg {--_line:color-mix(in srgb,var(--fg) 50%,var(--bg));} text {fill:var(--fg);}</style><text fill="var(--_line)" x="5" y="20">var(--literal-label)</text></svg>',
  );
  assert.ok(result.svg.includes('fill="#808080"'));
  assert.ok(result.svg.includes("var(--literal-label)"));
  assert.ok(
    !result.svg.includes("@import") && !result.svg.includes("color-mix("),
  );
});

test("unsafe content, absent colors and enormous SVG geometry fail before raster allocation", () => {
  for (const body of [
    "<script>example()</script>",
    '<image href="file:///private/example.png"/>',
    '<a href="https://example.invalid"><text>Link</text></a>',
    '<text onclick="example()">Text</text>',
    '<text fill="url(https://example.invalid/paint)">Text</text>',
    '<use href="file:///private/example.svg#node"/>',
    '<text fill="var(--missing)">Text</text>',
  ]) {
    assert.throws(() =>
      prepareSVG(
        `<svg xmlns="http://www.w3.org/2000/svg" width="200" height="100">${body}</svg>`,
      ),
    );
  }
  assert.throws(
    () =>
      prepareSVG(
        '<svg width="100000" height="100000"><text>Example</text></svg>',
      ),
    /dimensions/,
  );
});

test("official Mermaid percentage geometry and local SVG references remain renderable", () => {
  const result = prepareSVG(
    '<svg xmlns="http://www.w3.org/2000/svg" width="100%" viewBox="0 0 240 120"><defs><text id="label">Пример</text></defs><use href="#label"/></svg>',
  );
  assert.equal(result.width, 240);
  assert.equal(result.height, 120);
  assert.match(result.svg, /href="#label"/);
});
