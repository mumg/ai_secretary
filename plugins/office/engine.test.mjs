import {test} from 'node:test';
import assert from 'node:assert/strict';
import {zipSync,strToU8} from 'fflate';
import {XMLParser} from 'fast-xml-parser';
import {createDocx,createXlsx,createPptx,readDocx,readXlsx,readPptx,inspectFile,extractImage,unpack,extractText} from './engine.mjs';
const png=Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jQ1sAAAAASUVORK5CYII=','base64');
const asset=async()=>({data_base64:png.toString('base64')});

test('PPTX notes preserve the full source facts while visible text is brief',async()=>{
 const source='План модернизации на 2032 год.\n\n'+Array.from({length:50},(_,i)=>`Исходный пункт ${i+1}: проверка границ, маршрутов и конфигураций.`).join('\n')+'\n\n| Показатель | До | После |\n| Отклик | 850 мс | 180 мс |\nПримечание: демонстрационные данные.';
 const file=await createPptx({slides:[{title:'Нейтральный план',blocks:[{type:'text',text:'Один краткий вывод',font_size:24}],notes:source}]},asset);
 const result=readPptx(file);
 assert.equal(result.items[0].notes,source);
 assert.ok(!result.items[0].blocks.some(block=>String(block.text||'').includes('Исходный пункт 50')));
});

test('PPTX chart uses the supplied theme palette',async()=>{
 const file=await createPptx({theme:{accent:'FF0032',foreground:'000000',muted:'333333'},slides:[{blocks:[{type:'chart',chart_type:'bar',series:[{name:'Before',labels:['API'],values:[850]},{name:'After',labels:['API'],values:[180]}],x:1,y:1,w:10,h:5}]}]},asset);
 const charts=Object.entries(unpack(file)).filter(([name])=>/^ppt\/charts\/chart\d+\.xml$/.test(name));
 assert.equal(charts.length,1);
 const colors=[...Buffer.from(charts[0][1]).toString().matchAll(/<a:srgbClr val="([A-Fa-f0-9]+)"/g)].map(m=>m[1].toUpperCase());
 assert.ok(colors.includes('FF0032'));
 assert.ok(colors.every(c=>['FF0032','000000','333333','FFFFFF'].includes(c)),colors.join(','));
});

