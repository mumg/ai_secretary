import {readFile} from 'node:fs/promises';
import {transform} from 'esbuild';

// Build/test helper only. Runtime resources are embedded in the entrypoint.
export async function loadResources() {
  const read = name => readFile(new URL(name, import.meta.url));
  const [engine, graphics, themes, icons, emoji, wasm, font] = await Promise.all([
    read('node_modules/@plantuml/core/plantuml.js'), read('node_modules/@plantuml/core/viz-global.js'),
    read('node_modules/@plantuml/core/themes.js'), read('node_modules/@plantuml/core/openiconic.js'),
    read('node_modules/@plantuml/core/emoji.js'), read('node_modules/@resvg/resvg-wasm/index_bg.wasm'),
    read('assets/fonts/Arimo.ttf'),
  ]);
  const compiled = await transform(engine.toString(), {format: 'iife', globalName: 'PlantUMLCore', target: 'es2022', minify: true});
  const loaded = ['themes.js', 'openiconic.js', 'emoji.js'].map(name => `${JSON.stringify(name)}:{state:'loaded'}`).join(',');
  return {engine: compiled.code, graphics: graphics.toString(),
    libraries: `${themes}\n${icons}\n${emoji}\nglobalThis.__pl_script_state={${loaded}};`,
    wasm: wasm.toString('base64'), font: font.toString('base64')};
}
