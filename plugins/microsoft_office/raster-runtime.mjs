import {Resvg,initWasm} from '@resvg/resvg-wasm';

// Build embeds both resources in the sole permitted entrypoint. The renderer
// never reads host fonts/files or fetches WASM at execution time.
let resources=typeof OFFICE_RASTER_RESOURCES==='undefined'?null:OFFICE_RASTER_RESOURCES;
let ready;
const xml=value=>String(value??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&apos;'}[c]));
async function initialize(){
 if(!resources)throw Error('Raster resources were not bundled');
 ready??=initWasm(Buffer.from(resources.wasm,'base64'));
 await ready;
}
function fonts(fontBuffers){return {fontBuffers:[Buffer.from(resources.font,'base64'),...fontBuffers],defaultFontFamily:'Arimo',sansSerifFamily:'Arimo'};}
export function configureRasterResources(value){
 if(ready)throw Error('Raster renderer is already initialized');
 resources=value;
}
export async function renderPNG(svg,fontBuffers=[]){
 await initialize();
 const renderer=new Resvg(svg,{font:fonts(fontBuffers),fitTo:{mode:'width',value:1280}});
 let rendered;
 try{
  rendered=renderer.render();
  const png=Buffer.from(rendered.asPng());
  if(png.length>4<<20)throw Error('Preview page exceeds 4 MiB');
  return png;
 }finally{rendered?.free();renderer.free();}
}

// Shape final candidate lines with the same font engine as PNG rendering.
// No raster surface is allocated, and repeated line measurements are cached.
export async function createTextMeasurer(fontFamily='Arimo',fontBuffers=[]){
 // Standalone Office readers/builders can be used without bundled raster
 // resources. Packaged plugin workers always have them embedded.
 if(!resources)return undefined;
 await initialize();
 const cache=new Map(),font=fonts(fontBuffers);
 return (text,bold=false)=>{
  if(!text)return 0;
  const key=JSON.stringify([text,bold]);if(cache.has(key))return cache.get(key);
  const renderer=new Resvg(`<svg xmlns="http://www.w3.org/2000/svg" width="10000000" height="400"><text x="0" y="200" font-family="${xml(fontFamily)}" font-weight="${bold?'700':'400'}" font-size="100">${xml(text)}</text></svg>`,{font});
  let box;
  try{
   box=renderer.innerBBox();
   const width=box?Math.max(box.width,box.x+box.width)/100:0;
   cache.set(key,width);return width;
  }finally{box?.free();renderer.free();}
 };
}