test('DOCX preserves headings, paragraphs, Unicode, lists, tables and images',async()=>{
 const doc=await createDocx({title:'Synthetic document',blocks:[{type:'heading',text:'Нейтральный документ'},{type:'paragraph',text:'A & B < C'},{type:'list',text:'First item'},{type:'table',rows:[['Column A','Column B'],['Alpha','42']]},{type:'image',file_id:'synthetic-image',width:120,height:120}]},asset);
 assert.equal(inspectFile(doc).format,'docx');
 const read=readDocx(doc);
 assert.equal(read.items[0].text,'Нейтральный документ');
 assert.equal(read.items[1].text,'A & B < C');
 assert.equal(read.items[2].list,true);
 assert.deepEqual(read.items[3].rows,[['Column A','Column B'],['Alpha','42']]);
 assert.equal(read.images.length,1);
 assert.deepEqual(extractImage(doc,read.images[0].part),png);
 assert.equal(readDocx(doc,{offset:1,limit:1}).next_offset,2);
});
test('XLSX preserves types, formulas, known cached values and formats without claiming recalculation',async()=>{
 const file=await createXlsx({sheets:[{name:'Synthetic sheet',header:true,freeze_header:true,widths:[24,18],rows:[['Name','Value'],['Alpha',3],['Total',{formula:'SUM(B2:B2)',result:3}],['Uncached',{formula:'B2*2'}]],formats:[{cell:'B2',number_format:'0.00'}]}]});
 assert.equal(inspectFile(file).format,'xlsx');
 const read=await readXlsx(file,{start_row:2,row_count:3});
 assert.equal(read.formulas_recalculated,false);
 assert.equal(read.rows[0].cells[1].value,3);
 assert.equal(read.rows[0].cells[1].number_format,'0.00');
 assert.equal(read.rows[1].cells[1].formula,'SUM(B2:B2)');
 assert.equal(read.rows[1].cells[1].cached_result,3);
 assert.equal(read.rows[2].cells[1].cached_result,null);
 assert.equal((await readXlsx(file,{row_count:2})).next_row,3);
 await assert.rejects(createXlsx({sheets:[{name:'Sheet',rows:[[{formula:'WEBSERVICE("https://example.test")'}]]}]}),/External formulas/);
});
test('PPTX round trip has editable text/table/chart and speaker notes',async()=>{
 const file=await createPptx({title:'Synthetic deck',slides:[{title:'Synthetic title',notes:'Speaker notes',blocks:[{type:'text',text:'Opening text',x:.6,y:1.4,w:6,h:1},{type:'table',rows:[['A','B'],['C','D']],x:.6,y:3,w:6,h:2},{type:'image',file_id:'synthetic-image',x:8,y:1.4,w:2,h:2}]},{title:'Chart',blocks:[{type:'chart',chart_type:'bar',series:[{name:'Count',labels:['A','B'],values:[1,2]}],x:1,y:1.5,w:10,h:5}]}]},asset);
 assert.equal(inspectFile(file).format,'pptx');
 const read=readPptx(file);
 assert.equal(read.total,2);
 assert.deepEqual(read.items[1].blocks.find(b=>b.type==='chart').series[0].values,[1,2]);
 assert.ok(read.items[0].blocks.some(b=>b.type==='text'&&b.text==='Opening text'));
 assert.equal(read.items[0].notes,'Speaker notes');
 assert.deepEqual(read.items[0].blocks.find(b=>b.type==='table').rows,[['A','B'],['C','D']]);
 const files=unpack(file);
 assert.ok(Object.keys(files).some(n=>n.startsWith('ppt/charts/chart')&&n.endsWith('.xml')));
 for(const [name,data] of Object.entries(files).filter(([n])=>n.endsWith('.xml')))assert.doesNotThrow(()=>new XMLParser().parse(Buffer.from(data).toString()),name);
});
test('Office readers reject traversal, duplicate names, XML entities, huge declared entries and macros',()=>{
 const valid=()=>zipSync({'[Content_Types].xml':strToU8('<Types/>'),'word/document.xml':strToU8('<w:document xmlns:w="urn:test"><w:body/></w:document>')});
 assert.throws(()=>unpack(zipSync({'[Content_Types].xml':strToU8('<Types/>'),'../escape':strToU8('x')})),/Unsafe ZIP path/);
 assert.throws(()=>unpack(zipSync({'[Content_Types].xml':strToU8('<!DOCTYPE t [<!ENTITY a SYSTEM "file:///private">]><t>&a;</t>')})),/Unsafe or invalid XML/);
 assert.throws(()=>unpack(zipSync({'[Content_Types].xml':strToU8('<Types/>'),'word/vbaProject.bin':new Uint8Array([1])})),/executable/);
 const big=Buffer.from(valid());const directory=big.indexOf(Buffer.from([0x50,0x4b,0x01,0x02]));big.writeUInt32LE(1024*1024*1024,directory+24);
 assert.throws(()=>unpack(big),/Unsafe ZIP expansion/);
 assert.throws(()=>unpack(new Uint8Array(100)),/ZIP directory missing/);
});
test('PPTX rejects blocks outside slide bounds and external images',async()=>{
 await assert.rejects(createPptx({slides:[{blocks:[{type:'text',text:'Overflow',x:13,y:7,w:2,h:2}]}]}),/exceeds.*canvas/);
 await assert.rejects(createDocx({blocks:[{type:'image',file_id:'external'}]},async()=>({data_base64:Buffer.from('not an image').toString('base64')})),/PNG\/JPEG/);
});

