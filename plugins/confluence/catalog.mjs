import {ConfluenceProvider,trustSystemCAs} from './plugin.mjs';
import {catalogPages} from './knowledge.mjs';
try {
  trustSystemCAs();
  let raw='';
  for await (const chunk of process.stdin) { raw+=chunk; if(raw.length>1<<20)throw Error('Request too large'); }
  const input=JSON.parse(raw);
  if(input.field!=='space_keys')throw Error('Unknown catalog');
  const provider=new ConfluenceProvider(input.settings || {}),items=[];
  for await(const space of catalogPages(provider,'/rest/api/space?limit=100')) {
    if(!space.key || !space.name)throw Error('Incomplete space catalog');
    if(items.length>=5000)throw Error('Слишком много разделов Confluence');
    items.push({id:space.key,name:`${space.name} (${space.key})`});
  }
  process.stdout.write(JSON.stringify({items}));
} catch(error) { process.stdout.write(JSON.stringify({error:String(error.message || error)})); }
