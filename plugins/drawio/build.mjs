import { build } from "esbuild";
import { mkdir, readFile, writeFile } from "node:fs/promises";
await mkdir(new URL("dist/", import.meta.url), { recursive: true });
await build({
  entryPoints: ["plugin.mjs"],
  outfile: "dist/plugin.cjs",
  bundle: true,
  platform: "node",
  format: "cjs",
  target: "node24",
  legalComments: "eof",
});
await build({
  entryPoints: ["editor.mjs"],
  outfile: "dist/editor.js",
  bundle: true,
  platform: "browser",
  format: "iife",
  target: "es2022",
  legalComments: "eof",
});
await build({
  entryPoints: ["engine.mjs"],
  outfile: "dist/engine.mjs",
  bundle: true,
  platform: "node",
  format: "esm",
  target: "node24",
  legalComments: "eof",
});
await build({
  entryPoints: ["layout-worker.mjs"],
  outfile: "dist/layout-worker.js",
  bundle: true,
  platform: "browser",
  format: "iife",
  target: "es2022",
  legalComments: "eof",
});
const notices = [];
for (const name of ["@xmldom/xmldom", "pako"]) {
  const pkg = JSON.parse(
    await readFile("node_modules/" + name + "/package.json", "utf8"),
  );
  notices.push(
    `${name}@${pkg.version}\n` +
      (await readFile("node_modules/" + name + "/LICENSE", "utf8")),
  );
}
notices.push(await readFile("../../plugin-sdk/LICENSE", "utf8"));
notices.push("drawio-c4-layout@0.1.0 document helpers: MIT per package metadata. See document-ORIGIN.md.");
notices.push("c4-autolayout@1.2.0: user-provided internal source (UNLICENSED). See layout-ORIGIN.md.");
await writeFile("dist/THIRD_PARTY_NOTICES.txt", notices.join("\n\n"));
