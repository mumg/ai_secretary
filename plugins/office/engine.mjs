import {Document, Packer, Paragraph, TextRun, Table, TableRow, TableCell, HeadingLevel, ImageRun, WidthType} from 'docx';
// Only the in-memory workbook is needed; the public Node entrypoint also loads
// streaming ZIP extractors and legacy Promise code that this plugin never uses.
import Workbook from 'exceljs/lib/doc/workbook.js';
import PptxGenJS from 'pptxgenjs';
import {preparePresentationLayout,cellText} from './presentation-preview.mjs';
import {ToolInputError} from '../../plugin-sdk/tools.mjs';
import {unzipSync} from 'fflate';
import {XMLParser, XMLValidator} from 'fast-xml-parser';
import path from 'node:path';

export const styles = {
  business: {name:'Деловой',font:'Arial',foreground:'202B3C',background:'FFFFFF',accent:'2058A5',muted:'E7EEF8'},
  dark: {name:'Тёмный',font:'Arial',foreground:'F2F5FA',background:'182234',accent:'73B4FF',muted:'293C58'},
};
// Validation messages are constant and safe to return to the caller.
const limit=(ok,message)=>{if(!ok) throw new ToolInputError(message);};
const string=(v,max=20000)=>{limit(typeof v==='string'&&v.length<=max,'Invalid or oversized text');return v;};
const items=(v,max)=>{limit(Array.isArray(v)&&v.length<=max,'Invalid or oversized collection');return v;};
const number=(v,fallback,min,max)=>{v=v??fallback;limit(Number.isFinite(v)&&v>=min&&v<=max,'Invalid geometry or size');return v;};
const list=v=>v==null?[]:Array.isArray(v)?v:[v];
const parser=new XMLParser({ignoreAttributes:false,attributeNamePrefix:'@',removeNSPrefix:false,parseTagValue:false,trimValues:false});
const orderedParser=new XMLParser({ignoreAttributes:false,preserveOrder:true,parseTagValue:false,trimValues:false});
function theme(spec={}) {
  const base=styles[spec.style||'business'];limit(base,'Unknown style');const result={...base};
  const custom=spec.theme||{};
  for(const key of ['foreground','background','accent','muted']) if(custom[key]!=null) {limit(/^[0-9a-f]{6}$/i.test(custom[key]),'Invalid color');result[key]=custom[key];}
  if(custom.font!=null) result.font=string(custom.font,80);
  return result;
}

