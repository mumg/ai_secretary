import {test} from 'node:test';
import assert from 'node:assert/strict';
import {mkdtemp,readFile,rm} from 'node:fs/promises';
import {randomUUID} from 'node:crypto';
import {tmpdir} from 'node:os';
import path from 'node:path';
import {configureRasterResources,createTextMeasurer} from './raster-runtime.mjs';
import {renderPresentationPreview,presentationLayout,preparePresentationLayout,drawChart,inspectPresentation} from './presentation-preview.mjs';
import {createPptx,readPptx,unpack} from './engine.mjs';
import {handlers} from './plugin.mjs';
configureRasterResources({wasm:(await readFile(new URL('./node_modules/@resvg/resvg-wasm/index_bg.wasm',import.meta.url))).toString('base64'),font:(await readFile(new URL('./assets/fonts/Arimo.ttf',import.meta.url))).toString('base64')});
const spec={filename:'overview.pptx',theme:{font:'Arial',accent:'FF0032'},slides:[{id:'intro',title:'Нейтральный заголовок',notes:'Тестовые заметки',blocks:[{type:'text',text:'A & B < C',x:1,y:2,w:9,h:1},{type:'table',rows:[['A','B'],['1','2']],x:1,y:4,w:8,h:2}]},{id:'body',title:'Второй слайд',blocks:[{type:'text',text:'Кириллица отображается автономно',x:1,y:2,w:9,h:1}]}]};
const bytes=page=>Buffer.from(page.data_base64,'base64');
const asDraft=input=>({...input,slides:input.slides.map(slide=>({notes:'',...slide,blocks:slide.blocks.map(
 ({x,y,w,h,...block})=>({...block,box:[x,y,w,h]}))}))});
