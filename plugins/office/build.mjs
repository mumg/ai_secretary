import {build,version as esbuildVersion} from 'esbuild';
import {createHash} from 'node:crypto';
import {mkdir,readFile,writeFile,readdir,copyFile} from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import path from 'node:path';
import {officeAliases} from './bundle-options.mjs';
const here=path.dirname(fileURLToPath(import.meta.url));
await mkdir(path.join(here,'dist'),{recursive:true});
await copyFile(path.join(here,'node_modules/@resvg/resvg-wasm/index_bg.wasm'),path.join(here,'dist/resvg.wasm'));
await copyFile(path.join(here,'assets/fonts/Arimo.ttf'),path.join(here,'dist/Arimo.ttf'));
const result=await build({absWorkingDir:here,metafile:true,alias:officeAliases,entryPoints:[path.join(here,'plugin.mjs')],outfile:path.join(here,'dist/plugin.cjs'),bundle:true,platform:'node',format:'cjs',target:'node24',legalComments:'eof',minify:false,define:{OFFICE_PACKAGED_RESOURCES:'true'}});
// Node 24 already provides setImmediate. Its old browser polyfill accepts
// string callbacks via new Function and must not enter the server-only bundle.
const forbiddenInputs=Object.keys(result.metafile.inputs).filter(name=>
 /node_modules\/(jszip|bluebird|unzipper|setimmediate)\//.test(name)||name.includes('exceljs/lib/stream/'));
if(forbiddenInputs.length)throw Error('Unused legacy runtimes entered the Office bundle: '+forbiddenInputs.join(', '));
const source=await readFile(path.join(here,'dist/plugin.cjs'),'utf8');
if(/\beval\s*\(|\bnew\s+Function\s*\(/.test(source))
 throw Error('Dynamic string evaluation entered the Office bundle');
const sha256=data=>createHash('sha256').update(data).digest('hex');
const inputs=[];
for(const name of Object.keys(result.metafile.inputs).sort()){
 // esbuild records its synthetic define module as an input too.
 if(name.startsWith('<'))continue;
 inputs.push({path:name,sha256:sha256(await readFile(path.resolve(here,name)))});
}
const resources=[];
for(const name of ['node_modules/@resvg/resvg-wasm/index_bg.wasm','assets/fonts/Arimo.ttf'])
 resources.push({path:name,sha256:sha256(await readFile(path.join(here,name)))});
await writeFile(path.join(here,'dist/build-info.json'),JSON.stringify({
 schema_version:1,node_target:'node24',esbuild:esbuildVersion,
 lock_sha256:sha256(await readFile(path.join(here,'package-lock.json'))),
 bundle_sha256:sha256(source),inputs,resources,
 policy:{zip_engine:'fflate',jszip_runtime:false,legacy_streaming_runtime:false,string_eval:false,string_setImmediate:false},
},null,2)+'\n');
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