// Inspect the central directory before allocating any decompressed buffers.
// ZIP64, encryption, macros, XML entities and expansion beyond limits are refused.
export function unpack(bytes) {
  return unpackOffice(bytes);
}
function unpackOffice(bytes,skipPresentationObjects=false) {
  const raw=Buffer.from(bytes);limit(raw.length<=16<<20&&raw.length>=22,'Invalid or oversized Office file');
  let end=-1;
  for(let i=raw.length-22;i>=Math.max(0,raw.length-65557);i--) if(raw.readUInt32LE(i)===0x06054b50&&i+22+raw.readUInt16LE(i+20)===raw.length){end=i;break;}
  limit(end>=0,'ZIP directory missing');
  const count=raw.readUInt16LE(end+10),offset=raw.readUInt32LE(end+16),size=raw.readUInt32LE(end+12);
  limit(raw.readUInt16LE(end+4)===0&&raw.readUInt16LE(end+6)===0&&count===raw.readUInt16LE(end+8)&&count<10000&&offset+size===end,'Unsupported ZIP layout');
  let cursor=offset,total=0;const names=new Set(),ignored=new Set();
  for(let i=0;i<count;i++) {
    limit(cursor+46<=end&&raw.readUInt32LE(cursor)===0x02014b50,'Invalid ZIP entry');
    const flags=raw.readUInt16LE(cursor+8),method=raw.readUInt16LE(cursor+10),length=raw.readUInt32LE(cursor+24);
    const nameLength=raw.readUInt16LE(cursor+28),extra=raw.readUInt16LE(cursor+30),comment=raw.readUInt16LE(cursor+32);
    limit(cursor+46+nameLength+extra+comment<=end,'Invalid ZIP name');
    const name=raw.subarray(cursor+46,cursor+46+nameLength).toString('utf8');
    total+=length;
    limit(!(flags&1)&&[0,8].includes(method)&&length<=16<<20&&total<=64<<20,'Unsafe ZIP expansion or encryption');
    limit(!name.startsWith('/')&&!name.includes('\\')&&!name.split('/').includes('..')&&!name.includes('\0')&&!names.has(name),'Unsafe ZIP path');
    // Text extraction does not need PowerPoint's opaque OLE payloads. Check
    // their directory metadata, but never inflate or pass them to a parser.
    const ignore=skipPresentationObjects&&/^ppt\/embeddings\/[^/]+\.bin$/i.test(name);
    limit(!/vbaProject|activeX/i.test(name)&&(ignore||!/embeddings\//i.test(name)||/\.xlsx$/i.test(name)||name.endsWith('/')),'Embedded executable objects are unsupported');
    if(ignore)ignored.add(name);
    names.add(name);cursor+=46+nameLength+extra+comment;
  }
  limit(cursor===end,'Invalid ZIP directory size');
  const files=unzipSync(raw,{filter:entry=>!ignored.has(entry.name)});
  for(const [name,data] of Object.entries(files)) {
    limit(data.length<=16<<20,'Oversized ZIP part');
    if(/\.(xml|rels)$/i.test(name)) {
      limit(data.length<=4<<20,'Oversized XML part');
      const xml=Buffer.from(data).toString('utf8');
      limit(!/<!DOCTYPE|<!ENTITY/i.test(xml)&&XMLValidator.validate(xml)===true,'Unsafe or invalid XML');
    }
  }
  limit(files['[Content_Types].xml'],'Office content types missing');
  return files;
}
const xml=(files,name,ordered=false)=>{limit(files[name],`Missing Office part: ${name}`);return (ordered?orderedParser:parser).parse(Buffer.from(files[name]).toString('utf8'));};
const texts=value=>{
  if(value==null) return '';
  if(typeof value!=='object') return String(value);
  if(Array.isArray(value)) return value.map(texts).join('');
  return Object.entries(value).filter(([k])=>!k.startsWith('@')&&k!==':@').map(([k,v])=>k.endsWith(':tab')?'\t':k.endsWith(':br')?'\n':texts(v)).join('');
};
function relations(files,name) {
  if(!files[name])return {};
  return Object.fromEntries(list(xml(files,name).Relationships?.Relationship).map(r=>[r['@Id'],{target:r['@Target'],external:r['@TargetMode']==='External',type:r['@Type']} ]));
}
function resolvePart(base,target) {
  limit(typeof target==='string'&&!target.includes('\\')&&!target.includes(':')&&!target.startsWith('//'),'Invalid relationship target');
  const part=target.startsWith('/')?target.slice(1):path.posix.normalize(path.posix.join(path.posix.dirname(base),target));
  limit(!part.startsWith('../'),'Relationship escapes package');return part;
}
function images(files) {
  return Object.keys(files).filter(name=>/^(word|ppt|xl)\/media\/.+\.(png|jpe?g)$/i.test(name)).map(part=>({part,size_bytes:files[part].length}));
}
export function inspectFile(bytes) {
  const files=unpack(bytes);let format;
  if(files['word/document.xml'])format='docx';else if(files['xl/workbook.xml'])format='xlsx';else if(files['ppt/presentation.xml'])format='pptx';
  limit(format,'Unsupported Office package');
  return {format,images:images(files),external_links:Object.keys(files).filter(n=>n.endsWith('.rels')).flatMap(n=>Object.values(relations(files,n)).filter(r=>r.external).map(r=>({part:n,target:r.target}))),macros:false};
}
function page(items,offset=0,limitCount=40) {
  number(offset,0,0,100000);number(limitCount,40,1,100);limit(Number.isInteger(offset)&&Number.isInteger(limitCount),'Invalid page');
  return {items:items.slice(offset,offset+limitCount),total:items.length,next_offset:offset+limitCount<items.length?offset+limitCount:null};
}
function docxBlocks(files) {
  const document=xml(files,'word/document.xml',true);
  const body=document.find(n=>n['w:document'])?.['w:document'].find(n=>n['w:body'])?.['w:body'];limit(body,'Invalid Word document');
  const blocks=[];
  for(const node of body) {
    if(node['w:p']) {const p=node['w:p'];const properties=p.find(n=>n['w:pPr'])?.['w:pPr']||[];
      blocks.push({type:'paragraph',text:texts(p.filter(n=>!n['w:pPr'])),style:properties.find(n=>n['w:pStyle'])?.[':@']?.['@_w:val']||null,list:properties.some(n=>n['w:numPr'])});
    } else if(node['w:tbl']) blocks.push({type:'table',rows:node['w:tbl'].filter(n=>n['w:tr']).map(n=>n['w:tr'].filter(c=>c['w:tc']).map(c=>c['w:tc'].filter(p=>p['w:p']).map(p=>texts(p['w:p'].filter(n=>!n['w:pPr']))).join('\n')))});
  }
  return blocks;
}
export function readDocx(bytes,args={}) {
  const files=unpack(bytes);return {format:'docx',...page(docxBlocks(files),args.offset,args.limit),images:images(files)};
}
export async function readXlsx(bytes,args={}) {
  const files=unpack(bytes);const workbook=new Workbook();await workbook.xlsx.load(Buffer.from(bytes));
  const sheets=workbook.worksheets.map(w=>({name:w.name,rows:w.rowCount,columns:w.columnCount}));
  const selected=args.sheet?workbook.getWorksheet(args.sheet):workbook.worksheets[0];limit(selected,'Worksheet missing');
  const start=number(args.start_row,1,1,1048576),count=number(args.row_count,40,1,100);
  const startColumn=number(args.start_column,1,1,16384),columns=number(args.column_count,20,1,100);
  limit([start,count,startColumn,columns].every(Number.isInteger),'Invalid range');
  const rows=[];
  for(let r=start;r<=Math.min(selected.rowCount,start+count-1);r++) {
    const cells=[];
    for(let c=startColumn;c<=Math.min(selected.columnCount,startColumn+columns-1);c++) {
      const cell=selected.getCell(r,c);const value=cell.value;
      if(value===null) continue;
      // Only fields that carry information: a large sheet otherwise spends
      // most of its page on repeated null formula/format markers.
      const formula=cell.formula||null,item={address:cell.address,value:value?.formula||value?.sharedFormula?null:value};
      if(formula) {item.formula=formula;item.cached_result=cell.result??null;}
      if(cell.numFmt) item.number_format=cell.numFmt;
      cells.push(item);
    }
    rows.push({row:r,cells});
  }
  const next=start+count<=selected.rowCount?start+count:null;
  return {format:'xlsx',sheets,sheet:selected.name,rows,start_row:start,row_count:count,rows_total:selected.rowCount,next_row:next,formulas_recalculated:false,images:images(files)};
}
function pptxSlides(files) {
  const presentation=xml(files,'ppt/presentation.xml')['p:presentation'];
  const rels=relations(files,'ppt/_rels/presentation.xml.rels');
  const slides=list(presentation?.['p:sldIdLst']?.['p:sldId']).map((entry,index)=>{
    const rel=rels[entry['@r:id']];limit(rel&&!rel.external,'Invalid slide relationship');
    const part=resolvePart('ppt/presentation.xml',rel.target),slide=xml(files,part)['p:sld'];
    const tree=slide?.['p:cSld']?.['p:spTree'];const blocks=[];
    const slideRels=relations(files,path.posix.join(path.posix.dirname(part),'_rels',path.posix.basename(part)+'.rels'));
    const trees=[];const collect=tree=>{if(tree){trees.push(tree);for(const group of list(tree['p:grpSp']))collect(group);}};collect(tree);
    for(const shape of trees.flatMap(t=>list(t['p:sp']))) blocks.push({type:'text',text:list(shape['p:txBody']?.['a:p']).map(texts).join('\n')});
    for(const frame of trees.flatMap(t=>list(t['p:graphicFrame']))) {
      const table=frame['a:graphic']?.['a:graphicData']?.['a:tbl'];
      if(table)blocks.push({type:'table',rows:list(table['a:tr']).map(r=>list(r['a:tc']).map(c=>list(c['a:txBody']?.['a:p']).map(texts).join('\n')))});
      const chartId=frame['a:graphic']?.['a:graphicData']?.['c:chart']?.['@r:id'];
      if(chartId) {
        const relation=slideRels[chartId];
        if(relation&&!relation.external) {
          const chart=xml(files,resolvePart(part,relation.target))['c:chartSpace']?.['c:chart'];
          const points=value=>list(value?.['c:pt']).map(p=>p['c:v']);
          for(const [kind,value] of Object.entries(chart?.['c:plotArea']||{}).filter(([k])=>k.endsWith('Chart'))) {
            for(const plot of list(value))blocks.push({type:'chart',chart_type:kind.slice(2),series:list(plot['c:ser']).map(series=>({
              name:texts(series['c:tx']),labels:points(series['c:cat']?.['c:strRef']?.['c:strCache']||series['c:cat']?.['c:numRef']?.['c:numCache']||series['c:cat']?.['c:strLit']),
              values:points(series['c:val']?.['c:numRef']?.['c:numCache']||series['c:val']?.['c:numLit']).map(Number)
            }))});
          }
        }
      }
    }

    const notesRel=Object.values(slideRels).find(r=>r.type?.endsWith('/notesSlide')&&!r.external);
    let notes='';if(notesRel) {const notesXml=xml(files,resolvePart(part,notesRel.target))['p:notes'];notes=list(notesXml?.['p:cSld']?.['p:spTree']?.['p:sp']).filter(s=>s['p:nvSpPr']?.['p:nvPr']?.['p:ph']?.['@type']==='body').map(s=>list(s['p:txBody']?.['a:p']).map(texts).join('\n')).join('\n');}
    return {slide:index+1,blocks,notes};
  });
  return slides;
}
export function readPptx(bytes,args={}) {
  const files=unpack(bytes);return {format:'pptx',...page(pptxSlides(files),args.offset,args.limit),images:images(files)};
}

async function imageData(id,loadAsset) {
  limit(typeof id==='string'&&loadAsset,'An image file_id is required');
  const result=await loadAsset(id);const bytes=result.bytes||Buffer.from(result.data_base64,'base64');
  const png=bytes.subarray(0,8).equals(Buffer.from([137,80,78,71,13,10,26,10]));const jpg=bytes[0]===255&&bytes[1]===216&&bytes[2]===255;
  limit((png||jpg)&&bytes.length<=4<<20,'Only PNG/JPEG images up to 4 MiB are supported');
  return {bytes,type:png?'png':'jpg',data:`image/${png?'png':'jpeg'};base64,${bytes.toString('base64')}`};
}
export async function createDocx(spec,loadAsset) {
  const t=theme(spec);const children=[];
  for(const b of items(spec.blocks,500)) {
    if(['paragraph','heading','list'].includes(b.type)) {
      const p={children:[new TextRun({text:string(b.text),bold:!!b.bold,color:t.foreground})]};
      if(b.type==='heading')p.heading=HeadingLevel[`HEADING_${number(b.level,1,1,6)}`];
      if(b.type==='list')p.bullet={level:0};
      children.push(new Paragraph(p));
    } else if(b.type==='table') {
      children.push(new Table({width:{size:100,type:WidthType.PERCENTAGE},rows:items(b.rows,200).map(row=>new TableRow({children:items(row,30).map(value=>new TableCell({children:[new Paragraph(string(String(value),4000))]}))}))}));
    } else if(b.type==='image') {
      const image=await imageData(b.file_id,loadAsset);
      children.push(new Paragraph({children:[new ImageRun({data:image.bytes,type:image.type,transformation:{width:number(b.width,400,10,1200),height:number(b.height,240,10,1200)},altText:{title:b.alt||'',description:b.alt||'',name:'Image'}})]}));
    } else throw new ToolInputError('Unsupported Word block');
  }
  const doc=new Document({creator:'AI Secretary',title:spec.title||'',background:{color:t.background},styles:{default:{document:{run:{font:t.font,size:22,color:t.foreground},paragraph:{spacing:{after:160}}},heading1:{run:{font:t.font,color:t.accent,size:36,bold:true}},heading2:{run:{font:t.font,color:t.accent,size:28,bold:true}}}},sections:[{children}]});
  return Buffer.from(await Packer.toBuffer(doc));
}
export async function createXlsx(spec) {
  const t=theme(spec),workbook=new Workbook();workbook.creator='AI Secretary';let cells=0;
  for(const input of items(spec.sheets,30)) {
    const name=string(input.name,31);limit(name.length>0&&!/[\\/*?:\[\]]/.test(name),'Invalid sheet name');
    const sheet=workbook.addWorksheet(name,{views:input.freeze_header?[{state:'frozen',ySplit:1}]:[]});
    for(const values of items(input.rows,10000)) {
      cells+=values.length;limit(cells<=50000,'Workbook exceeds 50000 cells');
      const row=sheet.addRow(items(values,200).map(v=>{
        if(v&&typeof v==='object') {
          const formula=string(v.formula,4000);
          limit(!/\[|\]|https?:|(?:WEBSERVICE|HYPERLINK|RTD|DDE)\s*\(/i.test(formula),'External formulas are unsupported');
          return {formula:formula.replace(/^=/,''),...(v.result==null?{}:{result:v.result})};
        }
        limit(v===null||typeof v==='boolean'||typeof v==='number'&&Number.isFinite(v)||typeof v==='string'&&v.length<=32767,'Invalid cell value');return v;
      }));
      row.eachCell(cell=>{cell.font={name:t.font,size:11,color:{argb:'FF'+t.foreground}};});
    }
    for(const [index,width] of (input.widths||[]).entries()) sheet.getColumn(index+1).width=number(width,20,1,100);
    if(input.header&&sheet.rowCount) sheet.getRow(1).eachCell(cell=>{cell.font={name:t.font,bold:true,color:{argb:'FFFFFFFF'}};cell.fill={type:'pattern',pattern:'solid',fgColor:{argb:'FF'+t.accent}};});
    for(const format of items(input.formats||[],200)) {limit(/^[A-Z]{1,3}[1-9][0-9]{0,6}$/.test(format.cell),'Invalid cell address');sheet.getCell(format.cell).numFmt=string(format.number_format,100);}
  }
  return Buffer.from(await workbook.xlsx.writeBuffer());
}
export async function createPptx(spec,loadAsset,report={}) {
  const prepared=await preparePresentationLayout(spec,loadAsset);spec=prepared.layout;loadAsset=prepared.loadAsset;
  if(spec.font_adjustments)report.font_adjustments=spec.font_adjustments;
  const t=theme(spec),pptx=new PptxGenJS();pptx.layout='LAYOUT_WIDE';pptx.author='AI Secretary';pptx.subject=spec.title||'';pptx.title=spec.title||'';
  pptx.theme={headFontFace:t.font,bodyFontFace:t.font,lang:'ru-RU'};
  for(const [slideIndex,input] of items(spec.slides,100).entries()) {
    const slide=pptx.addSlide();slide.background={color:t.background};
    const blocks=items(input.blocks||[],100);
    // The shared layout has already resolved automatic and explicit headings.
    for(const [blockIndex,b] of blocks.entries()) try {
      const geom={x:number(b.x,.6,0,13.333),y:number(b.y,1.35,0,7.5),w:number(b.w,12.1,.1,13.333),h:number(b.h,4.8,.1,7.5)};
      limit(geom.x+geom.w<=13.334&&geom.y+geom.h<=7.501,'Slide block exceeds canvas');
      if(b.type==='text')slide.addText(string(b.text),{...geom,fontFace:t.font,fontSize:number(b.font_size,20,8,80),color:b._title?t.accent:t.foreground,bold:!!b.bold,margin:b.padding*72,fill:b.fill?{color:b.fill}:undefined,breakLine:false,valign:'top',fit:spec.theme?.min_font_size?undefined:'shrink',lineSpacing:b.line_spacing});
      else if(b.type==='bullets')slide.addText(string(b.text),{...geom,fontFace:t.font,fontSize:number(b.font_size,20,8,80),color:t.foreground,margin:b.padding*72,fill:b.fill?{color:b.fill}:undefined,valign:'top',fit:spec.theme?.min_font_size?undefined:'shrink',lineSpacing:b.line_spacing});
      else if(b.type==='image'){const image=await imageData(b.file_id,loadAsset);slide.addImage({...geom,data:image.data,altText:b.alt||''});}
      else if(b.type==='table')slide.addTable(items(b.rows,50).map(r=>items(r,20).map(v=>string(cellText(v),4000))),{...geom,fontFace:t.font,fontSize:number(b.font_size,14,8,40),color:t.foreground,fill:t.background,border:{color:t.accent,pt:1},margin:.08,autoPage:false});
      else if(b.type==='chart'){
        limit(['bar','line','pie'].includes(b.chart_type),'Unsupported chart type');
        const data=items(b.series,10).map(s=>({name:string(s.name,100),labels:items(s.labels,100).map(v=>string(v,100)),values:items(s.values,100).map(v=>number(v,0,-1e12,1e12))}));
        limit(data.every(s=>s.values.length===s.labels.length),'Chart labels/values differ');
        slide.addChart(b.chart_type,data,{...geom,showLegend:true,showTitle:false,chartColors:[t.accent,t.foreground,t.muted],showValue:true,
          catAxisLineColor:t.foreground,valAxisLineColor:t.foreground,serAxisLineColor:t.foreground,
          catGridLine:{color:t.muted},valGridLine:{color:t.muted},serGridLine:{color:t.muted},
          catAxisLabelFontFace:t.font,valAxisLabelFontFace:t.font,legendFontFace:t.font,dataLabelFormatCode:'0',
          catAxisLabelFontSize:Math.max(18,spec.theme?.min_font_size||0),valAxisLabelFontSize:Math.max(18,spec.theme?.min_font_size||0),legendFontSize:Math.max(18,spec.theme?.min_font_size||0),dataLabelFontSize:Math.max(18,spec.theme?.min_font_size||0)});
      } else throw new ToolInputError('Unsupported slide block type');
    } catch(error) {
      if(error instanceof ToolInputError&&!/^\/slides\//.test(error.message))throw new ToolInputError(`${b._title?`/slides/${slideIndex}/title`:`/slides/${slideIndex}/blocks/${blockIndex-(blocks[0]?._title?1:0)}`}: ${error.message}`);
      throw error;
    }
    if(input.notes)slide.addNotes(string(input.notes,10000));
  }
  return Buffer.from(await pptx.write({outputType:'nodebuffer'}));
}
export function extractImage(bytes,part) {
 const files=unpack(bytes);limit(images(files).some(i=>i.part===part),'Image part not found');return Buffer.from(files[part]);
}

// The RAG contract is format-independent and bounded; it never silently returns
// just the first page/sheet from the interactive reader tools.
export async function extractText(bytes) {
 const files=unpackOffice(bytes,true),parts=[];let length=0,truncated=false,format;
 const append=value=>{const text=String(value??'').trim();if(!text)return true;const left=200000-length;if(left<=0){truncated=true;return false;}const piece=(text+'\n').slice(0,left);parts.push(piece);length+=piece.length;if(piece.length<text.length+1){truncated=true;return false;}return true;};
 const blocks=items=>{for(const b of items){if(b.type==='table'){for(const row of b.rows)if(!append(row.join(' | ')))return false;}else if(b.type==='chart'){for(const series of b.series)if(!append(series.name+': '+series.labels.map((label,i)=>label+' = '+series.values[i]).join('; ')))return false;}else if(!append(b.text))return false;}return true;};
 if(files['word/document.xml']){format='docx';blocks(docxBlocks(files));}
 else if(files['ppt/presentation.xml']){format='pptx';for(const slide of pptxSlides(files)){if(!append('## Слайд '+slide.slide)||!blocks(slide.blocks)||!append(slide.notes))break;}}
 else if(files['xl/workbook.xml']){
  format='xlsx';const workbook=new Workbook();await workbook.xlsx.load(Buffer.from(bytes));
  const cellText=cell=>{const v=cell.value;if(v==null)return '';if(cell.formula)return cell.result==null?'='+cell.formula:String(cell.result);if(v instanceof Date)return v.toISOString();if(v.richText)return v.richText.map(r=>r.text).join('');return String(v.text??v.error??v);};
  outer:for(const sheet of workbook.worksheets){if(!append('## '+sheet.name))break;let stop=false;sheet.eachRow(row=>{if(stop)return;const values=[];row.eachCell(cell=>values.push(cell.address+': '+cellText(cell)));if(!append(values.join(' | ')))stop=true;});if(stop)break outer;}
 }else throw new ToolInputError('Unsupported Office package');
 let text=parts.join('').trimEnd();if(/[\uD800-\uDBFF]$/.test(text))text=text.slice(0,-1);
 return {text,truncated,format};
}