test('the same brand image remains visible on every rendered slide',async()=>{
 const logo=await readFile(new URL('../../skills/mts-presentation/assets/brand/mws-logo.png',import.meta.url));
 const slide={blocks:[{type:'image',file_id:'logo',x:11.7,y:.4,w:.9,h:.9}]};
 const input={theme:{image_fit:'contain'},slides:[{id:'first',...slide},{id:'second',...slide}]};
 const result=await renderPresentationPreview(input,async()=>({bytes:logo}));
 assert.deepEqual(bytes(result.pages[0]),bytes(result.pages[1]),'Reusing an image must not drop it on later slides');
});
test('filled text and bullets keep editable backgrounds and matching inset geometry in PNG and PPTX',async()=>{
 for(const type of ['text','bullets']){
  const text='Нейтральный принцип работы',block={type,...(type==='text'?{text}:{items:[text]}),x:1,y:1,w:6,h:1.4,font_size:20,fill:'DADDE2',padding:.2};
  const input={theme:{font:'Arial',min_font_size:20},slides:[{id:'neutral',blocks:[block]}]},before=JSON.stringify(input);
  const rendered=await renderPresentationPreview(input),plain=structuredClone(input);delete plain.slides[0].blocks[0].fill;
  assert.notDeepEqual(bytes(rendered.pages[0]),bytes((await renderPresentationPreview(plain)).pages[0]),'The declared fill must be visible');
  const noPadding=structuredClone(input);noPadding.slides[0].blocks[0].padding=0;
  assert.notDeepEqual(bytes(rendered.pages[0]),bytes((await renderPresentationPreview(noPadding)).pages[0]),'Padding must move the visible text inside the background');
  const pptx=await createPptx(input),xml=Buffer.from(unpack(pptx)['ppt/slides/slide1.xml']).toString();
  assert.match(xml,/<a:solidFill><a:srgbClr val="DADDE2"/);
  for(const side of ['lIns','rIns','tIns','bIns'])assert.match(xml,new RegExp(`${side}="182880"`),'PPTX insets must use the same 0.2 inch padding');
  assert.match(xml,/<a:lnSpc><a:spcPts val="2440"/,'Native line advance must match the shared 20pt × 1.22 layout');
  assert.equal(readPptx(pptx).items[0].blocks[0].text.replace(/^•\s*/u,''),text);
  assert.equal((xml.match(/<p:sp>/g)||[]).length,1,'The callout must remain one editable text object');
  assert.equal(JSON.stringify(input),before);
 }
});
test('padding participates in measured wrapping and reports a usable outer height',async()=>{
 const input={theme:{font:'Arial',min_font_size:20},slides:[{id:'neutral',blocks:[{type:'text',text:'Проверка полноты материала и согласованных условий без потери исходного смысла.',x:1,y:1,w:4,h:.5,font_size:20,fill:'EBEDF2',padding:.15}]}]};
 const [failure]=(await inspectPresentation(input)).errors;
 assert.equal(failure.path,'/slides/0/blocks/0');assert.match(failure.message,/padding/);
 const suggestion=failure.message.match(/h >= ([0-9.]+) in/);assert.ok(suggestion);
 const fixed=structuredClone(input);fixed.slides[0].blocks[0].h=Number(suggestion[1]);
 const padded=presentationLayout({...fixed,slides:[{...fixed.slides[0],blocks:[{...fixed.slides[0].blocks[0],h:5}]}]}).slides[0].blocks[0];
 const unpadded=presentationLayout({...fixed,slides:[{...fixed.slides[0],blocks:[{...fixed.slides[0].blocks[0],padding:0,h:5}]}]}).slides[0].blocks[0];
 assert.ok(padded.lines.length>=unpadded.lines.length);
 assert.equal((await renderPresentationPreview(fixed)).pages.length,1);
 const read=readPptx(await createPptx(fixed));assert.equal(read.items[0].blocks[0].text.replace(/\s+/gu,' '),input.slides[0].blocks[0].text);
 assert.equal(presentationLayout(fixed).slides[0].blocks[0].font_size,20);
});
test('preview rejects invalid fills and padding but draws text even when padding consumes its box',async()=>{
 for(const change of [{fill:'#EBEDF2'},{fill:123456},{padding:-.1},{padding:2},{padding:.3,w:.5},{padding:.3,h:.5}]){
  const input={slides:[{id:'neutral',blocks:[{type:'text',text:'Нейтральный текст',x:1,y:1,w:5,h:2,...change}]}]};
  if(change.w||change.h)assert.equal((await renderPresentationPreview(input)).pages.length,1);
  else await assert.rejects(renderPresentationPreview(input),/fill|padding/);
  await assert.rejects(createPptx(input),/fill|padding/);
 }
});
test('Office contracts expose filled padded text consistently for preview and export',async()=>{
 const tools=JSON.parse(await readFile(new URL('./tools.json',import.meta.url),'utf8'));
 for(const id of ['create_presentation','put_presentation_slide']){
  const {properties}=tools.find(t=>t.id===id).input_schema,slide=properties.slide||properties.slides.items;
  for(const type of ['text','bullets']){
   const block=slide.properties.blocks.items.anyOf.find(b=>b.properties.type.const===type);
   assert.equal(block.properties.fill?.pattern,'^[0-9A-Fa-f]{6}$');
   assert.equal(block.properties.padding?.minimum,0);assert.equal(block.properties.padding?.maximum,1);
  }
 }
});
test('preview chart keeps every series in the supplied theme palette',()=>{
 const svg=drawChart({x:1,y:1,w:10,h:5,chart_type:'bar',series:[{name:'Before',labels:['API'],values:[850]},{name:'After',labels:['API'],values:[180]},{name:'Goal',labels:['API'],values:[150]}]},{accent:'FF0032',foreground:'000000',muted:'EBEDF2',font:'MTS Sans'});
 const colors=[...svg.matchAll(/(?:fill|stroke)="#([A-Fa-f0-9]{6})"/g)].map(match=>match[1].toUpperCase());
 assert.ok(colors.includes('FF0032')&&colors.includes('000000')&&colors.includes('EBEDF2'));
 assert.ok(colors.every(color=>['FF0032','000000','EBEDF2'].includes(color)));
});
test('Office returns raster pages without creating PPTX or changing source input',async t=>{
 const api=handlers(),scopeDirectory=await mkdtemp(path.join(tmpdir(),'office-preview-'));
 t.after(()=>rm(scopeDirectory,{recursive:true,force:true}));
 const execution={stepId:randomUUID(),workspace:{scopeDirectory}};
 const before=JSON.stringify(spec),{resource_id}=await api.create_presentation(asDraft(spec),execution);
 const result=await api.preview_presentation({resource_id},execution);assert.equal(JSON.stringify(spec),before);assert.equal(result.binary_output,undefined);assert.equal(result.preview_output.format,'pages');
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
 const {layout}=await preparePresentationLayout(input);assert.ok(layout.slides[0].blocks[0].lines.length>1);
 const result=await renderPresentationPreview(input,async()=>{});assert.equal(result.pages[0].media_type,'image/png');
 const file=await createPptx(input),read=readPptx(file);assert.equal(read.items[0].blocks[0].text,layout.slides[0].blocks[0].text);assert.match(Buffer.from(unpack(file)['ppt/slides/slide1.xml']).toString(),/anchor="t"/);
});
test('explicit matching title below 28pt replaces automatic heading in PNG and PPTX',async()=>{
 const title='Учебная платформа и интеграции';
 for(const font_size of [18,26,32]){
  const input={filename:'explicit-title.pptx',theme:{font:'Arial',min_font_size:18},slides:[{id:'neutral',title,blocks:[{type:'text',text:'Учебная платформа\nи интеграции',x:.5,y:.4,w:10.5,h:1.3,font_size,bold:true},{type:'text',text:'Учебное содержание',x:.5,y:2,w:10,h:1,font_size:18}]}]};
  const before=JSON.stringify(input),manual=structuredClone(input);delete manual.slides[0].title;
  const {layout}=await preparePresentationLayout(input);
  assert.equal(layout.slides[0].blocks.length,2);assert.ok(layout.slides[0].blocks.every(b=>!b._title));
  const actual=await renderPresentationPreview(input),expected=await renderPresentationPreview(manual);
  assert.deepEqual(bytes(actual.pages[0]),bytes(expected.pages[0]));
  const contents=readPptx(await createPptx(input));
  assert.equal(contents.items[0].blocks.length,2);
  assert.equal(contents.items[0].blocks[0].text,layout.slides[0].blocks[0].text);
  assert.equal(JSON.stringify(input),before);
 }
 const narrow={slides:[{id:'neutral',title:'Платформа',blocks:[{type:'text',text:'Платформа',x:.5,y:.4,w:3,h:1,font_size:18}]}]};
 assert.equal(presentationLayout(narrow).slides[0].blocks.length,1,'A short narrow explicit title must not be duplicated');
 const body={slides:[{id:'neutral',title,blocks:[{type:'text',text:`Описание: ${title}`,x:.5,y:2,w:10,h:1,font_size:26}]}]};
 assert.equal(presentationLayout(body).slides[0].blocks.filter(b=>b._title).length,1,'A heading mentioned inside a longer body must not suppress the heading');
 body.slides[0].blocks[0]={type:'text',text:'Отдельная верхняя подпись',x:.5,y:.4,w:10,h:1,font_size:18};
 assert.equal(presentationLayout(body).slides[0].blocks.filter(b=>b._title).length,1,'An unrelated small caption must not suppress the heading');
});
test('explicit matching title outside the top strip avoids automatic overlap in PNG and PPTX',async()=>{
 for(const placement of [{x:.5,y:1.8,w:10,font_size:44},{x:6.5,y:2,w:6,font_size:26},{x:.5,y:5,w:10,font_size:18}]){
  const input={filename:'positioned-title.pptx',slides:[{id:'goal',title:'Цель',blocks:[{type:'text',text:'Учебный пилот',x:.5,y:.4,w:10,h:.5,font_size:14},{type:'text',text:'Цель',...placement,h:1.2,bold:true},{type:'text',text:'Сократить ручной ввод',x:.5,y:3.5,w:12,h:1.2,font_size:28}]}]};
  const before=JSON.stringify(input),manual=structuredClone(input);delete manual.slides[0].title;
  const layout=presentationLayout(input);assert.equal(layout.slides[0].blocks.length,3);
  assert.ok(layout.slides[0].blocks.every(b=>!b._title));
  const actual=await renderPresentationPreview(input),expected=await renderPresentationPreview(manual);
  assert.deepEqual(bytes(actual.pages[0]),bytes(expected.pages[0]));
  const file=await createPptx(input),read=readPptx(file);
  assert.equal(read.items[0].blocks.length,3);assert.equal(read.items[0].blocks.filter(b=>b.text==='Цель').length,1);
  assert.equal(JSON.stringify(input),before);
 }
});
test('actual bundled font metrics keep Cyrillic text inside its declared box in PNG and PPTX',async()=>{
 const fontBuffers=await Promise.all(['Regular','Bold'].map(name=>readFile(new URL(`../../skills/mts-presentation/assets/fonts/MTSSans-${name}.ttf`,import.meta.url))));
 const input={filename:'font-metrics.pptx',theme:{font:'MTS Sans',fonts:[{file_id:'regular'},{file_id:'bold'}]},slides:[{id:'neutral',blocks:[{type:'text',text:'Искусственный интеллект в корпоративной платформе',x:.55,y:.48,w:11.15,h:.75,font_size:32,bold:true}]}]};
 const load=async id=>({bytes:fontBuffers[id==='regular'?0:1]});
 const measure=await createTextMeasurer('MTS Sans',fontBuffers),old=presentationLayout(input).slides[0].blocks[0];
 assert.ok(old.lines.some(line=>measure(line,true)*old.font_size>old.w*72+1),'Fixture must reproduce the old width underestimation');
 const {layout}=await preparePresentationLayout(input,load),fitted=layout.slides[0].blocks[0];
 assert.ok(fitted.font_size>=28,'Do not solve a heading overflow by making it unreadable');
 assert.ok(fitted.lines.every(line=>measure(line,true)*fitted.font_size<=fitted.w*72+.1));
 const preview=await renderPresentationPreview(input,load);assert.equal(preview.pages.length,1);
 const file=await createPptx(input,load);assert.equal(readPptx(file).items[0].blocks[0].text,fitted.text);
 const slide=Buffer.from(unpack(file)['ppt/slides/slide1.xml']).toString();assert.ok(slide.includes(`sz="${Math.round(fitted.font_size*100)}"`));
 assert.ok(slide.includes('typeface="MTS Sans"'),'Cyrillic runs must not inherit a different script font from the theme');
});
test('preview rejects unsupported images and draws overflowing blocks on the canvas',async()=>{
 await assert.rejects(renderPresentationPreview({slides:[{id:'bad',blocks:[{type:'image',file_id:'outside',x:1,y:1,w:1,h:1}]}]},async()=>({data_base64:Buffer.from('<svg/>').toString('base64')})),/PNG\/JPEG/);
 const input={slides:[{id:'overflow',blocks:[{type:'text',text:'Overflow',x:13,y:7,w:2,h:2}]}]};
 assert.equal((await renderPresentationPreview(input)).pages.length,1);
 assert.match((await inspectPresentation(input)).errors[0].message,/block exceeds .*canvas:/);
});
test('worker keeps PNG bytes outside ordinary model output',async t=>{
 const {runToolWorker}=await import('../../plugin-sdk/tools.mjs');const controller=new AbortController();let completion;
 const root=await mkdtemp(path.join(tmpdir(),'office-worker-preview-'));t.after(()=>rm(root,{recursive:true,force:true}));
 const workspace={root,cache_directory:'cache',scope_directory:'scope',output_directory:'out'};
 const {resource_id}=await handlers().create_presentation(asDraft(spec),{stepId:randomUUID(),workspace:{scopeDirectory:path.join(root,'scope')}});
 await runToolWorker({signal:controller.signal,pollMs:1,handlers:handlers(),transport:{baseUrl:'http://localhost',pluginId:'synthetic_preview',secret:'a'.repeat(64),fetchImpl:async(url,options)=>{
  if(url.endsWith('component-claim'))return {status:200,json:async()=>({step:{id:'step',lease_token:'lease',operation_id:'operation',component:'synthetic_preview:preview_presentation',mode:'live',file_transport:'binary',parameters:{resource_id,slide_number:2},workspace}})};
  completion=JSON.parse(options.body);controller.abort();return {status:200,json:async()=>({accepted:true})};
 }},onError:error=>{throw error;}});
 assert.equal(completion.preview_output.format,'pages');assert.equal(completion.preview_output.pages.length,1);assert.deepEqual(completion.result,{resource_id,draft_revision:1});assert.equal(completion.binary_output,undefined);
});

