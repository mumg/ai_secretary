import {build} from 'esbuild';
import {mkdir,readFile,writeFile,readdir} from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import path from 'node:path';
const here=path.dirname(fileURLToPath(import.meta.url));
await mkdir(path.join(here,'dist'),{recursive:true});
const raster={wasm:(await readFile(path.join(here,'node_modules/@resvg/resvg-wasm/index_bg.wasm'))).toString('base64'),font:(await readFile(path.join(here,'assets/fonts/Arimo.ttf'))).toString('base64')};
await build({entryPoints:[path.join(here,'plugin.mjs')],outfile:path.join(here,'dist/plugin.cjs'),bundle:true,platform:'node',format:'cjs',target:'node24',legalComments:'eof',minify:false,define:{OFFICE_RASTER_RESOURCES:JSON.stringify(raster)}});
// Include licenses of all bundled dependencies, including transitive packages.
const notices=[];
async function collect(dir) {
 for(const entry of await readdir(dir,{withFileTypes:true})) {
  if(!entry.isDirectory()||entry.name==='.bin')continue;
  const folder=path.join(dir,entry.name);
  if(entry.name.startsWith('@')){await collect(folder);continue;}
  const files=await readdir(folder);
  if(files.includes('package.json')) {
   const pkg=JSON.parse(await readFile(path.join(folder,'package.json'),'utf8'));
   notices.push(`\n===== ${pkg.name}@${pkg.version}: ${pkg.license||'See package license'}; ${typeof pkg.repository==='string'?pkg.repository:pkg.repository?.url||''} =====\n`);
   for(const name of files.filter(n=>/^(licen[cs]e|notice|copying)(\.|$)/i.test(n))) {
    try {notices.push(`\n===== ${pkg.name}@${pkg.version} / ${name} =====\n`+await readFile(path.join(folder,name),'utf8'));}catch{}
   }
  }
  if(files.includes('node_modules'))await collect(path.join(folder,'node_modules'));
 }
}
await collect(path.join(here,'node_modules'));
notices.push('\n===== Arimo (bundled fallback font) =====\n'+await readFile(path.join(here,'assets/fonts/LICENSE.txt'),'utf8'));
notices.push('\n===== resvg WASM license; source: https://github.com/thx/resvg-js/tree/v2.6.2 =====\n'+await readFile(path.join(here,'assets/resvg-LICENSE.txt'),'utf8'));
await writeFile(path.join(here,'dist/THIRD_PARTY_NOTICES.txt'),notices.sort().join('\n'));
