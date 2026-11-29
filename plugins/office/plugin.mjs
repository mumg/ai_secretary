import {runToolWorker,ToolInputError} from '../../plugin-sdk/tools.mjs';
import * as office from './engine.mjs';
import {renderPresentationPreview} from './presentation-preview.mjs';
import {createDraft,draftLayout,draftRevision,openDraft,slideIndex,replaceSlide,inspectSlide,requireInspectedSlides} from './presentation-drafts.mjs';

// Pure transformations. The host supplies bytes and stores output bytes; this
// plugin never lists, reads or writes host files and has no configuration.
export function handlers() {
 const wrap=fn=>async(args,execution={})=>{
  const read=async id=>{
   if(execution.workspace)return {file:execution.workspace.input(id),bytes:await execution.workspace.read(id)};
   const input=execution.binaryInputs?.[id];
   if(!input||typeof input.data_base64!=='string')throw new Error('Input bytes were not supplied by the host');
   return input;
  };
  const save=data=>{
   if(!Buffer.isBuffer(data)||!data.length||data.length>2**31)throw new Error('Output exceeds 2 GiB');
   return {binary_output:execution.workspace?{bytes:data}:{data_base64:data.toString('base64')}};
  };
  try{return await fn(args,{read,save},execution);}catch(error){error.outcomeUnknown=false;throw error;}
 };
 const result={list_styles:async()=>({styles:office.styles,custom_theme:'Можно передать theme с font, foreground, background, accent и muted; цвета RRGGBB.'})};
 for(const [id,read] of Object.entries({extract_text:office.extractText,inspect_file:office.inspectFile,read_document:office.readDocx,read_sheet:office.readXlsx,read_presentation:office.readPptx}))
  result[id]=wrap(async(args,io)=>{const input=await io.read(args.file_id);return read(input.bytes||Buffer.from(input.data_base64,'base64'),args);});
 for(const [id,format,create] of [
  ['create_document','docx',office.createDocx],['create_sheet','xlsx',office.createXlsx],
 ])
  result[id]=wrap(async(args,io)=>{
   if(!args.filename?.toLowerCase().endsWith('.'+format))throw new ToolInputError(`/filename: a file name ending with .${format} is required`);
   const output=io.save(await create(args,io.read));
   return {...output,format,...(format==='xlsx'?{formulas_recalculated:false}:{})};
  });
 result.create_presentation=wrap((args,io,execution)=>createDraft(args,execution,io.read));
 result.get_presentation_slide=wrap(async(args,_,execution)=>{
  const draft=openDraft(args,execution),index=slideIndex(draft,args.slide_number);
  return {resource_id:args.resource_id,draft_revision:draftRevision(draft),slide_number:args.slide_number,slide_revision:draft.slide_revisions[index],slide:draft.spec.slides[index]};
 });
 result.put_presentation_slide=wrap((args,io,execution)=>replaceSlide(args,execution,io.read));
 result.inspect_presentation_slide=wrap((args,_,execution)=>inspectSlide(args,execution));
 result.save_presentation=wrap(async(args,io,execution)=>{
  if(!args.filename?.toLowerCase().endsWith('.pptx'))throw new ToolInputError('/filename: требуется имя файла с расширением .pptx');
  const draft=openDraft(args,execution);
  requireInspectedSlides(draft);
  const report={};
  const output=io.save(await office.createPptx(draftLayout(draft.spec),draft.read,report));
  return {...output,format:'pptx',resource_id:args.resource_id,draft_revision:draftRevision(draft),
   ...(draft.spec.theme?.font?{viewing_requirements:[`Для просмотра PPTX нужен установленный шрифт ${draft.spec.theme.font}. Шрифты в PPTX не встроены.`]}:{}),
   ...(report.font_adjustments?{font_adjustments:report.font_adjustments}:{})};
 });
 result.preview_presentation=wrap(async(args,_,execution)=>{
  const draft=openDraft(args,execution);
  if(args.slide_number!==undefined)slideIndex(draft,args.slide_number);
  return {resource_id:args.resource_id,draft_revision:draftRevision(draft),
   preview_output:await renderPresentationPreview({...draftLayout(draft.spec),page:args.slide_number},draft.read)};
 });
 result.extract_image=wrap(async(args,io)=>{
  if(!/\.(png|jpe?g)$/i.test(args.filename)||!/\.(png|jpe?g)$/i.test(args.part)||/\.png$/i.test(args.filename)!==/\.png$/i.test(args.part))throw new Error('Expected PNG/JPEG filename');
  const input=await io.read(args.file_id);return io.save(office.extractImage(input.bytes||Buffer.from(input.data_base64,'base64'),args.part));
 });
 return result;
}
async function main(){
 const transport={baseUrl:process.env.SECRETARY_PLUGIN_BASE_URL,pluginId:process.env.SECRETARY_PLUGIN_ID,secret:process.env.SECRETARY_PLUGIN_SECRET};
 await runToolWorker({transport,handlers:handlers(),onError:error=>console.error(JSON.stringify({event:'Office tool failed',error_type:error.name}))});
}
if(process.env.SECRETARY_PLUGIN_ID)main().catch(()=>{process.exitCode=1;});