test('configured font minimum rejects undersized content and never shrinks below the floor',async()=>{
 const input={theme:{font:'Arial',min_font_size:18},slides:[{id:'neutral',blocks:[{type:'bullets',items:['Учебный показатель — 14 дней'],x:1,y:1,w:10,h:2,font_size:16}]}]};
 const before=JSON.stringify(input);
 assert.equal((await renderPresentationPreview(input)).pages.length,1);
 await assert.rejects(createPptx(input),/font_size.*16.*18/);
 assert.equal(JSON.stringify(input),before);
 input.slides[0].blocks[0]={type:'text',text:'Длинный учебный текст '.repeat(20),x:1,y:1,w:1,h:.4,font_size:18};
 assert.equal((await renderPresentationPreview(input)).pages.length,1);
 await assert.rejects(createPptx(input),/does not fit at minimum 18/);
});
test('measured fit diagnostic gives a height that repairs layout for export',async()=>{
 const fonts=await Promise.all(['Regular','Bold'].map(name=>readFile(new URL(`../../skills/mts-presentation/assets/fonts/MTSSans-${name}.ttf`,import.meta.url))));
 const load=async id=>({bytes:fonts[id==='regular'?0:1]});
 const text='Пользователь → Учебный шлюз → Поиск в учебном каталоге → Подготовка контекста → Учебная модель → Ответ пользователю';
 for(const w of [12.1,5.7]){
  const input={filename:'measured-fit.pptx',theme:{font:'MTS Sans',fonts:[{file_id:'regular'},{file_id:'bold'}],min_font_size:18},slides:[{id:'neutral',blocks:[{type:'text',text,x:.6,y:1.5,w,h:.5,font_size:18}]}]},before=JSON.stringify(input);
  const [failure]=(await inspectPresentation(input,load)).errors;
  assert.equal(failure.path,'/slides/0/blocks/0');assert.match(failure.message,/minimum 18pt/);
  const suggestion=failure.message.match(/h >= ([0-9.]+) in/);
  assert.ok(suggestion,'The diagnostic must name h and give a measured usable value');
  const fixed=structuredClone(input);fixed.slides[0].blocks[0].h=Number(suggestion[1]);assert.ok(fixed.slides[0].blocks[0].h>.5);
  const {layout}=await preparePresentationLayout(fixed,load);assert.equal(layout.slides[0].blocks[0].font_size,18);
  assert.equal((await renderPresentationPreview(fixed,load)).pages.length,1);
  const file=await createPptx(fixed,load),extracted=readPptx(file);assert.equal(extracted.items[0].blocks[0].text.replace(/\s+/gu,' ').trim(),text);
  assert.match(Buffer.from(unpack(file)['ppt/slides/slide1.xml']).toString(),/<a:lnSpc><a:spcPts val="2196"/,'Unpadded native text must use the measured 18pt × 1.22 line advance too');
  assert.equal(JSON.stringify(input),before);assert.ok(!failure.message.includes(text),'Diagnostics must not echo source content');
 }
});
test('table fit diagnostic reports whole-table height for the tallest failing cell',async()=>{
 const fonts=await Promise.all(['Regular','Bold'].map(name=>readFile(new URL(`../../skills/mts-presentation/assets/fonts/MTSSans-${name}.ttf`,import.meta.url))));
 const load=async id=>({bytes:fonts[id==='regular'?0:1]});
 const rows=[['Название','Описание'],['Этап','Проверка учебного образца и подготовка материала для обсуждения'],['Итог','Учебная платформа объединяет сбор данных, проверку качества, поиск в каталоге и подготовку полного ответа для пользователя без потери исходных сведений']];
 const input={filename:'table-fit.pptx',theme:{font:'MTS Sans',fonts:[{file_id:'regular'},{file_id:'bold'}],min_font_size:18},slides:[{id:'neutral',blocks:[{type:'table',rows,x:.6,y:1,w:12,h:1.5,font_size:18}]}]};
 const [failure]=(await inspectPresentation(input,load)).errors;
 assert.match(failure.message,/Table text.*table h=1\.50/);assert.match(failure.message,/3 uniform rows/);
 const suggestion=failure.message.match(/h >= ([0-9.]+) in/);assert.ok(suggestion);
 const fixed=structuredClone(input);fixed.slides[0].blocks[0].h=Number(suggestion[1]);assert.ok(fixed.slides[0].blocks[0].h>1.5);
 assert.equal((await renderPresentationPreview(fixed,load)).pages.length,1);
 const file=await createPptx(fixed,load),xml=Buffer.from(unpack(file)['ppt/slides/slide1.xml']).toString();assert.match(xml,/<a:tbl>/);
 const strings=[];const walk=value=>{if(typeof value==='string')strings.push(value.replace(/\s+/gu,' ').trim());else if(value&&typeof value==='object')Object.values(value).forEach(walk);};walk(readPptx(file));
 for(const cell of rows.flat())assert.ok(strings.includes(cell),'A table cell was lost or changed');
 assert.equal(input.slides[0].blocks[0].h,1.5);assert.equal(fixed.slides[0].blocks[0].font_size,18);
 const narrow=structuredClone(input);narrow.slides[0].blocks[0].w=.2;
 assert.equal((await renderPresentationPreview(narrow,load)).pages.length,1);
 assert.match((await inspectPresentation(narrow,load)).errors[0].message,/Table w.*padding/);
});
test('font minimum covers table defaults and distinguishes a page label from body text',async()=>{
 const input={theme:{font:'Arial',min_font_size:18},slides:[{id:'neutral',blocks:[{type:'table',rows:[['Компонент','Средство'],['Сервис','Учебный стек']],x:1,y:1,w:10,h:2},{type:'text',role:'page_number',text:'1',x:12,y:7,w:.4,h:.3,font_size:9}]}]};
 const {layout}=await preparePresentationLayout(input);
 assert.equal(layout.slides[0].blocks[0].font_size,18);assert.equal(layout.slides[0].blocks[1].font_size,9);
 const file=await createPptx(input),xml=Buffer.from(unpack(file)['ppt/slides/slide1.xml']).toString();
 assert.ok(xml.includes('sz="1800"'));assert.ok(!xml.includes('sz="1400"'));
 input.slides[0].blocks[1].text='Мелкий основной текст';
 await assert.rejects(createPptx(input),/page_number requires/);
});
test('contain preserves bitmap proportions consistently in preview and editable PPTX',async()=>{
 const logo=await readFile(new URL('../../skills/mts-presentation/assets/brand/mws-logo.png',import.meta.url));
 const input={theme:{image_fit:'contain'},slides:[{id:'neutral',blocks:[{type:'image',file_id:'logo',x:1,y:1,w:2,h:1}]}]};
 const load=async()=>({bytes:logo});const before=JSON.stringify(input);
 const {layout}=await preparePresentationLayout(input,load),image=layout.slides[0].blocks[0];
 assert.equal(image.x,1.5);assert.equal(image.y,1);assert.equal(image.w,1);assert.equal(image.h,1);assert.equal(JSON.stringify(input),before);
 const preview=await renderPresentationPreview(input,load);
 const manual=await renderPresentationPreview({slides:[{id:'neutral',blocks:[{type:'image',file_id:'logo',x:1.5,y:1,w:1,h:1}]}]},load);
 assert.deepEqual(bytes(preview.pages[0]),bytes(manual.pages[0]));
 const file=await createPptx(input,load),xml=Buffer.from(unpack(file)['ppt/slides/slide1.xml']).toString();
 assert.ok(xml.includes('cx="914400" cy="914400"'));
 input.slides[0].blocks[0].fit='stretch';
 const explicit=(await preparePresentationLayout(input,load)).layout.slides[0].blocks[0];assert.equal(explicit.w,2);assert.equal(explicit.h,1);
 const legacy=(await preparePresentationLayout({...input,theme:{},slides:[{id:'neutral',blocks:[{type:'image',file_id:'logo',x:1,y:1,w:2,h:1}]}]},load)).layout.slides[0].blocks[0];assert.equal(legacy.w,2);assert.equal(legacy.h,1);
});
test('Office owns source page validation for generic raster delivery',async()=>{
 await assert.rejects(renderPresentationPreview({page:3,slides:[{id:'only',blocks:[]}]}),/No such page/);
 await assert.rejects(renderPresentationPreview({slides:[{id:'repeat',blocks:[]},{id:'repeat',blocks:[]}]}),/unique/);
 const result=await renderPresentationPreview({page:2,slides:[{blocks:[]},{blocks:[]}]});
 assert.equal(result.format,'pages');assert.equal(result.pages[0].position,1);assert.equal(result.pages[0].key,'slide-2');
});
test('layout errors name the caller block path, including after an automatic title',async()=>{
 const slide=blocks=>({spec:{slides:[{id:'neutral',title:'Учебный раздел',blocks}]}});
 await assert.rejects(createPptx(slide([{type:'text',text:'Первый',x:1,y:2,w:4,h:1},{type:'text',text:'Второй',x:12,y:2,w:4,h:1}]).spec),/\/slides\/0\/blocks\/1: block exceeds the 13\.333 x 7\.5 in canvas: x\+w=16\.000/);
 await assert.rejects(createPptx(slide([{type:'text',role:'page_number',text:'Страница 3',x:12,y:7,w:.6,h:.3}]).spec),/\/slides\/0\/blocks\/0: role page_number requires/);
 await assert.rejects(createPptx({slides:[{id:'same',blocks:[]},{id:'same',blocks:[]}]}),/\/slides\/1\/id: slide ids must be unique; same is repeated/);
 await assert.rejects(createPptx({slides:[{blocks:[{type:'chart',chart_type:'bar',x:1,y:1,w:6,h:4,series:[{name:'Ряд',labels:['А','Б'],values:[1]}]}]}]}),/\/slides\/0\/blocks\/0: each chart series/);
});
test('PPTX geometry accepts the full schema canvas and reports reduced font sizes',async()=>{
 const report={};
 const text=Array.from({length:6},(_,i)=>`Учебная строка номер ${i+1}`).join('\n');
 await createPptx({theme:{min_font_size:12},slides:[{id:'edge',blocks:[{type:'text',text:'7',role:'page_number',x:13.1,y:7.2,w:.2,h:.3,font_size:9},{type:'text',text,x:1,y:1,w:8,h:1.6,font_size:28}]}]},undefined,report);
 assert.equal(report.font_adjustments.length,1);
 assert.equal(report.font_adjustments[0].path,'/slides/0/blocks/1');
 assert.equal(report.font_adjustments[0].requested_font_size,28);
 assert.ok(report.font_adjustments[0].font_size<28&&report.font_adjustments[0].font_size>=12);
});
test('null table cells render empty instead of the word null',async()=>{
 for(const theme of [{},{min_font_size:14}]){
  const file=await createPptx({theme,slides:[{id:'cells',blocks:[{type:'table',rows:[['Поле','Значение'],['Пусто',null]],x:1,y:1,w:8,h:2}]}]});
  assert.deepEqual(readPptx(file).items[0].blocks.find(b=>b.type==='table').rows[1],['Пусто','']);
 }
});
test('create tools explain a missing output extension instead of concealing it',async()=>{
 await assert.rejects(handlers().save_presentation({resource_id:randomUUID()}),error=>error.name==='ToolInputError'&&/\/filename:.*\.pptx/.test(error.message));
});
test('inspection reports every layout problem with its correction without rendering',async()=>{
 const text=Array.from({length:12},(_,i)=>`Учебный пункт ${i+1}`).join('\n');
 const input={theme:{min_font_size:18},slides:[
  {id:'first',title:'Учебный раздел',blocks:[{type:'text',text:'Подзаголовок',x:.6,y:.4,w:8,h:.6,font_size:24},{type:'text',text,x:.6,y:1.6,w:6,h:1},{type:'text',text:'Выход',x:12,y:2,w:4,h:1}]},
  {id:'second',blocks:[{type:'bullets',items:['Первый','Второй'],x:1,y:1,w:6,h:3},{type:'text',text:'Поверх',x:3,y:2,w:5,h:1},{type:'text',role:'page_number',text:'стр. 2',x:12.5,y:7,w:.5,h:.3},{type:'text',text:'Без координат'}]},
 ]};
 const result=await inspectPresentation(input);
 assert.equal(result.ok,false);assert.equal(result.slides_count,2);
 const paths=result.errors.map(item=>item.path);
 assert.deepEqual(paths,['/slides/0/blocks/1','/slides/0/blocks/2','/slides/1/blocks/2']);
 assert.ok(result.errors[0].required_h>1);assert.equal(typeof result.errors[0].fits_canvas,'boolean');
 assert.match(result.errors[1].message,/x\+w=16\.000/);
 assert.ok(result.warnings.some(item=>item.path==='/slides/0/title'&&/blocks\/0/.test(item.message)));
 assert.ok(result.warnings.some(item=>item.path==='/slides/1/blocks/0'&&item.other_path==='/slides/1/blocks/1'&&/overlap/.test(item.message)));
 assert.ok(result.warnings.some(item=>item.path==='/slides/1/blocks/3'&&/x, y, w, h omitted/.test(item.message)));
 const page=await inspectPresentation({...input,page:2});
 assert.equal(page.page,2);assert.ok(page.errors.every(item=>item.path.startsWith('/slides/1/')));
 assert.equal((await renderPresentationPreview(input)).pages.length,2);
});
test('inspection passes a corrected layout and reports a reduced font with the height that keeps it',async()=>{
 const text=Array.from({length:4},(_,i)=>`Учебная строка ${i+1}`).join('\n');
 const input={theme:{min_font_size:18},slides:[{id:'only',blocks:[{type:'text',text,x:.6,y:1,w:8,h:1.4,font_size:24}]}]};
 const result=await inspectPresentation(input);
 assert.equal(result.ok,true);assert.deepEqual(result.errors,[]);
 const reduced=result.warnings.find(item=>item.path==='/slides/0/blocks/0'&&item.requested_font_size===24);
 assert.ok(reduced&&reduced.font_size<24&&reduced.suggested_h>1.4&&reduced.fits_canvas===true);
 input.slides[0].blocks[0].h=reduced.suggested_h;
 const fixed=await inspectPresentation(input);
 assert.equal(fixed.ok,true);assert.deepEqual(fixed.warnings,[]);
});
test('a PowerPoint draft can be repaired slide by slide and saved once checked',async t=>{
 const api=handlers(),scopeDirectory=await mkdtemp(path.join(tmpdir(),'office-draft-'));
 t.after(()=>rm(scopeDirectory,{recursive:true,force:true}));
 const context={workspace:{scopeDirectory}},execution={...context,stepId:randomUUID()};
 const first={id:'only',notes:'Учебная заметка',blocks:[
  {type:'text',text:'Первый блок',box:[1,1,6,1]},
  {type:'text',text:'Второй блок',box:[2,1,6,1]},
 ]};
 const second={id:'unchanged',title:'Учебный заголовок',notes:'',blocks:[]};
 const draft=await api.create_presentation({slides:[first,second]},execution);
 assert.deepEqual(draft,{resource_id:execution.stepId,status:'draft',slides_count:2,draft_revision:1});
 const {resource_id}=draft,args={resource_id,slide_number:1};
 const get=await api.get_presentation_slide(args,context);
 assert.deepEqual(get.slide,first);
 await assert.rejects(api.get_presentation_slide(args,{workspace:{scopeDirectory:path.join(scopeDirectory,'other')}}),/не найден в текущей сессии/);
 const broken=await api.inspect_presentation_slide(args,context);
 assert.equal(broken.ok,false);
 assert.ok(broken.errors.some(item=>item.other_path==='/slides/0/blocks/1'));
 assert.equal(broken.automatic_patch,undefined);
 const overlappingPreview=await api.preview_presentation(args,context);
 assert.equal(overlappingPreview.preview_output.pages.length,1);
 assert.equal(overlappingPreview.preview_output.pages[0].key,first.id);
 assert.equal(overlappingPreview.preview_output.pages[0].media_type,'image/png');
 assert.equal((await api.inspect_presentation_slide({...args,slide_number:2},context)).ok,true);
 const save={resource_id,filename:'neutral.pptx'};
 await assert.rejects(api.save_presentation(save,context),/inspect_presentation_slide/);
 const corrected=structuredClone(get.slide);
 corrected.blocks[1].box[1]=3;
 const edit={...context,stepId:randomUUID()};
 await api.put_presentation_slide({...args,slide_revision:get.slide_revision,slide:corrected},edit);
 assert.deepEqual((await api.get_presentation_slide({...args,slide_number:2},context)).slide,second);
 await assert.rejects(api.save_presentation(save,context),/inspect_presentation_slide/);
 assert.equal((await api.inspect_presentation_slide(args,context)).ok,true);
 const changed=structuredClone(corrected);
 changed.blocks[1].box[1]=4;
 const latest=await api.get_presentation_slide(args,context);
 await api.put_presentation_slide({...args,slide_revision:latest.slide_revision,slide:changed},{...context,stepId:randomUUID()});
 await api.put_presentation_slide({...args,slide_revision:get.slide_revision,slide:corrected},edit);
 assert.deepEqual((await api.get_presentation_slide(args,context)).slide,changed);
 await assert.rejects(api.save_presentation(save,context),/inspect_presentation_slide/);
 assert.equal((await api.inspect_presentation_slide(args,context)).ok,true);
 const result=await api.save_presentation(save,context);
 const file=readPptx(result.binary_output.bytes);
 assert.equal(file.total,2);
 assert.equal(file.items[0].notes,first.notes);
 assert.deepEqual(file.items[0].blocks.map(block=>block.text),['Первый блок','Второй блок']);
 const preview=await api.preview_presentation({...args,slide_number:2},context);
 assert.equal(preview.preview_output.pages.length,1);
 assert.equal(preview.preview_output.pages[0].position,1);
});

