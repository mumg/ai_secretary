import { DOMParser, XMLSerializer } from "@xmldom/xmldom";

// Resolve browser CSS variables and color-mix() before offline rasterization.
// style/paint values so the offline rasterizer gets fixed colors without ever
// treating user labels as CSS, fetching fonts or executing SVG scripts.
export function prepareSVG(svg) {
  if (typeof svg !== "string" || Buffer.byteLength(svg) > 8 << 20)
    throw new RangeError("Invalid or oversized Mermaid SVG");
  const doc = new DOMParser().parseFromString(svg, "image/svg+xml");
  const root = doc.documentElement;
  if (root?.localName !== "svg")
    throw new TypeError("Mermaid did not return SVG");
  const viewBox = (root.getAttribute("viewBox") || "")
    .trim()
    .split(/[ ,]+/)
    .map(Number);
  const width = Number(root.getAttribute("width")) || viewBox[2],
    height = Number(root.getAttribute("height")) || viewBox[3];
  root.setAttribute("width", String(width));
  root.setAttribute("height", String(height));
  if (![width, height].every((n) => Number.isFinite(n) && n > 0 && n <= 20000))
    throw new RangeError(
      "Diagram dimensions are invalid or exceed 20000 pixels",
    );
  const styles = Array.from(root.getElementsByTagName("style"));
  const localResources = (value) => {
    for (const match of value.matchAll(/url\(\s*(['"]?)(.*?)\1\s*\)/gi)) {
      if (!/^#[\w:.-]+$/.test(match[2]))
        throw new TypeError("External SVG resources are unavailable");
    }
    return value;
  };

  const variables = new Map();
  for (const css of [
    root.getAttribute("style") + ";",
    ...styles.map((style) => style.textContent),
  ]) {
    for (const [, name, value] of css.matchAll(/(--[\w-]+)\s*:\s*([^;{}]+);/g))
      variables.set(name, value.trim());
  }
  const hex = (color) =>
    color
      .slice(1)
      .match(/../g)
      .map((value) => parseInt(value, 16));
  function resolve(value) {
    for (let i = 0; i < 48; i++) {
      const previous = value;
      value = value.replace(
        /var\((--[\w-]+)(?:,\s*([^()]*))?\)/g,
        (_match, name, fallback) => {
          const found = variables.get(name) ?? fallback;
          if (found === undefined)
            throw new TypeError(`Unresolved SVG color ${name}`);
          return found;
        },
      );
      value = value.replace(
        /color-mix\(in srgb,\s*(#[0-9a-f]{6})\s+(\d+(?:\.\d+)?)%,\s*(#[0-9a-f]{6})(?:\s+(\d+(?:\.\d+)?)%)?\s*\)/gi,
        (_match, first, weight, second, secondWeight) => {
          const p = Number(weight),
            q = secondWeight === undefined ? 100 - p : Number(secondWeight);
          if (p < 0 || q < 0 || p + q === 0)
            throw new TypeError("Invalid SVG color mixture");
          const a = hex(first),
            b = hex(second);
          return (
            "#" +
            a
              .map((v, index) =>
                Math.round((v * p + b[index] * q) / (p + q))
                  .toString(16)
                  .padStart(2, "0"),
              )
              .join("")
          );
        },
      );
      if (value === previous) break;
    }
    if (/var\(|color-mix\(/.test(value))
      throw new TypeError("Unsupported SVG color expression");
    return value;
  }
  for (const style of styles) {
    const css = style.textContent
      .replace(/@import\s+url\([^;]+;/g, "")
      .replace(/--[\w-]+\s*:[^;{}]+;/g, "");
    style.textContent = resolve(localResources(css));
  }
  root.removeAttribute("style");
  for (const element of [root, ...Array.from(root.getElementsByTagName("*"))]) {
    if (["script", "foreignObject", "image", "a"].includes(element.localName))
      throw new TypeError("Active or external SVG content is unavailable");
    for (const attribute of Array.from(element.attributes || [])) {
      if (
        /^on/i.test(attribute.name) ||
        (["href", "xlink:href"].includes(attribute.name) &&
          !/^#[\w:.-]+$/.test(attribute.value))
      )
        throw new TypeError("SVG links and event handlers are unavailable");
      if (
        ["fill", "stroke", "color", "style", "stop-color"].includes(
          attribute.name,
        )
      ) {
        element.setAttribute(
          attribute.name,
          resolve(localResources(attribute.value)),
        );
      }
    }
  }
  if (!root.getElementsByTagName("text").length)
    throw new SyntaxError("Diagram contains no renderable content");
  return { svg: new XMLSerializer().serializeToString(doc), width, height };
}
