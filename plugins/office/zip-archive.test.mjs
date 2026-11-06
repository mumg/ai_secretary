import {test} from 'node:test';
import assert from 'node:assert/strict';
import {mkdtemp,rm} from 'node:fs/promises';
import {tmpdir} from 'node:os';
import path from 'node:path';
import {createRequire} from 'node:module';
import {build} from 'esbuild';
import LegacyZip from 'jszip';
import {zipSync,strToU8} from 'fflate';
import ZipArchive from './zip-archive.mjs';
import {officeAliases} from './bundle-options.mjs';

test('fflate ZIP interoperates with the previous implementation in both directions',async()=>{
 const raw=Buffer.from([0,1,127,128,255]);
 for(const Writer of [ZipArchive,LegacyZip]){
  const zip=new Writer();
  zip.folder('xl').folder('_rels').file('пример.xml','<text>Проверка 漢字</text>');
  zip.file('bytes.bin',Promise.resolve(raw));
  zip.file('base64.bin',raw.toString('base64'),{base64:true});
  const backing=Uint8Array.of(99,...raw,100);
  zip.file('slice.bin',backing.subarray(1,-1));
  zip.file('empty.xml','');
  for(const compression of ['STORE','DEFLATE']){
   const bytes=await zip.generateAsync({type:'nodebuffer',compression});
   for(const Reader of [ZipArchive,LegacyZip]){
    const read=await Reader.loadAsync(bytes);
    assert.equal(await read.file('xl/_rels/пример.xml').async('string'),'<text>Проверка 漢字</text>');
    assert.equal(read.files['xl/'].dir,true);
    for(const name of ['bytes.bin','base64.bin','slice.bin'])assert.deepEqual(Buffer.from(await read.file(name).async('uint8array')),raw);
    assert.equal(await read.file('empty.xml').async('string'),'');
   }
  }
 }
});

test('ZIP adapter rejects unsafe paths, invalid base64 and oversized inflation before allocating',async()=>{
 const zip=new ZipArchive();
 for(const name of ['../secret','/secret','a\\b','__proto__','a/../b'])assert.throws(()=>zip.file(name,'x'),/Unsafe ZIP path/);
 zip.file('bad','data:application/zip;base64,eA==',{base64:true});
 await assert.rejects(zip.generateAsync({type:'nodebuffer'}),/Invalid base64/);
 const raw=Buffer.from(zipSync({'part.xml':strToU8('x')}));
 const central=raw.indexOf(Buffer.from('504b0102','hex'));assert.ok(central>0);
 raw.writeUInt32LE(17<<20,central+24);
 await assert.rejects(ZipArchive.loadAsync(raw),/Unsafe ZIP expansion/);
});

test('multi-megabyte image data uses native Base64 without a recursive validator',async()=>{
 const image=Buffer.alloc(2<<20,255),zip=new ZipArchive();
 zip.file('image.bin',image.toString('base64'),{base64:true});
 const read=await LegacyZip.loadAsync(await zip.generateAsync({type:'nodebuffer',compression:'DEFLATE'}),{checkCRC32:true});
 assert.deepEqual(await read.file('image.bin').async('nodebuffer'),image);
});

test('actual bundled vendors preserve XLSX images/formulas and PPTX chart workbooks without JSZip',async t=>{
 const dir=await mkdtemp(path.join(tmpdir(),'office-zip-'));t.after(()=>rm(dir,{recursive:true,force:true}));
 const outfile=path.join(dir,'vendors.cjs');
 const result=await build({stdin:{contents:`import Workbook from 'exceljs/lib/doc/workbook.js'; import PptxGenJS from 'pptxgenjs'; export {Workbook,PptxGenJS};`,resolveDir:import.meta.dirname,sourcefile:'vendors.mjs'},alias:officeAliases,bundle:true,platform:'node',target:'node24',format:'cjs',outfile,metafile:true,logLevel:'silent'});
 assert.ok(!Object.keys(result.metafile.inputs).some(n=>/node_modules\/jszip\//.test(n)));
 const {Workbook,PptxGenJS}=createRequire(import.meta.url)(outfile);
 const png=Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jQ1sAAAAASUVORK5CYII=','base64');
 const book=new Workbook(),sheet=book.addWorksheet('Пример');
 sheet.addRow(['Показатель','Значение']);sheet.addRow(['Один',12]);sheet.getCell('B3').value={formula:'B2*2',result:24};
 const image=book.addImage({base64:png.toString('base64'),extension:'png'});sheet.addImage(image,'D1:E2');
 const encoded=await book.xlsx.writeBuffer();
 const loaded=new Workbook();await loaded.xlsx.load(encoded);
 assert.equal(loaded.getWorksheet('Пример').getCell('A2').value,'Один');
 assert.equal(loaded.getWorksheet('Пример').getCell('B3').formula,'B2*2');
 assert.deepEqual(loaded.model.media[0].buffer,png);
 // Confirm archives from the original writer can be loaded by the new reader.
 const OriginalWorkbook=createRequire(import.meta.url)('exceljs/lib/doc/workbook.js');
 const original=new OriginalWorkbook();original.addWorksheet('Входящий').addRow(['Импорт',7]);
 await loaded.xlsx.load(await original.xlsx.writeBuffer());assert.equal(loaded.worksheets[0].getCell('A1').value,'Импорт');
 const pptx=new PptxGenJS(),slide=pptx.addSlide();
 slide.addText('Пример',{x:1,y:0,w:5,h:1});
 slide.addImage({data:'image/png;base64,'+png.toString('base64'),x:0,y:0,w:.2,h:.2});
 slide.addChart(pptx.ChartType.bar,[{name:'Ряд',labels:['А','Б'],values:[5,9]}],{x:1,y:1,w:6,h:3});
 const presentation=await pptx.write({outputType:'nodebuffer'});
 const archive=await LegacyZip.loadAsync(presentation,{checkCRC32:true});
 const nested=Object.keys(archive.files).find(n=>/^ppt\/embeddings\/.*\.xlsx$/.test(n));assert.ok(nested);
 const chartBook=new OriginalWorkbook();await chartBook.xlsx.load(await archive.file(nested).async('nodebuffer'));
 assert.equal(chartBook.worksheets[0].getCell('B2').value,5);
 assert.equal(chartBook.worksheets[0].getCell('B3').value,9);
 const picture=Object.keys(archive.files).find(n=>/^ppt\/media\/.*\.png$/.test(n));assert.deepEqual(await archive.file(picture).async('nodebuffer'),png);
});