test('parallel draft writes keep distinct slides and reject a stale edit of the same slide',async t=>{
 const api=handlers(),scopeDirectory=await mkdtemp(path.join(tmpdir(),'office-concurrent-draft-'));
 t.after(()=>rm(scopeDirectory,{recursive:true,force:true}));
 const context={workspace:{scopeDirectory}};
 const execution=workspace=>({workspace,stepId:randomUUID()});
 const {resource_id}=await api.create_presentation({slides:[{notes:'',blocks:[]},{notes:'',blocks:[]}]},execution(context.workspace));
 const args=slide_number=>({resource_id,slide_number});
 const original=await Promise.all([1,2].map(number=>api.get_presentation_slide(args(number),context)));
 const {promise:bothReading,resolve:release}=Promise.withResolvers();
 let reads=0;
 const workspace={scopeDirectory,input:()=>({}),read:async()=>{
  if(++reads===2)release();
  await bothReading;
  return Buffer.from('asset');
 }};
 await Promise.all(original.map((slide,index)=>api.put_presentation_slide({...args(slide.slide_number),slide_revision:slide.slide_revision,
  slide:{notes:`Учебная правка ${index+1}`,blocks:[{type:'image',file_id:randomUUID(),box:[1,1,1,1]}]}},execution(workspace))));
 const latest=await Promise.all([1,2].map(number=>api.get_presentation_slide(args(number),context)));
 assert.deepEqual(latest.map(row=>row.slide.notes),['Учебная правка 1','Учебная правка 2']);
 assert.deepEqual(latest.map(row=>row.slide_revision),[2,2]);
 assert.deepEqual(latest.map(row=>row.draft_revision),[3,3]);
 const results=await Promise.allSettled(['Учебная версия A','Учебная версия B'].map(notes=>api.put_presentation_slide({
  ...args(1),slide_revision:latest[0].slide_revision,slide:{notes,blocks:[]},
 },execution(context.workspace))));
 assert.equal(results.filter(row=>row.status==='fulfilled').length,1);
 assert.match(results.find(row=>row.status==='rejected').reason.message,/\/slide_revision: слайд изменён/);
 assert.equal((await api.get_presentation_slide(args(1),context)).slide_revision,3);
 assert.equal((await api.get_presentation_slide(args(2),context)).draft_revision,4);
});
test('inspection page filter cannot approve errors on another slide',async()=>{
 const result=await inspectPresentation({page:1,theme:{min_font_size:18},slides:[
  {id:'first',blocks:[{type:'text',text:'Первый учебный раздел',x:1,y:1,w:8,h:1,font_size:18}]},
  {id:'second',blocks:[{type:'table',rows:[['A','B'],['1','2']],x:1,y:1,w:8,h:2,font_size:14}]},
 ]});
 assert.equal(result.ok,false,'A filtered response must not approve the entire invalid layout');
 assert.equal(result.total_errors,1);assert.deepEqual(result.errors,[]);assert.equal(result.page,1);
});

