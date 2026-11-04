import { build } from "esbuild";
import { Resvg, initWasm } from "@resvg/resvg-wasm";
import { mkdir, readFile, writeFile, readdir, stat } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import path from "node:path";
import { loadResources } from "./build-resources.mjs";
import { offlineDOM } from "./offline-dom-build.mjs";

const here = path.dirname(fileURLToPath(import.meta.url));
const resources = await loadResources();
await mkdir(path.join(here, "dist"), { recursive: true });
await build({
  entryPoints: [path.join(here, "plugin.mjs")],
  outfile: path.join(here, "dist/plugin.cjs"),
  bundle: true,
  platform: "node",
  format: "cjs",
  target: "node24",
  legalComments: "eof",
  plugins: [offlineDOM],
  define: { MERMAID_RESOURCES: JSON.stringify(resources) },
});

await initWasm(Buffer.from(resources.wasm, "base64"));
const icon = new Resvg(await readFile(path.join(here, "assets/icon.svg")), {
  fitTo: { mode: "width", value: 256 },
});
const image = icon.render();
try {
  await writeFile(path.join(here, "dist/icon.png"), image.asPng());
} finally {
  image.free();
  icon.free();
}

const notices = [];
async function collect(directory) {
  for (const entry of await readdir(directory, { withFileTypes: true })) {
    if (!entry.isDirectory() || entry.name === ".bin") continue;
    const folder = path.join(directory, entry.name);
    if (entry.name.startsWith("@")) {
      await collect(folder);
      continue;
    }
    const files = await readdir(folder);
    if (files.includes("package.json")) {
      const pkg = JSON.parse(
        await readFile(path.join(folder, "package.json"), "utf8"),
      );
      notices.push(
        `\n===== ${pkg.name}@${pkg.version} (${pkg.license || "See license"}) =====\n`,
      );
      for (const name of files.filter((name) =>
        /^(licen[cs]e|notice|copying)(\.|$)/i.test(name),
      )) {
        if ((await stat(path.join(folder, name))).isFile())
          notices.push(await readFile(path.join(folder, name), "utf8"));
      }
    }
    if (files.includes("node_modules"))
      await collect(path.join(folder, "node_modules"));
  }
}
await collect(path.join(here, "node_modules"));
notices.push(
  "\n===== Plugin icon / source and attribution =====\n" +
    (await readFile(path.join(here, "assets/NOTICE.md"), "utf8")),
);
notices.push(
  "\n===== Arimo / SIL Open Font License =====\n" +
    (await readFile(path.join(here, "assets/fonts/LICENSE.txt"), "utf8")),
);
notices.push(
  "\n===== resvg WASM / MPL-2.0; https://github.com/thx/resvg-js/tree/v2.6.2 =====\n" +
    (await readFile(path.join(here, "assets/resvg-LICENSE.txt"), "utf8")),
);
notices.push(
  "\n===== Plugin SDK / MIT =====\n" +
    (await readFile(path.join(here, "../../plugin-sdk/LICENSE"), "utf8")),
);
notices.push(
  "\n===== Mermaid icon / MIT =====\n" +
    (await readFile(path.join(here, "assets/mermaid-LICENSE.txt"), "utf8")),
);
await writeFile(
  path.join(here, "dist/THIRD_PARTY_NOTICES.txt"),
  notices.join("\n"),
);
