import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";
import { fileURLToPath } from "node:url";
export default defineConfig({
  publicDir: false,
  define: { "process.env.NODE_ENV": JSON.stringify("production") },
  plugins: [vue(), {
    name: "normalize-generated-whitespace",
    generateBundle(_options, bundle) {
      for (const asset of Object.values(bundle)) {
        if (asset.type === "chunk") asset.code = asset.code.replace(/[\t ]+$/gm, "");
      }
    },
  }],
  build: {
    outDir: fileURLToPath(
      new URL("../public/assets/workflow-editor", import.meta.url),
    ),
    emptyOutDir: true,
    lib: {
      entry: fileURLToPath(new URL("./main.js", import.meta.url)),
      formats: ["es"],
      fileName: () => "editor.js",
      cssFileName: "editor",
    },
    rollupOptions: { output: { assetFileNames: "[name][extname]" } },
  },
});