test('inspection returns a canonical presentation and every automatic adjustment for context',async()=>{
 const spec={theme:{min_font_size:18},slides:[{id:'normalized',title:'Учебный заголовок',notes:'Исходные заметки сохраняются дословно.',blocks:[{type:'text',text:'Учебная строка\nВторая строка\nТретья строка\nЧетвёртая строка',x:.6,y:1.3,w:10,h:1.4,font_size:24}]}]};
 const original=structuredClone(spec),result=await inspectPresentation(spec);
 assert.equal(result.ok,true);
 assert.ok(result.presentation,'inspection must return the presentation actually laid out');
 assert.ok(result.automatic_adjustments.length>0);
 assert.ok(result.automatic_patch.length>0);
 assert.equal(result.presentation.slides[0].notes,spec.slides[0].notes);
 assert.ok(result.presentation.slides[0].blocks[0].font_size<24);
 assert.deepEqual(spec,original,'inspection must not mutate the caller');
 const repeated=await inspectPresentation(result.presentation);
 assert.equal(repeated.ok,true);
 assert.deepEqual(repeated.automatic_patch,[],'normalization must not create an endless context revision loop');
});

test('bold heading height advice preserves the requested size with actual MTS fonts',async()=>{
 const fonts=await Promise.all(['Regular','Bold'].map(name=>readFile(new URL(`../../skills/mts-presentation/assets/fonts/MTSSans-${name}.ttf`,import.meta.url))));
 const load=async id=>({bytes:fonts[id==='regular'?0:1]});
 const input={theme:{font:'MTS Sans',min_font_size:18,fonts:[{file_id:'regular'},{file_id:'bold'}]},slides:[{id:'neutral',blocks:[{type:'text',text:'Архитектура корпоративной ИТ-платформы 2027',x:.6,y:.8,w:9.6,h:1.5,font_size:48,bold:true}]}]};
 const result=await inspectPresentation(input,load);
 const advice=result.warnings.find(item=>item.requested_font_size===48);
 assert.ok(advice?.suggested_h);
 input.slides[0].blocks[0].h=advice.suggested_h;
 const fixed=await inspectPresentation(input,load);
 assert.equal(fixed.presentation.slides[0].blocks[0].font_size,48,'following the suggested height must preserve the requested bold font');
 assert.equal(fixed.automatic_adjustments.some(item=>item.kind==='font_size'),false);
});

