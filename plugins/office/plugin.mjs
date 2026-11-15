import {runToolWorker,ToolInputError} from '../../plugin-sdk/tools.mjs';
import * as office from './engine.mjs';
import {renderPresentationPreview,inspectPresentation} from './presentation-preview.mjs';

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
  try{return await fn(args,{read,save});}catch(error){error.outcomeUnknown=false;throw error;}
 };
 const result={list_styles:async()=>({styles:office.styles,custom_theme:'Можно передать theme с font, foreground, background, accent и muted; цвета RRGGBB.'})};
 for(const [id,read] of Object.entries({extract_text:office.extractText,inspect_file:office.inspectFile,read_docx:office.readDocx,read_xlsx:office.readXlsx,read_pptx:office.readPptx}))
  result[id]=wrap(async(args,io)=>{const input=await io.read(args.file_id);return read(input.bytes||Buffer.from(input.data_base64,'base64'),args);});
 for(const [format,create] of Object.entries({docx:office.createDocx,xlsx:office.createXlsx,pptx:office.createPptx}))
  result['create_'+format]=wrap(async(args,io)=>{
   if(!args.filename?.toLowerCase().endsWith('.'+format))throw new ToolInputError(`/filename: a file name ending with .${format} is required`);
   const report={};
   const output=io.save(await create(args,io.read,report));
   return {...output,format,...(format==='xlsx'?{formulas_recalculated:false}:{}),...(format==='pptx'&&args.theme?.font?{viewing_requirements:[`Для просмотра PPTX с заданным оформлением нужен установленный шрифт ${args.theme.font}. Шрифты в PPTX не встроены.`]}:{}),...(report.font_adjustments?{font_adjustments:report.font_adjustments}:{})};
  });
 result.preview_pptx=wrap(async(args,io)=>({preview_output:await renderPresentationPreview(args,io.read)}));
 result.inspect_pptx=wrap(async(args,io)=>inspectPresentation(args,io.read));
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
