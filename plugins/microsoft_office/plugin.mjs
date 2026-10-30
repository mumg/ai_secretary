import {readFile} from 'node:fs/promises';
import {createSignedTransport} from '../../plugin-sdk/index.mjs';
import {runToolWorker} from '../../plugin-sdk/tools.mjs';
import * as office from './engine.mjs';

export function handlers(transport,settings={}) {
  const api=Object.fromEntries(['List','Read','Write'].map(name=>[name.toLowerCase(),createSignedTransport({...transport,resource:'files'+name})]));
  const wrap=fn=>async (args,execution)=>{
    let saving=false;
    const lease={step_id:execution.stepId,lease_token:execution.leaseToken};
    const assets=new Map();
    const read=async id=>{if(!assets.has(id)){if(assets.size>=20)throw new Error('Too many image assets');assets.set(id,api.read({...lease,file_id:id}));}return assets.get(id);};
    const save=async (data,filename=args.filename)=>{
      if(!Buffer.isBuffer(data)||data.length>16<<20)throw new Error('Output exceeds 16 MiB');
      saving=true;
      const result=await api.write({...lease,filename,destination:args.destination,project_id:args.project_id,data_base64:data.toString('base64')});
      return {...result,status:'saved'};
    };
    try {return await fn({...args,style:args.style||settings.default_style||'business'},{read,save,list:()=>api.list({...lease,offset:args.offset||0})});}
    catch(error){error.outcomeUnknown=saving;throw error;}
  };
  const result={list_styles:async()=>({styles:office.styles,custom_theme:'Можно передать theme с font, foreground, background, accent и muted; цвета RRGGBB.'})};
  result.list_files=wrap((_,api)=>api.list());
  for(const [id,read] of Object.entries({extract_text:office.extractText,inspect_file:office.inspectFile,read_docx:office.readDocx,read_xlsx:office.readXlsx,read_pptx:office.readPptx})) {
    result[id]=wrap(async(args,api)=>read(Buffer.from((await api.read(args.file_id)).data_base64,'base64'),args));
  }
  for(const [format,create] of Object.entries({docx:office.createDocx,xlsx:office.createXlsx,pptx:office.createPptx})) {
    result['create_'+format]=wrap(async(args,api)=>{
      if(!args.filename?.toLowerCase().endsWith('.'+format))throw new Error('Output extension does not match the tool');
      const previous=(await api.list()).operation_file;if(previous)return {...previous,status:'saved'};
      const file=await api.save(await create(args,api.read));
      return {...file,format,...(format==='xlsx'?{formulas_recalculated:false}:{})};
    });
  }
  result.extract_image=wrap(async(args,api)=>{
    if(!/\.(png|jpe?g)$/i.test(args.filename)||!/\.(png|jpe?g)$/i.test(args.part)||/\.png$/i.test(args.filename)!==/\.png$/i.test(args.part))throw new Error('Expected PNG/JPEG filename');
    const previous=(await api.list()).operation_file;if(previous)return {...previous,status:'saved'};
    return api.save(office.extractImage(Buffer.from((await api.read(args.file_id)).data_base64,'base64'),args.part));
  });
  return result;
}
async function main() {
 const settings=JSON.parse(await readFile(process.env.SECRETARY_PLUGIN_CONFIG_FILE,'utf8'));
 const transport={baseUrl:process.env.SECRETARY_PLUGIN_BASE_URL,pluginId:process.env.SECRETARY_PLUGIN_ID,secret:process.env.SECRETARY_PLUGIN_SECRET};
 await runToolWorker({transport,handlers:handlers(transport,settings),onError:error=>console.error(JSON.stringify({event:'Office tool failed',error_type:error.name}))});
}

if(process.env.SECRETARY_PLUGIN_ID) main().catch(()=>{process.exitCode=1;});
