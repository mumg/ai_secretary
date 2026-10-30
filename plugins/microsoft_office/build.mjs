import {build} from 'esbuild';
import {mkdir,readFile,writeFile,readdir} from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import path from 'node:path';
const here=path.dirname(fileURLToPath(import.meta.url));
await mkdir(path.join(here,'dist'),{recursive:true});
await build({entryPoints:[path.join(here,'plugin.mjs')],outfile:path.join(here,'dist/plugin.cjs'),bundle:true,platform:'node',format:'cjs',target:'node24',legalComments:'eof',minify:false});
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
   for(const name of files.filter(n=>/^(licen[cs]e|notice|copying)(\.|$)/i.test(n))) {
    try {notices.push(`\n===== ${pkg.name}@${pkg.version} / ${name} =====\n`+await readFile(path.join(folder,name),'utf8'));}catch{}
   }
  }
  if(files.includes('node_modules'))await collect(path.join(folder,'node_modules'));
 }
}
await collect(path.join(here,'node_modules'));
await writeFile(path.join(here,'dist/THIRD_PARTY_NOTICES.txt'),notices.sort().join('\n'));