test('a theme title line limit rejects tall wrapped titles and accepts wider titles',async()=>{
 const title='Архитектура корпоративной ИТ-платформы 2027';
 const spec={theme:{title_max_lines:2,min_font_size:18},slides:[{id:'cover',notes:title,blocks:[{type:'text',text:title,x:.6,y:.8,w:5,h:5,font_size:48,bold:true}]}]};
 const inspected=await inspectPresentation(spec);
 assert.equal(inspected.ok,false);
 assert.ok(inspected.errors.some(e=>e.path==='/slides/0/blocks/0'&&e.message.includes('title_max_lines=2')));
 assert.equal((await renderPresentationPreview(spec)).pages.length,1);
 await assert.rejects(createPptx(spec),/title_max_lines=2/);
 const unrestricted=structuredClone(spec);delete unrestricted.theme.title_max_lines;
 assert.equal((await inspectPresentation(unrestricted)).ok,true);
 spec.slides[0].blocks[0].w=11;
 assert.equal((await inspectPresentation(spec)).ok,true);
});

test('preview keeps a 32pt cover as drafted and inspection enforces the 48pt minimum',async t=>{
 const spec={theme:{min_font_size:18,cover_title_min_font_size:48},slides:[
  {id:'cover',title:'Учебный пример',blocks:[{type:'text',text:'Учебный пример',x:.6,y:.8,w:10,h:2,font_size:32,bold:true}]},
  {id:'body',title:'Показатели',blocks:[{type:'text',text:'Показатели',x:.6,y:.45,w:10,h:1,font_size:32,bold:true}]}
 ]};
 const rejected=await inspectPresentation(spec);
 assert.equal(rejected.ok,false);
 assert.ok(rejected.errors.some(e=>e.path==='/slides/0/blocks/0'&&e.message.includes('cover_title_min_font_size')));
 await assert.rejects(createPptx(spec),/cover_title_min_font_size/);
 const optional=structuredClone(spec);delete optional.theme.cover_title_min_font_size;
 assert.equal((await inspectPresentation(optional)).ok,true);
 const api=handlers(),scopeDirectory=await mkdtemp(path.join(tmpdir(),'office-cover-preview-'));
 t.after(()=>rm(scopeDirectory,{recursive:true,force:true}));
 const execution={stepId:randomUUID(),workspace:{scopeDirectory}};
 const input=asDraft(spec),{resource_id}=await api.create_presentation(input,execution);
 const args={resource_id,slide_number:1};
 const checked=await api.inspect_presentation_slide(args,execution);
 assert.equal(checked.ok,false);
 assert.equal(checked.errors[0].message,'font_size 32 is below theme.cover_title_min_font_size 48');
 const {preview_output}=await api.preview_presentation(args,execution);
 assert.deepEqual(bytes(preview_output.pages[0]),bytes((await renderPresentationPreview({...optional,page:1})).pages[0]));
 assert.deepEqual((await api.get_presentation_slide(args,execution)).slide,input.slides[0]);
 await assert.rejects(api.save_presentation({resource_id,filename:'neutral.pptx'},execution),/inspect_presentation_slide/);
 spec.slides[0].blocks[0].font_size=48;
 spec.slides[0].blocks[0].h=.2;
 const cramped=await inspectPresentation(spec);
 assert.equal(cramped.ok,false,'fitting must not shrink below the cover minimum');
 spec.slides[0].blocks[0].h=2;
 const accepted=await inspectPresentation(spec);
 assert.equal(accepted.ok,true);
 assert.equal(accepted.presentation.slides[0].blocks[0].font_size,48);
 assert.equal(accepted.presentation.slides[1].blocks[0].font_size,32);
});

