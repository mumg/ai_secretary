// PNG output. The vector scene is an internal rasterizer input only.
import {renderPNG,createTextMeasurer} from './raster-runtime.mjs';
import {imageSize} from 'image-size';
import {ToolInputError} from '../../plugin-sdk/tools.mjs';
const escape=value=>String(value??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&apos;'}[c]));
const W=1280,H=720,S=96;
const color=(value,fallback)=>/^[0-9a-f]{6}$/i.test(value||'')?value:fallback;
const numeric=(v,fallback)=>Number.isFinite(v)?v:fallback;
const widthOf=text=>[...text].reduce((n,c)=>n+(/[il.,:;!'|\s]/.test(c)?.27:/[MWЖШЩЮФ@]/.test(c)?.85:.55),0);
class TextHeightError extends ToolInputError {
 constructor(message,requiredHeight){super(message);this.requiredHeight=requiredHeight;}
}
export function fitPreviewText(text,{w,h,font_size=20,bold=false,min_font_size=8},bullets=false,measure){
 if(font_size<min_font_size)throw new ToolInputError(`font_size ${font_size} is below minimum ${min_font_size}`);
 let size=font_size,lines=[],correction=1,measureCorrections=0;
 const wrap=()=>{
  lines=[];const available=Math.max(1,w*72/(size));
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
  const ratio=measure?Math.max(0,...lines.map(line=>measure(line,bold)*size/(w*72))):0;
  if(ratio>1.001){
   if(++measureCorrections>8)throw new ToolInputError('Text does not fit the slide; split the content');
   correction*=ratio*1.01;continue;
  }
  if(lines.length*size*1.22+(bullets?12:0)>h*72){
   if(size<=min_font_size){
    const height=Math.ceil((lines.length*size*1.22+(bullets?12:0)+1)/72*100)/100;
    throw new TextHeightError(`Text does not fit at minimum ${min_font_size}pt; h=${h.toFixed(2)} in is too small. Use h >= ${height.toFixed(2)} in for ${lines.length} lines at w=${w.toFixed(2)} in (including 1pt safety). Enlarge this block's h if the canvas allows, otherwise split the content; move adjacent blocks as needed.`,height);
   }
   size=Math.max(min_font_size,size-.5);continue;
  }
  break;
 }
 if(lines.length*size*1.22>h*72+1)throw new ToolInputError('Text does not fit the slide; split the content');
 return {text:lines.join('\n'),lines,font_size:size,line_spacing:size*1.22};
}
// Both SVG and PPTX receive these resolved coordinates and explicit line breaks.
export function presentationLayout(spec,measure){
 const input=structuredClone(spec);
 if(!Array.isArray(input.slides)||input.slides.length<1||input.slides.length>100)throw new ToolInputError('A PowerPoint layout requires 1 to 100 slides');
 if(input.page!=null&&(!Number.isInteger(input.page)||input.page<1||input.page>input.slides.length))throw new ToolInputError('No such page in the layout');
 const keys=new Set();
 for(const [slideIndex,slide] of (input.slides||[]).entries()){
  slide.id=slide.id||`slide-${slideIndex+1}`;
  if(!/^[A-Za-z0-9][A-Za-z0-9_-]{0,79}$/.test(slide.id)||keys.has(slide.id))throw new ToolInputError('Slide IDs must be valid and unique');
  keys.add(slide.id);
  const blocks=slide.blocks||[];
  const titleText=String(slide.title||'').trim().replace(/\s+/gu,' ');
  const explicit=blocks.some(b=>b.type==='text'&&String(b.text||'').trim()&&(String(b.text).trim().replace(/\s+/gu,' ')===titleText||numeric(b.x,.6)<=1.5&&numeric(b.y,1.35)<=1.1&&numeric(b.font_size,20)>=28&&numeric(b.w,12.1)>=4));
  if(slide.title&&!explicit)blocks.unshift({type:'text',text:slide.title,x:.6,y:.35,w:12.1,h:.7,font_size:30,bold:true,_title:true});
  delete slide.title;
  slide.blocks=blocks.map((b,blockIndex)=>{
   const box={...b,x:numeric(b.x,.6),y:numeric(b.y,1.35),w:numeric(b.w,12.1),h:numeric(b.h,4.8)};
   if(box.x<0||box.y<0||box.w<=0||box.h<=0||box.x+box.w>13.334||box.y+box.h>7.501)throw new ToolInputError('Slide block exceeds canvas');
   const minimum=input.theme?.min_font_size??8;
   if(!Number.isFinite(minimum)||minimum<8||minimum>80)throw new ToolInputError('theme.min_font_size must be between 8 and 80');
   const pageNumber=b.type==='text'&&b.role==='page_number';
   if(pageNumber&&!/^[0-9]{1,3}$/.test(String(b.text).trim()))throw new ToolInputError('page_number requires an integer page label');
   box.min_font_size=pageNumber?8:minimum;
   if(b.type!=='image'&&b.font_size!=null&&b.font_size<box.min_font_size)throw new ToolInputError(`/slides/${slideIndex}/blocks/${blockIndex}/font_size: ${b.font_size} is below theme.min_font_size ${minimum}`);
   try {
    if(b.type==='text'||b.type==='bullets'){
     if(b.fill!==undefined&&(typeof b.fill!=='string'||!/^[0-9a-f]{6}$/i.test(b.fill)))throw new ToolInputError('fill must be a six-digit HEX color without #');
     const padding=b.padding??0;
     if(!Number.isFinite(padding)||padding<0||padding>1)throw new ToolInputError('padding must be between 0 and 1 inch');
     if(box.w<=2*padding||box.h<=2*padding)throw new ToolInputError('padding leaves no text area; enlarge w/h or reduce padding');
     box.padding=padding;
     if(b.fill!==undefined)box.fill=b.fill.toUpperCase();
     box.font_size=numeric(b.font_size,Math.max(20,box.min_font_size));
     try{
      Object.assign(box,fitPreviewText(b.type==='text'?b.text:(b.items||[]).map(t=>'• '+t).join('\n'),{...box,w:box.w-2*padding,h:box.h-2*padding},b.type==='bullets',measure));
     }catch(error){
      if(error instanceof TextHeightError&&padding>0){
       const height=Math.ceil((error.requiredHeight+2*padding)*100)/100;
       throw new TextHeightError(`Text does not fit at minimum ${box.min_font_size}pt; outer h=${box.h.toFixed(2)} in is too small. Use h >= ${height.toFixed(2)} in including padding ${padding} in on each side, at outer w=${box.w.toFixed(2)} in. Enlarge this block's h within the canvas or split the content; preserve the font minimum.`,height);
      }
      throw error;
     }
    }
    if(b.type==='table'&&input.theme?.min_font_size!=null){
     const rows=b.rows||[],cols=Math.max(1,...rows.map(row=>row.length));
     const cell={w:box.w/cols-.16,h:box.h/Math.max(1,rows.length)-.16,min_font_size:minimum};
     if(cell.w<=0)throw new ToolInputError('Table w leaves no content width after cell padding; increase w');
     let size=numeric(b.font_size,Math.max(14,minimum));
     const heightErrors=[];
     const fits=rows.flatMap(row=>row.map(value=>{
      try{return fitPreviewText(String(value),{...cell,font_size:size},false,measure);}
      catch(error){if(!(error instanceof TextHeightError))throw error;heightErrors.push(error);return {font_size:minimum};}
     }));
     if(heightErrors.length){
      const height=Math.ceil((Math.max(...heightErrors.map(error=>error.requiredHeight))+.16)*Math.max(1,rows.length)*100)/100;
      throw new ToolInputError(`Table text does not fit at minimum ${minimum}pt; table h=${box.h.toFixed(2)} in is too small. Use h >= ${height.toFixed(2)} in for ${rows.length} uniform rows including cell padding at table w=${box.w.toFixed(2)} in. Enlarge this table's h within the canvas or split the rows; preserve all cells.`);
     }
     size=Math.min(size,...fits.map(fit=>fit.font_size));
     box.font_size=size;
     box.rows=rows.map(row=>row.map(value=>fitPreviewText(String(value),{...cell,font_size:size},false,measure).text));
    }
   }catch(error){
    if(error instanceof ToolInputError)throw new ToolInputError(`/slides/${slideIndex}/blocks/${blockIndex}: ${error.message}`);
    throw error;
   }

   return box;
  });
 }
 return input;
}
export async function preparePresentationLayout(spec,loadAsset){
 const cache=new Map();
 const load=async id=>{if(!cache.has(id)){if(!loadAsset)throw new ToolInputError('Asset loader required');cache.set(id,Promise.resolve(loadAsset(id)));}return cache.get(id);};
 const fontBuffers=[];
 for(const resource of spec.theme?.fonts||[]){
  const input=await load(resource.file_id);const data=input.bytes||Buffer.from(input.data_base64,'base64');
  if(!["00010000","4f54544f","74746366"].includes(data.subarray(0,4).toString('hex')))throw new ToolInputError('Expected TTF/OTF font bytes');
  fontBuffers.push(data);
 }
 const measure=await createTextMeasurer(spec.theme?.font||'Arial',fontBuffers);
 const layout=presentationLayout(spec,measure);
 for(const slide of layout.slides)for(const block of slide.blocks){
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
 }
 return {layout,fontBuffers,measure,loadAsset:load};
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
export async function renderPresentationPreview(spec,loadAsset){
 const {layout,fontBuffers,measure,loadAsset:load}=await preparePresentationLayout(spec,loadAsset);const base=spec.style==='dark'?{font:'Arial',foreground:'F2F5FA',background:'182234',accent:'73B4FF',muted:'293C58'}:{font:'Arial',foreground:'202B3C',background:'FFFFFF',accent:'2058A5',muted:'E7EEF8'};
 const t={...base,...spec.theme};for(const k of ['foreground','background','accent','muted'])t[k]=color(t[k],base[k]);
 const pages=[];let total=0;
 for(let index=0;index<layout.slides.length;index++){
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
     const fit=fitPreviewText(String(cell),{w:cw/S-.16,h:rh/S-.08,font_size:numeric(b.font_size,14),min_font_size:b.min_font_size??8},false,measure);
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
