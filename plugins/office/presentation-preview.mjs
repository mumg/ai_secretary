// PNG output. The vector scene is an internal rasterizer input only.
import {renderPNG,createTextMeasurer} from './raster-runtime.mjs';
import {imageSize} from 'image-size';
import {ToolInputError} from '../../plugin-sdk/tools.mjs';
const escape=value=>String(value??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&apos;'}[c]));
const W=1280,H=720,S=96;
const color=(value,fallback)=>/^[0-9a-f]{6}$/i.test(value||'')?value:fallback;
const numeric=(v,fallback)=>Number.isFinite(v)?v:fallback;
export const cellText=value=>value==null?'':String(value);
const widthOf=text=>[...text].reduce((n,c)=>n+(/[il.,:;!'|\s]/.test(c)?.27:/[MWЖШЩЮФ@]/.test(c)?.85:.55),0);
class TextHeightError extends ToolInputError {
 constructor(message,requiredHeight){super(message);this.requiredHeight=requiredHeight;}
}
export function fitPreviewText(text,{w,h,font_size=20,bold=false,min_font_size=8,wrapOnly=false},bullets=false,measure){
 if(!wrapOnly&&font_size<min_font_size)throw new ToolInputError(`font_size ${font_size} is below minimum ${min_font_size}`);
 const width=wrapOnly?Math.max(1,w*72):w*72;
 let size=font_size,lines=[],correction=1,measureCorrections=0;
 const wrap=()=>{
  lines=[];const available=Math.max(1,width/size);
  for(const paragraph of String(text).split('\n')){
   if(!paragraph){lines.push('');continue;}
   let line='';
   for(const word of paragraph.split(/\s+/)){
    if(widthOf((line?line+' ':'')+word)*correction<=available){line+=(line?' ':'')+word;continue;}
    if(line){lines.push(line);line='';}
    let rest=word;
    while(widthOf(rest)*correction>available){let end=1;while(end<rest.length&&widthOf(rest.slice(0,end+1))*correction<=available)end++;lines.push(rest.slice(0,end));rest=rest.slice(end);}
    line=rest;
   }
   if(line)lines.push(line);
  }
 };
 for(;;){
  wrap();
  const ratio=measure?Math.max(0,...lines.map(line=>measure(line,bold)*size/width)):0;
  if(ratio>1.001){
   if(++measureCorrections>8){
    if(wrapOnly)break;
    throw new ToolInputError('Text does not fit the slide; split the content');
   }
   correction*=ratio*1.01;continue;
  }
  if(wrapOnly)break;
  if(lines.length*size*1.22+(bullets?12:0)>h*72){
   if(size<=min_font_size){
    const height=Math.ceil((lines.length*size*1.22+(bullets?12:0)+1)/72*100)/100;
    throw new TextHeightError(`Text does not fit at minimum ${min_font_size}pt; h=${h.toFixed(2)} in is too small. Use h >= ${height.toFixed(2)} in for ${lines.length} lines at w=${w.toFixed(2)} in (including 1pt safety). Enlarge this block's h if the canvas allows, otherwise split the content; move adjacent blocks as needed.`,height);
   }
   size=Math.max(min_font_size,size-.5);continue;
  }
  break;
 }
 if(!wrapOnly&&lines.length*size*1.22>h*72+1)throw new ToolInputError('Text does not fit the slide; split the content');
 return {text:lines.join('\n'),lines,font_size:size,line_spacing:size*1.22};
}
// Both SVG and PPTX receive these resolved coordinates and explicit line breaks.
// Error paths and adjustments refer to the caller's original block indexes.
// Height that keeps the requested size for text the fitter had to shrink.
function requiredHeight(text,box,padding,size,bullets,measure){
 try{
  const fit=fitPreviewText(text,{w:box.w-2*padding,h:100,font_size:size,min_font_size:size,bold:box.bold===true},bullets,measure);
  const h=Math.ceil(((fit.lines.length*size*1.22+(bullets?12:0)+1)/72+2*padding)*100)/100;
  return {suggested_h:h,fits_canvas:box.y+h<=7.5};
 }catch{return {};}
}
// Resolved blocks keep their caller path and omitted geometry for inspection.
export const blockInfo=new WeakMap();
const slideInfo=new WeakMap();
// Inspection collects independent issues, export requires a valid layout,
// and preview draws the draft at its current sizes and positions.
export function presentationLayout(spec,measure,options={}){
 const input=structuredClone(spec),{issues,preview=false}=options;
 const problem=(path,message,extra={})=>{
  if(!issues)throw new ToolInputError(path?`${path}: ${message}`:message);
  options.onIssue?.(path);
  if(issues.length<200)issues.push({path:path||'/',message,...extra});
 };
 if(!Array.isArray(input.slides)||input.slides.length<1||input.slides.length>100){problem('/slides','A presentation layout requires 1 to 100 slides');input.slides=[];return input;}
 if(input.page!=null&&(!Number.isInteger(input.page)||input.page<1||input.page>input.slides.length))problem('/page','No such page in the layout');
 let minimum=input.theme?.min_font_size??8;
 if(!Number.isFinite(minimum)||minimum<8||minimum>80){problem('/theme/min_font_size','theme.min_font_size must be between 8 and 80');minimum=8;}
 const titleMaxLines=input.theme?.title_max_lines;
 if(titleMaxLines!=null&&(!Number.isInteger(titleMaxLines)||titleMaxLines<1||titleMaxLines>10))problem('/theme/title_max_lines','theme.title_max_lines must be an integer between 1 and 10');
 const coverTitleMinimum=input.theme?.cover_title_min_font_size;
 if(coverTitleMinimum!=null&&(!Number.isFinite(coverTitleMinimum)||coverTitleMinimum<8||coverTitleMinimum>80))problem('/theme/cover_title_min_font_size','theme.cover_title_min_font_size must be between 8 and 80');
 const keys=new Set(),adjustments=[];
 const adjusted=(path,requested,actual,suggestion)=>{
  if(actual>=requested-1e-9)return;
  options.onIssue?.(path);
  if(adjustments.length<50)adjustments.push({path,requested_font_size:requested,font_size:actual,...suggestion});
 };
 for(const [slideIndex,slide] of (input.slides||[]).entries()){
  slide.id=slide.id||`slide-${slideIndex+1}`;
  if(!/^[A-Za-z0-9][A-Za-z0-9_-]{0,79}$/.test(slide.id))problem(`/slides/${slideIndex}/id`,'use 1-80 Latin letters, digits, _ or -, starting with a letter or digit');
  else if(keys.has(slide.id))problem(`/slides/${slideIndex}/id`,`slide ids must be unique; ${slide.id} is repeated`);
  keys.add(slide.id);
  const blocks=slide.blocks||[];
  const titleText=String(slide.title||'').trim().replace(/\s+/gu,' ');
  const isTitle=b=>b.type==='text'&&String(b.text||'').trim()&&(String(b.text).trim().replace(/\s+/gu,' ')===titleText||numeric(b.x,.6)<=1.5&&numeric(b.y,1.35)<=1.1&&numeric(b.font_size,20)>=28&&numeric(b.w,12.1)>=4);
  const explicit=blocks.some(isTitle);
  const autoTitle=!!(slide.title&&!explicit);
  if(autoTitle)blocks.unshift({type:'text',text:slide.title,x:.6,y:.35,w:12.1,h:.7,font_size:30,bold:true,_title:true});
  delete slide.title;
  slideInfo.set(slide,{autoTitle});
  slide.blocks=blocks.map((b,index)=>{
   const path=b._title?`/slides/${slideIndex}/title`:`/slides/${slideIndex}/blocks/${index-(autoTitle?1:0)}`;
   let box=b;
   try {
    box={...b,x:numeric(b.x,.6),y:numeric(b.y,1.35),w:numeric(b.w,12.1),h:numeric(b.h,4.8)};
    blockInfo.set(box,{path,omitted:b._title?[]:['x','y','w','h'].filter(key=>!Number.isFinite(b[key]))});
    if(box.w<=0||box.h<=0)throw new ToolInputError('block width and height must be positive');
    if(!preview&&(box.x<0||box.y<0||box.x+box.w>13.334||box.y+box.h>7.501))throw new ToolInputError(`block exceeds the 13.333 x 7.5 in canvas: x+w=${(box.x+box.w).toFixed(3)}, y+h=${(box.y+box.h).toFixed(3)}; omitted x/y/w/h default to 0.6/1.35/12.1/4.8`);
    const pageNumber=b.type==='text'&&b.role==='page_number';
    if(!preview&&pageNumber&&!/^[0-9]{1,3}$/.test(String(b.text).trim()))throw new ToolInputError('role page_number requires text of 1-3 digits only, for example "7"');
    box.min_font_size=pageNumber?8:minimum;
    const coverTitle=slideIndex===0&&coverTitleMinimum!=null&&(b._title||isTitle(b));
    if(coverTitle)box.min_font_size=Math.max(box.min_font_size,coverTitleMinimum);
    if(!preview&&b.type!=='image'&&b.font_size!=null&&b.font_size<box.min_font_size)throw new ToolInputError(`font_size ${b.font_size} is below theme.${coverTitle?'cover_title_min_font_size':'min_font_size'} ${box.min_font_size}`);
    if(b.font_size!=null && (!Number.isFinite(b.font_size)||b.font_size<8||b.font_size>(b.type==='table'?40:80)))
     throw new ToolInputError(`font_size must be between 8 and ${b.type==='table'?40:80}pt`);
    if(b.type==='chart'){
     const series=b.series||[];
     if(!series.every(s=>Array.isArray(s.values)&&Array.isArray(s.labels)&&s.values.length===s.labels.length&&s.values.every(Number.isFinite)))throw new ToolInputError('each chart series needs labels and finite values of equal length');
    }
    if(b.type==='text'||b.type==='bullets'){
     if(b.fill!==undefined&&(typeof b.fill!=='string'||!/^[0-9a-f]{6}$/i.test(b.fill)))throw new ToolInputError('fill must be a six-digit HEX color without #');
     const padding=b.padding??0;
     if(!Number.isFinite(padding)||padding<0||padding>1)throw new ToolInputError('padding must be between 0 and 1 inch');
     if(!preview&&(box.w<=2*padding||box.h<=2*padding))throw new ToolInputError('padding leaves no text area; enlarge w/h or reduce padding');
     box.padding=padding;
     if(b.fill!==undefined)box.fill=b.fill.toUpperCase();
     box.font_size=numeric(b.font_size,Math.max(20,box.min_font_size));
     const requested=box.font_size;
     try{
      Object.assign(box,fitPreviewText(b.type==='text'?b.text:(b.items||[]).map(t=>'• '+t).join('\n'),{...box,w:box.w-2*padding,h:box.h-2*padding,wrapOnly:preview},b.type==='bullets',measure));
     }catch(error){
      if(error instanceof TextHeightError&&padding>0){
       const height=Math.ceil((error.requiredHeight+2*padding)*100)/100;
       throw new TextHeightError(`Text does not fit at minimum ${box.min_font_size}pt; outer h=${box.h.toFixed(2)} in is too small. Use h >= ${height.toFixed(2)} in including padding ${padding} in on each side, at outer w=${box.w.toFixed(2)} in. Enlarge this block's h within the canvas or split the content; preserve the font minimum.`,height);
      }
      throw error;
     }
     if(!preview){
      if(titleMaxLines&&b.type==='text'&&(b._title||isTitle(b))&&box.lines.length>titleMaxLines)throw new ToolInputError(`Title has ${box.lines.length} lines, exceeding theme.title_max_lines=${titleMaxLines}. Increase the title width or shorten visible wording while preserving the full original in notes. Increasing height alone does not reduce line count; keep the required font size.`);
      adjusted(path,requested,box.font_size,requiredHeight(b.type==='text'?b.text:(b.items||[]).map(t=>'• '+t).join('\n'),box,padding,requested,b.type==='bullets',measure));
     }
    }
    if(b.type==='table'&&input.theme?.min_font_size!=null){
     let size=numeric(b.font_size,Math.max(14,minimum));
     if(preview)return Object.assign(box,{font_size:size});
     const rows=b.rows||[],cols=Math.max(1,...rows.map(row=>row.length));
     const cell={w:box.w/cols-.16,h:box.h/Math.max(1,rows.length)-.16,min_font_size:minimum};
     if(cell.w<=0)throw new ToolInputError('Table w leaves no content width after cell padding; increase w');
     const requested=size,heightErrors=[];
     const fits=rows.flatMap(row=>row.map(value=>{
      try{return fitPreviewText(cellText(value),{...cell,font_size:size},false,measure);}
      catch(error){if(!(error instanceof TextHeightError))throw error;heightErrors.push(error);return {font_size:minimum};}
     }));
     if(heightErrors.length){
      const height=Math.ceil((Math.max(...heightErrors.map(error=>error.requiredHeight))+.16)*Math.max(1,rows.length)*100)/100;
      throw new TextHeightError(`Table text does not fit at minimum ${minimum}pt; table h=${box.h.toFixed(2)} in is too small. Use h >= ${height.toFixed(2)} in for ${rows.length} uniform rows including cell padding at table w=${box.w.toFixed(2)} in. Enlarge this table's h within the canvas or split the rows; preserve all cells.`,height);
     }
     size=Math.min(size,...fits.map(fit=>fit.font_size));
     box.font_size=size;
     box.rows=rows.map(row=>row.map(value=>fitPreviewText(cellText(value),{...cell,font_size:size},false,measure).text));
     adjusted(path,requested,size);
    }
    return box;
   }catch(error){
    if(!(error instanceof ToolInputError))throw error;
    const required=Number.isFinite(error.requiredHeight)?{required_h:error.requiredHeight,fits_canvas:numeric(b.y,1.35)+error.requiredHeight<=7.5}:{};
    problem(path,error.message,required);
    if(!blockInfo.has(box))blockInfo.set(box,{path,omitted:[]});
    return box;
   }
  });
 }
 if(adjustments.length)Object.defineProperty(input,'font_adjustments',{value:adjustments,enumerable:false});
 return input;
}
export async function preparePresentationLayout(spec,loadAsset,options={}){
 const issues=options.issues;
 const problem=(path,error)=>{
  if(!(error instanceof ToolInputError))throw error;
  if(!issues)throw new ToolInputError(`${path}: ${error.message}`);
  options.onIssue?.(path);
  if(issues.length<200)issues.push({path,message:error.message});
 };
 const cache=new Map();
 const load=async id=>{if(!cache.has(id)){if(!loadAsset)throw new ToolInputError('Asset loader required');cache.set(id,Promise.resolve(loadAsset(id)));}return cache.get(id);};
 const fontBuffers=[];
 for(const [index,resource] of (spec.theme?.fonts||[]).entries())try{
  const input=await load(resource.file_id);const data=input.bytes||Buffer.from(input.data_base64,'base64');
  if(!["00010000","4f54544f","74746366"].includes(data.subarray(0,4).toString('hex')))throw new ToolInputError('Expected TTF/OTF font bytes');
  fontBuffers.push(data);
 }catch(error){problem(`/theme/fonts/${index}`,error);}
 const measure=await createTextMeasurer(spec.theme?.font||'Arial',fontBuffers);
 const layout=presentationLayout(spec,measure,options);
 for(const slide of layout.slides)for(const block of slide.blocks)try{
  if(block.type!=='image')continue;
  const fit=block.fit||spec.theme?.image_fit||'stretch';
  if(!['contain','stretch'].includes(fit))throw new ToolInputError('Unknown image fit');
  if(fit==='contain'){
   const input=await load(block.file_id),data=input.bytes||Buffer.from(input.data_base64,'base64');
   if(data.length>4<<20)throw new ToolInputError('Only PNG/JPEG images up to 4 MiB are supported');
   const dimensions=imageSize(data);
   if(!['png','jpg'].includes(dimensions.type)||!dimensions.width||!dimensions.height)throw new ToolInputError('Only PNG/JPEG images are supported');
   const scale=Math.min(block.w/dimensions.width,block.h/dimensions.height),w=dimensions.width*scale,h=dimensions.height*scale;
   block.x+=(block.w-w)/2;block.y+=(block.h-h)/2;block.w=w;block.h=h;
  }
 }catch(error){problem(blockInfo.get(block)?.path||'/slides',error);}
 return {layout,fontBuffers,measure,loadAsset:load};
}
// Full layout check without rendering: every error with its path and the
// correction it needs, plus warnings the renderer would silently accept.
export async function inspectPresentation(spec,loadAsset,options={}){
 const errors=[],warnings=[];
 const failedBlocks=new Set(), overlappingBlocks=new Set();
 let slideIssue=false;
 const track=path=>{
  if(!options.diagnosticsOnly)return;
  const block=path?.match(/^\/slides\/\d+\/(?:blocks\/\d+|title)(?=\/|$)/)?.[0];
  if(block)failedBlocks.add(block);else slideIssue=true;
 };
 const warn=item=>{track(item.path);if(warnings.length<200)warnings.push(item);};
 const {layout,measure}=await preparePresentationLayout(spec,loadAsset,{issues:errors,onIssue:track});
 const presentation=options.diagnosticsOnly?null:structuredClone(spec),automatic_patch=[],automatic_adjustments=[];
 if(presentation)for(const key of ['context_id','context_revision','context_patch','page'])delete presentation[key];
 const cleanNumber=value=>Math.round(value*1e6)/1e6;
 if(presentation)for(const slide of layout.slides)for(const block of slide.blocks){
  const path=blockInfo.get(block)?.path,match=path?.match(/^\/slides\/(\d+)\/blocks\/(\d+)$/);
  if(!match){if(block._title)automatic_adjustments.push({path,kind:'automatic_title',font_size:block.font_size});continue;}
  const original=presentation.slides[Number(match[1])].blocks[Number(match[2])];
  for(const field of ['x','y','w','h',...(block.type==='image'?[]:['font_size'])]){
   if(!Number.isFinite(block[field]))continue;
   const value=cleanNumber(block[field]);
   if(original[field]===value)continue;
   automatic_adjustments.push({path:`${path}/${field}`,kind:field,from:original[field]??null,to:value});
   automatic_patch.push({op:Object.hasOwn(original,field)?'replace':'add',path:`${path}/${field}`,value});original[field]=value;
  }
  if(block.lines&&block.text!==(original.type==='text'?original.text:(original.items||[]).map(t=>'• '+t).join('\n')))automatic_adjustments.push({path,kind:'text_wrapping',lines:block.lines.length});
  if(block.type==='table')for(const [row,cells]of (original.rows||[]).entries())for(const [column,value]of cells.entries()){
   const wrapped=block.rows?.[row]?.[column];
   if(typeof wrapped==='string'&&wrapped!==cellText(value))automatic_adjustments.push({path:`${path}/rows/${row}/${column}`,kind:'table_text_wrapping',lines:wrapped.split('\n').length});
  }
 }
 for(const [slideIndex,slide] of layout.slides.entries()){
  const blocks=slide.blocks||[],info=blocks.map(block=>blockInfo.get(block)||{path:`/slides/${slideIndex}`,omitted:[]});
  if(slideInfo.get(slide)?.autoTitle){
   const top=blocks.findIndex(block=>!block._title&&(block.type==='text'||block.type==='bullets')&&block.y<1.1);
   if(top>=0)warn({path:`/slides/${slideIndex}/title`,message:`automatic title is added above ${info[top].path}; if that block is the heading, give it x <= 1.5, y <= 1.1, w >= 4 and font_size >= 28 or the same text as title, otherwise remove title or move the block`});
  }
  for(const [index,block] of blocks.entries()){
   if(info[index].omitted.length)warn({path:info[index].path,message:`${info[index].omitted.join(', ')} omitted; defaults x=0.6, y=1.35, w=12.1, h=4.8 are used`});
   for(let other=index+1;other<blocks.length;other++){
    const a=block,b=blocks[other];
    const w=Math.min(a.x+a.w,b.x+b.w)-Math.max(a.x,b.x),h=Math.min(a.y+a.h,b.y+b.h)-Math.max(a.y,b.y);
    if(w>.02&&h>.02){
    const issue={path:info[index].path,other_path:info[other].path,message:`blocks overlap by ${w.toFixed(2)} x ${h.toFixed(2)} in; move or resize one of them`};
    if(options.overlapsAreErrors){
     overlappingBlocks.add(issue.path);overlappingBlocks.add(issue.other_path);
     if(errors.length<200)errors.push(issue);
    }else warn(issue);
   }
   }
  }
 }
 for(const item of layout.font_adjustments||[])warn({path:item.path,message:`font_size ${item.requested_font_size} is reduced to ${item.font_size} to fit`+(item.suggested_h?`; use h >= ${item.suggested_h} in to keep ${item.requested_font_size}pt`+(item.fits_canvas?'':' (exceeds the canvas: split the content)'):''),...item});
 const page=Number.isInteger(spec.page)&&spec.page>=1&&spec.page<=layout.slides.length?spec.page:null;
 const scoped=list=>page?list.filter(item=>!item.path.startsWith('/slides/')||item.path.startsWith(`/slides/${page-1}/`)||item.path===`/slides/${page-1}`):list;
 const scopedErrors=scoped(errors),scopedWarnings=scoped(warnings);
 const affected=new Set([...scopedErrors,...scopedWarnings].flatMap(item=>[item.path,item.other_path]).filter(Boolean).map(path=>path.match(/^\/slides\/(\d+)/)?.[1]).filter(index=>index!==undefined));
 const layout_constraints=[];
 for(const [slideIndex,slide]of layout.slides.entries()){
  if(!affected.has(String(slideIndex)))continue;
  const blocks=[];
  for(const block of slide.blocks){
   const path=blockInfo.get(block)?.path,match=path?.match(/^\/slides\/(\d+)\/blocks\/(\d+)$/);if(!match)continue;
   const source=spec.slides[Number(match[1])].blocks[Number(match[2])],minimum=block.min_font_size??spec.theme?.min_font_size??8;
   let minimum_h;
   if(source.type==='text'||source.type==='bullets')minimum_h=requiredHeight(source.type==='text'?source.text:(source.items||[]).map(t=>'• '+t).join('\n'),block,source.padding??0,minimum,source.type==='bullets',measure).suggested_h;
   if(source.type==='table'&&spec.theme?.min_font_size!=null){
    const rows=source.rows||[],columns=Math.max(1,...rows.map(row=>row.length)),width=block.w/columns-.16;
    if(width>0)try{const heights=rows.flatMap(row=>row.map(value=>requiredHeight(cellText(value),{...block,w:width},0,minimum,false,measure).suggested_h));minimum_h=Math.ceil((Math.max(0,...heights.filter(Number.isFinite))+.16)*Math.max(1,rows.length)*100)/100;}catch{}
   }
   blocks.push({path,type:source.type,x:block.x,y:block.y,w:block.w,h:block.h,...(minimum_h?{minimum_h,max_y:cleanNumber(7.5-minimum_h),min_font_size:minimum}:{})});
  }
  const body=blocks.filter(block=>block.y>=1.1&&block.minimum_h),total=cleanNumber(body.reduce((sum,block)=>sum+block.minimum_h,0));
  layout_constraints.push({path:`/slides/${slideIndex}`,canvas:{w:13.333,h:7.5},blocks,single_column_minimum_h:total,body_height:5.85,requires_columns_or_condensing:total>5.85});
 }
 // Per-block checks count once even when many blocks collide or the report is truncated.
 const blockCount=layout.slides[0]?.blocks.length||0;
 const checks=options.diagnosticsOnly?{total:1+blockCount+(blockCount>1?blockCount:0),
  failed:failedBlocks.size+overlappingBlocks.size,slideIssue}:undefined;
 return {checks,ok:errors.length===0,slides_count:layout.slides.length,total_errors:errors.length,total_warnings:warnings.length,...(page?{page}:{}),errors:scopedErrors.slice(0,100),warnings:scopedWarnings.slice(0,100),...(presentation?{presentation,automatic_patch,automatic_adjustments}:{}),layout_constraints,
  repair_guidance:'Use layout_constraints for the entire affected slide. Never shrink h below minimum_h to remove an overlap. Move blocks within max_y, change columns, or condense visible text while keeping original notes and table cells. Another inspection without changed content returns the same warnings.',
  ...(scopedErrors.length>100||scopedWarnings.length>100||errors.length>=200||warnings.length>=200?{truncated:true}:{})};
}
export function drawChart(b,t){
 const series=b.series||[];if(!series.length)return '';
 const palette=[t.accent,t.foreground,t.muted];const all=series.flatMap(s=>s.values||[]);if(!all.every(Number.isFinite)||!series.every(s=>s.values?.length===s.labels?.length))throw new ToolInputError('Invalid chart data');
 const x=b.x*S+42,y=b.y*S+12,w=b.w*S-60,h=b.h*S-65;let out='';
 const labelSize=Math.max(11,(t.min_font_size||0)*4/3);
 const text=(s,tx,ty,size=Math.max(12,labelSize))=>`<text x="${tx}" y="${ty}" font-size="${size}" font-family="${escape(t.font)}" fill="#${t.foreground}">${escape(s)}</text>`;
 if(b.chart_type==='pie'){
  const values=series[0].values;const total=values.reduce((n,v)=>n+Math.max(0,v),0);if(!total)return '';
  const cx=x+w/2,cy=y+h/2,r=Math.min(w,h)/2;let angle=-Math.PI/2;
  values.forEach((v,i)=>{const next=angle+Math.max(0,v)/total*2*Math.PI;const sx=cx+r*Math.cos(angle),sy=cy+r*Math.sin(angle),ex=cx+r*Math.cos(next),ey=cy+r*Math.sin(next);out+=next-angle>=2*Math.PI-.001?`<circle cx="${cx}" cy="${cy}" r="${r}" fill="#${palette[i%3]}"/>`:`<path d="M ${cx} ${cy} L ${sx} ${sy} A ${r} ${r} 0 ${next-angle>Math.PI?1:0} 1 ${ex} ${ey} Z" fill="#${palette[i%3]}"/>`;angle=next;});
 }else{
  const min=Math.min(0,...all),max=Math.max(1,...all),range=max-min;const py=v=>y+h-(v-min)/range*h;const count=Math.max(...series.map(s=>s.values.length));
  out+=`<line x1="${x}" y1="${py(0)}" x2="${x+w}" y2="${py(0)}" stroke="#${t.muted}"/>`;
  series.forEach((s,j)=>{
   if(b.chart_type==='line')out+=`<polyline points="${s.values.map((v,i)=>`${x+(i+.5)*w/count},${py(v)}`).join(' ')}" fill="none" stroke="#${palette[j%3]}" stroke-width="3"/>`;
   else s.values.forEach((v,i)=>{const bw=w/count/(series.length+1);out+=`<rect x="${x+i*w/count+j*bw+4}" y="${Math.min(py(v),py(0))}" width="${bw*.85}" height="${Math.abs(py(v)-py(0))}" fill="#${palette[j%3]}"/>`;});
  });
  (series[0].labels||[]).forEach((v,i)=>{out+=text(String(v).slice(0,18),x+i*w/count,y+h+18,labelSize);});
 }
 series.forEach((s,i)=>{out+=`<rect x="${x+i*160}" y="${y+h+35}" width="12" height="12" fill="#${palette[i%3]}"/>`+text(s.name,x+i*160+17,y+h+46);});
 return out;
}
export async function renderPresentationPreview(spec,loadAsset,signal){
 const {layout,fontBuffers,measure,loadAsset:load}=await preparePresentationLayout(spec,loadAsset,{preview:true});const base=spec.style==='dark'?{font:'Arial',foreground:'F2F5FA',background:'182234',accent:'73B4FF',muted:'293C58'}:{font:'Arial',foreground:'202B3C',background:'FFFFFF',accent:'2058A5',muted:'E7EEF8'};
 const t={...base,...spec.theme};for(const k of ['foreground','background','accent','muted'])t[k]=color(t[k],base[k]);
 const pages=[];let total=0;
 for(let index=0;index<layout.slides.length;index++){
    if(signal){await new Promise(resolve=>setImmediate(resolve));signal.throwIfAborted();}
  if(spec.page!=null&&index!==spec.page-1)continue;
  const slide=layout.slides[index];let body=`<rect width="${W}" height="${H}" fill="#${t.background}"/>`;
  for(const b of slide.blocks){
   const x=b.x*S,y=b.y*S,w=b.w*S,h=b.h*S;
   if(b.type==='text'||b.type==='bullets'){
    const size=b.font_size*4/3,advance=b.line_spacing*4/3,px=x+b.padding*S,py=y+b.padding*S;
    if(b.fill)body+=`<rect x="${x}" y="${y}" width="${w}" height="${h}" fill="#${b.fill}"/>`;
    body+=`<text x="${px}" y="${py+size}" font-family="${escape(t.font)}" font-size="${size}" font-weight="${b.bold?'700':'400'}" fill="#${b._title?t.accent:t.foreground}">`+b.lines.map((line,i)=>`<tspan x="${px}" y="${py+size+i*advance}">${escape(line)}</tspan>`).join('')+'</text>';
   }else if(b.type==='image'){
    const input=await load(b.file_id);const data=input.bytes||Buffer.from(input.data_base64,'base64');let media;
    if(data.subarray(0,8).equals(Buffer.from([137,80,78,71,13,10,26,10])))media='image/png';else if(data[0]===255&&data[1]===216&&data[2]===255)media='image/jpeg';else throw new ToolInputError('Only PNG/JPEG preview assets are supported');
    body+=`<image x="${x}" y="${y}" width="${w}" height="${h}" preserveAspectRatio="none" href="data:${media};base64,${data.toString('base64')}"/>`;
   }else if(b.type==='table'){
    const rows=b.rows||[];if(rows.length>50||rows.some(r=>r.length>20))throw new ToolInputError('Table exceeds supported dimensions');const cols=Math.max(1,...rows.map(r=>r.length));const rh=h/Math.max(1,rows.length),cw=w/cols;
    rows.forEach((row,r)=>row.forEach((cell,c)=>{
     body+=`<rect x="${x+c*cw}" y="${y+r*rh}" width="${cw}" height="${rh}" fill="#${t.background}" stroke="#${t.accent}"/>`;
     const fit=fitPreviewText(cellText(cell),{w:cw/S-.16,font_size:numeric(b.font_size,14),wrapOnly:true},false,measure);
     body+=`<text font-family="${escape(t.font)}" font-size="${fit.font_size*4/3}" fill="#${t.foreground}">`+fit.lines.map((line,i)=>`<tspan x="${x+c*cw+8}" y="${y+r*rh+fit.font_size*4/3*(i*1.22+1)}">${escape(line)}</tspan>`).join('')+'</text>';
    }));
   }else if(b.type==='chart'){body+=drawChart(b,t);}else throw new ToolInputError('Unsupported preview block');
  }
  const title=spec.slides[index].title||slide.blocks.find(b=>b.type==='text')?.text?.split('\n')[0]||`Слайд ${index+1}`;
  const png=await renderPNG(`<svg xmlns="http://www.w3.org/2000/svg" width="${W}" height="${H}" viewBox="0 0 ${W} ${H}">${body}</svg>`,fontBuffers);
  total+=png.length;if(total>16<<20)throw new ToolInputError('Preview exceeds 16 MiB');
  pages.push({key:slide.id||`slide-${index+1}`,position:index,title:String(title).slice(0,500),notes:slide.notes||'',media_type:'image/png',data_base64:png.toString('base64')});
 }
 return {format:'pages',pages};
}
