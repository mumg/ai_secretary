import { readFile } from "node:fs/promises";
import path from "node:path";

// Bundle jsdom's fixed stylesheet and remove the unused synchronous XHR worker
// path. Runtime rendering has no resources beyond the signed entrypoint.
export const offlineDOM = {
  name: "offline-jsdom",
  setup(build) {
    build.onLoad(
      { filter: /css-tree[/\\]lib[/\\](data(?:-patch)?|version)\.js$/ },
      async ({ path: filename }) => {
        let contents = await readFile(filename, "utf8");
        if (
          !contents.includes("const require = createRequire(import.meta.url);")
        )
          throw Error("CSS parser JSON loader changed");
        contents = contents
          .replace(/import \{ createRequire \} from 'module';/, "")
          .replace("const require = createRequire(import.meta.url);", "");
        return { contents, loader: "js", resolveDir: path.dirname(filename) };
      },
    );
    build.onLoad(
      {
        filter: /jsdom[/\\]lib[/\\].*(computed-style|XMLHttpRequest-impl)\.js$/,
      },
      async ({ path: filename }) => {
        let contents = await readFile(filename, "utf8");
        if (filename.endsWith("computed-style.js")) {
          const css = await readFile(
            path.resolve(
              path.dirname(filename),
              "../../../browser/default-stylesheet.css",
            ),
            "utf8",
          );
          const pattern =
            /fs\.readFileSync\(\s*path\.resolve\(__dirname, "\.\.\/\.\.\/\.\.\/browser\/default-stylesheet\.css"\),\s*\{ encoding: "utf-8" \}\s*\)/;
          if (!pattern.test(contents))
            throw Error("jsdom stylesheet loader changed");
          contents = contents.replace(pattern, JSON.stringify(css));
        } else {
          const pattern = 'require.resolve("./xhr-sync-worker.js")';
          if (!contents.includes(pattern))
            throw Error("jsdom XHR worker loader changed");
          contents = contents.replace(pattern, "null");
        }
        return { contents, loader: "js", resolveDir: path.dirname(filename) };
      },
    );
  },
};
