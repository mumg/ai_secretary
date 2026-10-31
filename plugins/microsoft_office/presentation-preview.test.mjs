import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {configureRasterResources} from './raster-runtime.mjs';
import {renderPresentationPreview,presentationLayout} from './presentation-preview.mjs';
import {createPptx,readPptx,unpack} from './engine.mjs';
import {handlers} from './plugin.mjs';
configureRasterResources({wasm:(await readFile(new URL('./node_modules/@resvg/resvg-wasm/index_bg.wasm',import.meta.url))).toString('base64'),font:(await readFile(new URL('./assets/fonts/Arimo.ttf',import.meta.url))).toString('base64')});
const spec={filename:'overview.pptx',theme:{font:'Arial',accent:'FF0032'},slides:[{id:'intro',title:'Нейтральный заголовок',notes:'Тестовые заметки',blocks:[{type:'text',text:'A & B < C',x:1,y:2,w:9,h:1},{type:'table',rows:[['A','B'],['1','2']],x:1,y:4,w:8,h:2}]},{id:'body',title:'Второй слайд',blocks:[{type:'text',text:'Кириллица отображается автономно',x:1,y:2,w:9,h:1}]}]};
const bytes=page=>Buffer.from(page.data_base64,'base64');
test('Office returns raster pages without creating PPTX or changing source input',async()=>{
 const before=JSON.stringify(spec),result=await handlers().preview_pptx(spec,{});assert.equal(JSON.stringify(spec),before);assert.equal(result.binary_output,undefined);assert.equal(result.preview_output.format,'slides');
 const page=result.preview_output.pages[0],png=bytes(page);assert.equal(page.key,'intro');assert.equal(page.notes,'Тестовые заметки');assert.equal(page.media_type,'image/png');assert.equal(page.svg,undefined);assert.deepEqual([...png.subarray(0,8)],[137,80,78,71,13,10,26,10]);assert.equal(png.readUInt32BE(16),1280);assert.equal(png.readUInt32BE(20),720);assert.ok(png.length>10000);
});
test('requested page alone is rendered and custom fonts are supplied as bytes',async()=>{
 const font=await readFile(new URL('../../skills/mts-presentation/assets/fonts/MTSSans-Regular.ttf',import.meta.url));
 const input={...spec,page:2,theme:{font:'MTS Sans',fonts:[{file_id:'font'}]}};
 const result=await renderPresentationPreview(input,async()=>({data_base64:font.toString('base64')}));assert.equal(result.pages.length,1);assert.equal(result.pages[0].key,'body');
 const fallback=await renderPresentationPreview({...input,theme:{font:'Arial'}},async()=>{});assert.notDeepEqual(bytes(result.pages[0]),bytes(fallback.pages[0]));
});
test('preview and PPTX preserve shared text layout with editable final objects',async()=>{
 const input={...spec,slides:[{id:'body',blocks:[{type:'text',text:'Нейтральный длинный текст для переноса в ограниченной области макета.',x:1,y:1,w:3,h:2,font_size:22}]}]};
 const layout=presentationLayout(input);assert.ok(layout.slides[0].blocks[0].lines.length>1);
 const result=await renderPresentationPreview(input,async()=>{});assert.equal(result.pages[0].media_type,'image/png');
 const file=await createPptx(input),read=readPptx(file);assert.equal(read.items[0].blocks[0].text,layout.slides[0].blocks[0].text);assert.match(Buffer.from(unpack(file)['ppt/slides/slide1.xml']).toString(),/anchor="t"/);
});
test('preview rejects external images and overflowing blocks',async()=>{
 await assert.rejects(renderPresentationPreview({slides:[{id:'bad',blocks:[{type:'image',file_id:'outside',x:1,y:1,w:1,h:1}]}]},async()=>({data_base64:Buffer.from('<svg/>').toString('base64')})),/PNG\/JPEG/);
 await assert.rejects(renderPresentationPreview({slides:[{id:'bad',blocks:[{type:'text',text:'Overflow',x:13,y:7,w:2,h:2}]}]}),/exceeds canvas/);
});
test('worker keeps PNG bytes outside ordinary model output',async()=>{
 const {runToolWorker}=await import('../../plugin-sdk/tools.mjs');const controller=new AbortController();let completion;
 await runToolWorker({signal:controller.signal,pollMs:1,handlers:handlers(),transport:{baseUrl:'http://localhost',pluginId:'synthetic_preview',secret:'a'.repeat(64),fetchImpl:async(url,options)=>{
  if(url.endsWith('component-claim'))return {status:200,json:async()=>({step:{id:'step',lease_token:'lease',operation_id:'operation',component:'synthetic_preview:preview_pptx',mode:'live',file_transport:'binary',parameters:{...spec,page:2},binary_inputs:{}}})};
  completion=JSON.parse(options.body);controller.abort();return {status:200,json:async()=>({accepted:true})};
 }},onError:error=>{throw error;}});
 assert.equal(completion.preview_output.format,'slides');assert.equal(completion.preview_output.pages.length,1);assert.deepEqual(completion.result,{});assert.equal(completion.binary_output,undefined);
});
