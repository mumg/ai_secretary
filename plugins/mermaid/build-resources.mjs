import { build } from "esbuild";
import { readFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";

export async function loadResources() {
  const here = fileURLToPath(new URL(".", import.meta.url));
  const engine = await build({
    stdin: {
      contents: 'export {default as mermaid} from "mermaid";',
      resolveDir: here,
    },
    write: false,
    bundle: true,
    platform: "browser",
    format: "iife",
    globalName: "MermaidEngine",
    target: "es2016",
    minify: true,
    legalComments: "eof",
  });
  const [wasm, font] = await Promise.all([
    readFile(
      new URL("node_modules/@resvg/resvg-wasm/index_bg.wasm", import.meta.url),
    ),
    readFile(new URL("assets/fonts/Arimo.ttf", import.meta.url)),
  ]);
  return {
    engine: engine.outputFiles[0].text,
    wasm: wasm.toString("base64"),
    font: font.toString("base64"),
  };
}
