// PNG output. The vector scene is an internal rasterizer input only.
import {renderPNG} from './raster-runtime.mjs';
const escape=value=>String(value??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&apos;'}[c]));
const W=1280,H=720,S=96;
const color=(value,fallback)=>/^[0-9a-f]{6}$/i.test(value||'')?value:fallback;
const numeric=(v,fallback)=>Number.isFinite(v)?v:fallback;
const widthOf=text=>[...text].reduce((n,c)=>n+(/[il.,:;!'|\s]/.test(c)?.27:/[MWЖШЩЮФ@]/.test(c)?.85:.55),0);
export function fitPreviewText(text,{w,h,font_size=20},bullets=false){
 let size=font_size,lines=[];
 const wrap=()=>{
  lines=[];const available=Math.max(1,w*72/(size));
  for(const paragraph of String(text).split('\n')){
   if(!paragraph){lines.push('');continue;}
   let line='';
   for(const word of paragraph.split(/\s+/)){
    if(widthOf((line?line+' ':'')+word)<=available){line+=(line?' ':'')+word;continue;}
    if(line){lines.push(line);line='';}
    let rest=word;
    while(widthOf(rest)>available){let end=1;while(end<rest.length&&widthOf(rest.slice(0,end+1))<=available)end++;lines.push(rest.slice(0,end));rest=rest.slice(end);}
    line=rest;
   }
   if(line)lines.push(line);
  }
 };
 for(;;){wrap();if(lines.length*size*1.22+(bullets?12:0)<=h*72||size<=8)break;size=Math.max(8,size-.5);}
 if(lines.length*size*1.22>h*72+1)throw Error('Text does not fit the slide; split the content');
 return {text:lines.join('\n'),lines,font_size:size};
}
// Both SVG and PPTX receive these resolved coordinates and explicit line breaks.
export function presentationLayout(spec){
 const input=structuredClone(spec);
 for(const slide of input.slides||[]){
  const blocks=slide.blocks||[];
  const explicit=blocks.some(b=>b.type==='text'&&String(b.text||'').trim()&&numeric(b.font_size,20)>=28&&numeric(b.x,.6)<=1.5&&numeric(b.y,1.35)<=1.1&&numeric(b.w,12.1)>=4);
  if(slide.title&&!explicit)blocks.unshift({type:'text',text:slide.title,x:.6,y:.35,w:12.1,h:.7,font_size:30,bold:true,_title:true});
  delete slide.title;
  slide.blocks=blocks.map(b=>{
   const box={...b,x:numeric(b.x,.6),y:numeric(b.y,1.35),w:numeric(b.w,12.1),h:numeric(b.h,4.8)};
   if(box.x<0||box.y<0||box.w<=0||box.h<=0||box.x+box.w>13.334||box.y+box.h>7.501)throw Error('Slide block exceeds canvas');
   if(b.type==='text')Object.assign(box,fitPreviewText(b.text,box));
   if(b.type==='bullets')Object.assign(box,fitPreviewText((b.items||[]).map(t=>'• '+t).join('\n'),box,true));
   return box;
  });
 }
 return input;
}
function drawChart(b,t){
 const series=b.series||[];if(!series.length)return '';
 const palette=[t.accent,'47A88E','E0A145'];const all=series.flatMap(s=>s.values||[]);if(!all.every(Number.isFinite)||!series.every(s=>s.values?.length===s.labels?.length))throw Error('Invalid chart data');
 const x=b.x*S+42,y=b.y*S+12,w=b.w*S-60,h=b.h*S-65;let out='';
 const text=(s,tx,ty,size=12)=>`<text x="${tx}" y="${ty}" font-size="${size}" font-family="${escape(t.font)}" fill="#${t.foreground}">${escape(s)}</text>`;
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
  (series[0].labels||[]).forEach((v,i)=>{out+=text(String(v).slice(0,18),x+i*w/count,y+h+18,11);});
 }
 series.forEach((s,i)=>{out+=`<rect x="${x+i*160}" y="${y+h+35}" width="12" height="12" fill="#${palette[i%3]}"/>`+text(s.name,x+i*160+17,y+h+46);});
 return out;
}
export async function renderPresentationPreview(spec,loadAsset){
 const layout=presentationLayout(spec);const base=spec.style==='dark'?{font:'Arial',foreground:'F2F5FA',background:'182234',accent:'73B4FF',muted:'293C58'}:{font:'Arial',foreground:'202B3C',background:'FFFFFF',accent:'2058A5',muted:'E7EEF8'};
 const t={...base,...spec.theme};for(const k of ['foreground','background','accent','muted'])t[k]=color(t[k],base[k]);
 const fontBuffers=[];
 for(const resource of spec.theme?.fonts||[]){
  const data=Buffer.from((await loadAsset(resource.file_id)).data_base64,'base64');
  if(!["00010000","4f54544f","74746366"].includes(data.subarray(0,4).toString('hex')))throw Error('Expected TTF/OTF font bytes');
  fontBuffers.push(data);
 }
 const pages=[];let total=0;
 for(let index=0;index<layout.slides.length;index++){
  if(spec.page!=null&&index!==spec.page-1)continue;
  const slide=layout.slides[index];let body=`<rect width="${W}" height="${H}" fill="#${t.background}"/>`;
  for(const b of slide.blocks){
   const x=b.x*S,y=b.y*S,w=b.w*S,h=b.h*S;
   if(b.type==='text'||b.type==='bullets'){
    const size=b.font_size*4/3;
    body+=`<text x="${x}" y="${y+size}" font-family="${escape(t.font)}" font-size="${size}" font-weight="${b.bold?'700':'400'}" fill="#${b._title?t.accent:t.foreground}">`+b.lines.map((line,i)=>`<tspan x="${x}" y="${y+size+i*size*1.22}">${escape(line)}</tspan>`).join('')+'</text>';
   }else if(b.type==='image'){
    const input=await loadAsset(b.file_id);const data=Buffer.from(input.data_base64,'base64');let media;
    if(data.subarray(0,8).equals(Buffer.from([137,80,78,71,13,10,26,10])))media='image/png';else if(data[0]===255&&data[1]===216&&data[2]===255)media='image/jpeg';else throw Error('Only PNG/JPEG preview assets are supported');
    body+=`<image x="${x}" y="${y}" width="${w}" height="${h}" preserveAspectRatio="none" href="data:${media};base64,${data.toString('base64')}"/>`;
   }else if(b.type==='table'){
    const rows=b.rows||[];if(rows.length>50||rows.some(r=>r.length>20))throw Error('Table exceeds supported dimensions');const cols=Math.max(1,...rows.map(r=>r.length));const rh=h/Math.max(1,rows.length),cw=w/cols;
    rows.forEach((row,r)=>row.forEach((cell,c)=>{
     body+=`<rect x="${x+c*cw}" y="${y+r*rh}" width="${cw}" height="${rh}" fill="#${t.background}" stroke="#${t.accent}"/>`;
     const fit=fitPreviewText(String(cell),{w:cw/S-.16,h:rh/S-.08,font_size:numeric(b.font_size,14)});
     body+=`<text font-family="${escape(t.font)}" font-size="${fit.font_size*4/3}" fill="#${t.foreground}">`+fit.lines.map((line,i)=>`<tspan x="${x+c*cw+8}" y="${y+r*rh+fit.font_size*4/3*(i*1.22+1)}">${escape(line)}</tspan>`).join('')+'</text>';
    }));
   }else if(b.type==='chart'){body+=drawChart(b,t);}else throw Error('Unsupported preview block');
  }
  const title=spec.slides[index].title||slide.blocks.find(b=>b.type==='text')?.text?.split('\n')[0]||`Слайд ${index+1}`;
  const png=await renderPNG(`<svg xmlns="http://www.w3.org/2000/svg" width="${W}" height="${H}" viewBox="0 0 ${W} ${H}">${body}</svg>`,fontBuffers);
  total+=png.length;if(total>16<<20)throw Error('Preview exceeds 16 MiB');
  pages.push({key:slide.id,title:String(title).slice(0,500),notes:slide.notes||'',media_type:'image/png',data_base64:png.toString('base64')});
 }
 return {format:'slides',pages};
}