test('RAG extraction covers all document blocks, workbook sheets, slides and notes',async()=>{
 const doc=await createDocx({blocks:Array.from({length:120},(_,i)=>({type:'paragraph',text:'Paragraph '+i}))});
 const docText=await extractText(doc);assert.ok(docText.text.includes('Paragraph 119'));assert.equal(docText.truncated,false);
 const book=await createXlsx({sheets:[{name:'First',rows:Array.from({length:120},(_,i)=>[i])},{name:'Second',rows:[['Final sheet marker']]}]});
 const bookText=await extractText(book);assert.ok(bookText.text.includes('A120: 119'));assert.ok(bookText.text.includes('Final sheet marker'));
 const deck=await createPptx({slides:[{title:'First slide'},{title:'Last slide',notes:'Final speaker note'}]});
 const deckText=await extractText(deck);assert.ok(deckText.text.includes('Last slide'));assert.ok(deckText.text.includes('Final speaker note'));assert.equal(deckText.truncated,false);
 const long=await createDocx({blocks:Array.from({length:30},()=>({type:'paragraph',text:'x'.repeat(9000)}))});
 const bounded=await extractText(long);assert.equal(bounded.truncated,true);assert.ok(bounded.text.length<=200000);
});

test('Confluence PPTX extraction skips opaque OLE objects and preserves archive protections',async()=>{
 const original=await createPptx({slides:[{title:'Нейтральная схема',notes:'Заметки для индекса',blocks:[{type:'text',text:'Текст слайда',x:1,y:2,w:8,h:1}]}]});
 const parts=unpack(original);
 const file=zipSync({...parts,'ppt/embeddings/oleObject1.bin':strToU8('Opaque object: do not extract or execute')});
 const result=await extractText(file);
 assert.equal(result.format,'pptx');assert.equal(result.truncated,false);
 for(const text of ['Нейтральная схема','Текст слайда','Заметки для индекса'])assert.ok(result.text.includes(text));
 assert.ok(!result.text.includes('Opaque object'));
 // Invalid DEFLATE in the skipped payload proves it is never inflated.
 const corrupt=Buffer.from(file),name='ppt/embeddings/oleObject1.bin',start=corrupt.indexOf(Buffer.from(name)),header=start-30;
 assert.equal(corrupt.readUInt16LE(header+8),8);
 corrupt[start+Buffer.byteLength(name)+corrupt.readUInt16LE(header+28)]=7;
 assert.deepEqual(await extractText(corrupt),result);
 assert.throws(()=>unpack(file),/executable/);
 for(const part of ['ppt/vbaProject.bin','ppt/activeX/activeX1.bin'])
  await assert.rejects(extractText(zipSync({...parts,[part]:new Uint8Array([1])})),/executable/);
 await assert.rejects(extractText(zipSync({...parts,'../escape.bin':new Uint8Array([1])})),/Unsafe ZIP path/);
 await assert.rejects(extractText(zipSync({...parts,'ppt/embeddings/unsafe.xml':strToU8('<!DOCTYPE t><t/>')})),/executable/);
 const oversized=Buffer.from(file),directory=oversized.indexOf(Buffer.from([0x50,0x4b,0x01,0x02]));
 oversized.writeUInt32LE(1024*1024*1024,directory+24);
 await assert.rejects(extractText(oversized),/Unsafe ZIP expansion/);
});

test('PPTX explicit layout headings replace automatic titles and text stays in its box',async()=>{
 const file=await createPptx({theme:{font:'Arial',accent:'FF0032'},slides:[
  {title:'Титульный слайд',blocks:[{type:'text',text:'Вымышленная архитектура',x:.55,y:.8,w:10.5,h:1.5,font_size:48,bold:true}]},
  {title:'Следующие шаги',blocks:[{type:'text',text:'Следующие шаги',x:.55,y:.48,w:11.15,h:.75,font_size:32,bold:true},{type:'bullets',items:['Рекомендовано уточнить требования'],x:.6,y:2.7,w:11,h:3,font_size:20}]},
  {title:'Автоматический заголовок',blocks:[{type:'text',text:'Основной текст',x:.6,y:1.5,w:11,h:2,font_size:20}]}
 ]});
 const read=readPptx(file),texts=i=>read.items[i].blocks.filter(b=>b.type==='text').map(b=>b.text);
 assert.ok(!texts(0).includes('Титульный слайд'));
 assert.equal(texts(1).filter(t=>t==='Следующие шаги').length,1);
 assert.ok(texts(2).includes('Автоматический заголовок'));
 const parts=unpack(file);
 for(let i=1;i<=3;i++){
  const xml=Buffer.from(parts[`ppt/slides/slide${i}.xml`]).toString();
  assert.match(xml,/<a:normAutofit/);assert.doesNotMatch(xml,/<a:spAutoFit/);
 }
});
