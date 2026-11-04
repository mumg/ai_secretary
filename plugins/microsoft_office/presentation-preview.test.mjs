import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {configureRasterResources,createTextMeasurer} from './raster-runtime.mjs';
import {renderPresentationPreview,presentationLayout,preparePresentationLayout,drawChart} from './presentation-preview.mjs';
import {createPptx,readPptx,unpack} from './engine.mjs';
import {handlers} from './plugin.mjs';
configureRasterResources({wasm:(await readFile(new URL('./node_modules/@resvg/resvg-wasm/index_bg.wasm',import.meta.url))).toString('base64'),font:(await readFile(new URL('./assets/fonts/Arimo.ttf',import.meta.url))).toString('base64')});
const spec={filename:'overview.pptx',theme:{font:'Arial',accent:'FF0032'},slides:[{id:'intro',title:'Нейтральный заголовок',notes:'Тестовые заметки',blocks:[{type:'text',text:'A & B < C',x:1,y:2,w:9,h:1},{type:'table',rows:[['A','B'],['1','2']],x:1,y:4,w:8,h:2}]},{id:'body',title:'Второй слайд',blocks:[{type:'text',text:'Кириллица отображается автономно',x:1,y:2,w:9,h:1}]}]};
const bytes=page=>Buffer.from(page.data_base64,'base64');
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
 let failure;await assert.rejects(renderPresentationPreview(input),error=>{failure=error;return true;});
 assert.match(failure.message,/\/slides\/0\/blocks\/0/);assert.match(failure.message,/padding/);
 const suggestion=failure.message.match(/h >= ([0-9.]+) in/);assert.ok(suggestion);
 const fixed=structuredClone(input);fixed.slides[0].blocks[0].h=Number(suggestion[1]);
 const padded=presentationLayout({...fixed,slides:[{...fixed.slides[0],blocks:[{...fixed.slides[0].blocks[0],h:5}]}]}).slides[0].blocks[0];
 const unpadded=presentationLayout({...fixed,slides:[{...fixed.slides[0],blocks:[{...fixed.slides[0].blocks[0],padding:0,h:5}]}]}).slides[0].blocks[0];
 assert.ok(padded.lines.length>=unpadded.lines.length);
 assert.equal((await renderPresentationPreview(fixed)).pages.length,1);
 const read=readPptx(await createPptx(fixed));assert.equal(read.items[0].blocks[0].text.replace(/\s+/gu,' '),input.slides[0].blocks[0].text);
 assert.equal(presentationLayout(fixed).slides[0].blocks[0].font_size,20);
});
test('invalid fills and padding cannot be silently ignored or consume the text area',async()=>{
 for(const change of [{fill:'#EBEDF2'},{fill:123456},{padding:-.1},{padding:2},{padding:.3,w:.5},{padding:.3,h:.5}]){
  const input={slides:[{id:'neutral',blocks:[{type:'text',text:'Нейтральный текст',x:1,y:1,w:5,h:2,...change}]}]};
  await assert.rejects(renderPresentationPreview(input),/fill|padding/);
  await assert.rejects(createPptx(input),/fill|padding/);
 }
});
test('Office contracts expose filled padded text consistently for preview and export',async()=>{
 const tools=JSON.parse(await readFile(new URL('./tools.json',import.meta.url),'utf8'));
 for(const id of ['create_pptx','preview_pptx']){
  const tool=tools.find(t=>t.id===id),schema=tool.context_schema||tool.input_schema;
  for(const type of ['text','bullets']){
   const block=schema.properties.slides.items.properties.blocks.items.anyOf.find(b=>b.properties.type.const===type);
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
test('Office returns raster pages without creating PPTX or changing source input',async()=>{
 const before=JSON.stringify(spec),result=await handlers().preview_pptx(spec,{});assert.equal(JSON.stringify(spec),before);assert.equal(result.binary_output,undefined);assert.equal(result.preview_output.format,'pages');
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
 assert.equal(completion.preview_output.format,'pages');assert.equal(completion.preview_output.pages.length,1);assert.deepEqual(completion.result,{});assert.equal(completion.binary_output,undefined);
});

test('configured font minimum rejects undersized content and never shrinks below the floor',async()=>{
 const input={theme:{font:'Arial',min_font_size:18},slides:[{id:'neutral',blocks:[{type:'bullets',items:['Учебный показатель — 14 дней'],x:1,y:1,w:10,h:2,font_size:16}]}]};
 const before=JSON.stringify(input);
 await assert.rejects(renderPresentationPreview(input),/font_size.*16.*18/);
 await assert.rejects(createPptx(input),/font_size.*16.*18/);
 assert.equal(JSON.stringify(input),before);
 input.slides[0].blocks[0]={type:'text',text:'Длинный учебный текст '.repeat(20),x:1,y:1,w:1,h:.4,font_size:18};
 await assert.rejects(renderPresentationPreview(input),/does not fit at minimum 18/);
 await assert.rejects(createPptx(input),/does not fit at minimum 18/);
});
test('measured fit diagnostic gives a height that repairs PNG and PPTX without guessing',async()=>{
 const fonts=await Promise.all(['Regular','Bold'].map(name=>readFile(new URL(`../../skills/mts-presentation/assets/fonts/MTSSans-${name}.ttf`,import.meta.url))));
 const load=async id=>({bytes:fonts[id==='regular'?0:1]});
 const text='Пользователь → Учебный шлюз → Поиск в учебном каталоге → Подготовка контекста → Учебная модель → Ответ пользователю';
 for(const w of [12.1,5.7]){
  const input={filename:'measured-fit.pptx',theme:{font:'MTS Sans',fonts:[{file_id:'regular'},{file_id:'bold'}],min_font_size:18},slides:[{id:'neutral',blocks:[{type:'text',text,x:.6,y:1.5,w,h:.5,font_size:18}]}]},before=JSON.stringify(input);
  let failure;await assert.rejects(renderPresentationPreview(input,load),error=>{failure=error;return true;});
  assert.match(failure.message,/\/slides\/0\/blocks\/0/);assert.match(failure.message,/minimum 18pt/);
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
 let failure;await assert.rejects(renderPresentationPreview(input,load),error=>{failure=error;return true;});
 assert.match(failure.message,/Table text.*table h=1\.50/);assert.match(failure.message,/3 uniform rows/);
 const suggestion=failure.message.match(/h >= ([0-9.]+) in/);assert.ok(suggestion);
 const fixed=structuredClone(input);fixed.slides[0].blocks[0].h=Number(suggestion[1]);assert.ok(fixed.slides[0].blocks[0].h>1.5);
 assert.equal((await renderPresentationPreview(fixed,load)).pages.length,1);
 const file=await createPptx(fixed,load),xml=Buffer.from(unpack(file)['ppt/slides/slide1.xml']).toString();assert.match(xml,/<a:tbl>/);
 const strings=[];const walk=value=>{if(typeof value==='string')strings.push(value.replace(/\s+/gu,' ').trim());else if(value&&typeof value==='object')Object.values(value).forEach(walk);};walk(readPptx(file));
 for(const cell of rows.flat())assert.ok(strings.includes(cell),'A table cell was lost or changed');
 assert.equal(input.slides[0].blocks[0].h,1.5);assert.equal(fixed.slides[0].blocks[0].font_size,18);
 const narrow=structuredClone(input);narrow.slides[0].blocks[0].w=.2;await assert.rejects(renderPresentationPreview(narrow,load),/Table w.*padding/);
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
