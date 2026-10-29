const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { JSDOM } = require('jsdom');
const root = path.resolve(__dirname, '../public');
const settle = () => new Promise(resolve => setTimeout(resolve, 20));

async function setup(t) {
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'index.html'), 'utf8'), { url: 'http://localhost/admin', runScripts: 'outside-only' });
  t.after(() => dom.window.close());
  const w = dom.window, sources = [], writes = [], tests = [];
  w.HTMLDialogElement.prototype.showModal = function () { this.open = true; };
  w.HTMLDialogElement.prototype.close = function () { this.open = false; };
  w.checkMtsExtension = () => {};
  w.HTMLElement.prototype.scrollIntoView = function () {};
  let failTest = false, failSave = false;
  w.fetch = async (url, options = {}) => {
    if (/\/sources\/[^/]+\/test$/.test(url)) {
      tests.push(url);
      if (failTest) return { ok: false, status: 502, json: async () => ({detail: 'Synthetic connection failure'}) };
      return {ok:true,json:async()=>({status:'ok'})};
    }
    if (/\/sources(?:\/[^/]+)?$/.test(url) && ['POST','PUT'].includes(options.method)) {
      const payload = JSON.parse(options.body); writes.push({method:options.method,payload});
      if (failSave) return {ok:false,status:422,json:async()=>({detail:'Synthetic save failure'})};
      const saved = {...payload,tags:[],credential_configured:Boolean(payload.credential),mcp:{tool_count:2,server_name:'synthetic-server'}};
      const index = sources.findIndex(s=>s.id===saved.id);
      if(index<0)sources.push(saved);else sources[index]=saved;
      return {ok:true,json:async()=>saved};
    }
    const value = url.endsWith('/sources') ? sources : url.endsWith('/tags') ? [] : {};
    return { ok: true, json: async () => value };
  };
  w.ConfigurationWidgets = {setChecking(){},get(){return null;}};
  w.eval(fs.readFileSync(path.join(root,'assets/admin.js'),'utf8'));
  await settle();
  const el=id=>w.document.getElementById(id);
  const field=name=>w.document.querySelector(`#sourceFields [data-setting="${name}"]`);
  w.openSourceDialog();el('sourceType').value='mcp';el('sourceType').dispatchEvent(new w.Event('change'));
  el('sourceId').value='synthetic_mcp';el('sourceLabel').value='Synthetic MCP';field('endpoint').value='https://mcp.example.test/mcp';
  return {w,el,field,writes,tests,sources,setFailure(kind,value){if(kind==='save')failSave=value;else failTest=value;}};
}

test('MCP source form discovers tools without mail history fields or credentials in unauthenticated mode', async t => {
  const {w,el,field,writes,tests} = await setup(t);
  assert.equal(el('sourceHistoryFields').hidden,true);
  assert.equal(el('sourceAssignmentDays').disabled,true);
  assert.equal(el('sourceLinkRules').hidden,true);
  assert.equal(el('sourceCredentialField').hidden,true);
  assert.equal(field('auth_header').disabled,true);
  assert.match(el('sourceFields').textContent,/LLM-чату/);
  await w.saveSource({preventDefault(){}});
  assert.equal(writes.length,1);
  assert.equal(tests.length,1);
  assert.equal(writes[0].payload.source_type,'mcp');
  assert.equal(writes[0].payload.credential,null);
  assert.deepEqual(writes[0].payload.settings,{endpoint:'https://mcp.example.test/mcp',transport:'streamable_http',auth_mode:'none',timeout_seconds:60});
  assert.equal(el('sourceDialog').open,false);
  assert.match(el('sourceList').textContent,/Инструментов MCP: 2/);
});

test('MCP auth preserves saved token and failed connection retries update the same source', async t => {
  const {w,el,field,writes,tests,setFailure} = await setup(t);
  field('auth_mode').value='header';field('auth_mode').dispatchEvent(new w.Event('change',{bubbles:true}));
  assert.equal(el('sourceCredentialField').hidden,false);
  assert.equal(field('auth_header').disabled,false);
  field('auth_header').value='X-API-Key';el('sourceCredential').value='synthetic-secret';
  setFailure('test',true);
  await w.saveSource({preventDefault(){}});
  assert.equal(el('sourceDialog').open,true);
  assert.match(el('sourceFormError').textContent,/Synthetic connection failure/);
  setFailure('test',false);el('sourceCredential').value='';
  await w.saveSource({preventDefault(){}});
  assert.deepEqual(writes.map(x=>x.method),['POST','PUT']);
  assert.equal(writes[1].payload.credential,null);
  assert.equal(writes[1].payload.settings.auth_header,'X-API-Key');
  assert.equal(tests.length,2);
  w.openSourceDialog({id:'synthetic_mcp',label:'Synthetic MCP',source_type:'mcp',enabled:false,tags:[],credential_configured:true,settings:{endpoint:'https://mcp.example.test/mcp',auth_mode:'bearer',transport:'sse',timeout_seconds:30}});
  assert.equal(field('transport').value,'sse');
  assert.equal(field('auth_mode').value,'bearer');
  assert.equal(el('sourceCredential').value,'');
  assert.equal(el('sourceClearCredentialField').hidden,false);
  el('sourceClearCredential').checked=true;
  await w.saveSource({preventDefault(){}});
  assert.equal(writes[2].payload.clear_credential,true);
  assert.equal(tests.length,2,'disabled source must not auto-connect');
});

test('MCP validation failure keeps new source in create mode', async t => {
  const {w,writes,setFailure} = await setup(t);
  setFailure('save',true);await w.saveSource({preventDefault(){}});
  setFailure('save',false);await w.saveSource({preventDefault(){}});
  assert.deepEqual(writes.map(x=>x.method),['POST','POST']);
});
