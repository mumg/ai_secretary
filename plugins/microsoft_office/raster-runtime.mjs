import {Resvg,initWasm} from '@resvg/resvg-wasm';

// Build embeds both resources in the sole permitted entrypoint. The renderer
// never reads host fonts/files or fetches WASM at execution time.
let resources=typeof OFFICE_RASTER_RESOURCES==='undefined'?null:OFFICE_RASTER_RESOURCES;
let ready;
export function configureRasterResources(value){
 if(ready)throw Error('Raster renderer is already initialized');
 resources=value;
}
export async function renderPNG(svg,fontBuffers=[]){
 if(!resources)throw Error('Raster resources were not bundled');
 ready??=initWasm(Buffer.from(resources.wasm,'base64'));
 await ready;
 const renderer=new Resvg(svg,{font:{fontBuffers:[Buffer.from(resources.font,'base64'),...fontBuffers],defaultFontFamily:'Arimo',sansSerifFamily:'Arimo'},fitTo:{mode:'width',value:1280}});
 let rendered;
 try{
  rendered=renderer.render();
  const png=Buffer.from(rendered.asPng());
  if(png.length>4<<20)throw Error('Preview page exceeds 4 MiB');
  return png;
 }finally{rendered?.free();renderer.free();}
}