test('repeat save and preview use the corrected draft revision under the same name',async t=>{
 const api=handlers(),scopeDirectory=await mkdtemp(path.join(tmpdir(),'office-revision-'));
 t.after(()=>rm(scopeDirectory,{recursive:true,force:true}));
 const operation=()=>({stepId:randomUUID(),workspace:{scopeDirectory}});
 const slide=text=>({notes:'',blocks:[{type:'text',text,box:[1,2,5,1]}]});
 const initial=await api.create_presentation({slides:[slide('Before'),slide('Other')]},operation());
 const {resource_id}=initial;
 for(const slide_number of [1,2])
  assert.equal((await api.inspect_presentation_slide({resource_id,slide_number},operation())).ok,true);
 const oldArgs={resource_id,draft_revision:initial.draft_revision,filename:'same.pptx'};
 const before=await api.save_presentation(oldArgs,operation());
 const oldPreview=await api.preview_presentation({resource_id,draft_revision:initial.draft_revision},operation());
 const operationToReplay=operation();
 const edited=await api.put_presentation_slide({resource_id,slide_number:1,slide_revision:1,slide:slide('After')},operationToReplay);
 assert.equal(edited.draft_revision,initial.draft_revision+1);
 await assert.rejects(api.save_presentation(oldArgs,operation()),/draft_revision/);
 await assert.rejects(api.preview_presentation({resource_id,draft_revision:initial.draft_revision},operation()),/draft_revision/);
 const args={...oldArgs,draft_revision:edited.draft_revision};
 await assert.rejects(api.save_presentation(args,operation()),/inspect_presentation_slide/);
 const check=await api.inspect_presentation_slide({resource_id,slide_number:1},operation());
 assert.equal(check.ok,true);
 assert.equal(check.draft_revision,edited.draft_revision);
 const after=await api.save_presentation(args,operation());
 const preview=await api.preview_presentation({resource_id,draft_revision:check.draft_revision},operation());
 assert.equal(preview.draft_revision,after.draft_revision);
 assert.notDeepEqual(before.binary_output.bytes,after.binary_output.bytes);
 const render=preview.preview_output.pages;
 assert.notEqual(render[0].data_base64,oldPreview.preview_output.pages[0].data_base64);
 assert.equal(render[1].data_base64,oldPreview.preview_output.pages[1].data_base64);
 const content=await api.extract_text({file_id:'saved'},{binaryInputs:{saved:{data_base64:after.binary_output.bytes.toString('base64')}}});
 assert.match(content.text,/After/);
 assert.doesNotMatch(content.text,/Before/);
});
