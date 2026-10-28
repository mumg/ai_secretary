const {test}=require('node:test');
const assert=require('node:assert/strict');
const {JSDOM}=require('jsdom');
const fs=require('node:fs'),path=require('node:path');
const root=path.resolve(__dirname,'../public');
const settle=()=>new Promise(resolve=>setTimeout(resolve,30));
test('person observations explain email matches and name ambiguity',async t=>{
 const dom=new JSDOM(fs.readFileSync(path.join(root,'index.html'),'utf8'),{url:'http://localhost/admin#persons',runScripts:'outside-only'});t.after(()=>dom.window.close());
 const w=dom.window,d=w.document,calls=[];
 const first={id:'11111111-1111-4111-8111-111111111111',display_name:'Примеров Павел Сергеевич',primary_email:'pavel@example.test'};
 const second={id:'22222222-2222-4222-8222-222222222222',display_name:'Павел Примеров <img src=x onerror=alert(1)>',primary_email:'another-pavel@example.test'};
 w.fetch=async(url,options)=>{
  calls.push({url,options});let result;
  if(url.includes('/observations'))result={items:[
   {name:'Павел Примеров',login:'PAVEL@EXAMPLE.TEST',email:'pavel@example.test',source_id:'synthetic-mts',source_label:'Synthetic chats',external_id:'synthetic-profile',resolution:{status:'matched',basis:'email',person:first}},
   {name:'Павел Примеров',source_id:'synthetic-mts',source_label:'Synthetic chats',resolution:{status:'ambiguous',basis:'name',candidates:[first,second]}},
   {email:'email-only@example.test',source_id:'synthetic-mts',resolution:{status:'matched',basis:'email',person:{display_name:'',primary_email:'email-only@example.test'}}}
  ]};
  else if(url.includes('/status'))result={persons:3,observations:3,pending_events:0};
  else result={items:[],has_more:false};
  return {ok:true,json:async()=>result};
 };
 d.querySelector('[data-person-directory]').classList.add('active');
 w.eval(fs.readFileSync(path.join(root,'assets/persons.js'),'utf8'));await settle();
 const rows=[...d.querySelectorAll('#directory-observations tbody tr')];
 assert.equal(rows.length,3);
 assert.match(rows[0].cells[2].textContent,/Сопоставлено: Примеров Павел Сергеевич · pavel@example.test/);
 assert.equal(rows[0].cells[3].textContent,'Почта');
 assert.equal((rows[0].cells[1].textContent.match(/pavel@example.test/gi)||[]).length,1);
 assert.match(rows[0].cells[1].textContent,/ID: synthetic-profile/);
 assert.match(rows[1].cells[2].textContent,/Неоднозначно/);
 assert.equal(rows[1].cells[3].textContent,'Имя и фамилия');
 const candidates=[...rows[1].cells[2].querySelectorAll('li')].map(n=>n.textContent);
 assert.deepEqual(candidates,[first.display_name+' · '+first.primary_email,second.display_name+' · '+second.primary_email]);
 assert.equal(d.querySelector('#directory-observations img'),null);
 assert.equal(rows[2].cells[2].textContent,'Сопоставлено: email-only@example.test');
 assert.ok(calls.every(c=>c.options.method==='GET'),'Explaining ambiguity must not silently choose or merge a person');
});
test('person directory shows provenance and ambiguity, checks transcripts and keeps source text inert',async t=>{
 const dom=new JSDOM(fs.readFileSync(path.join(root,'index.html'),'utf8'),{url:'http://localhost/admin#persons',runScripts:'outside-only'});t.after(()=>dom.window.close());
 const w=dom.window,d=w.document,calls=[];
 const person={id:'11111111-1111-4111-8111-111111111111',display_name:'Анна Примерова',primary_email:'anna@example.test',aliases:[{kind:'login',value:'anna.login'}]};
 w.fetch=async(url,options)=>{
  calls.push({url,options});let result;
  if(url.includes('/observations'))result={items:[{name:'<img src=x onerror=alert(1)>',source_label:'Synthetic Exchange',source_id:'exchange',external_id:'source-user',resolution:{status:'ambiguous',candidates:[]}}]};
  else if(url.includes('/status'))result={persons:1,observations:2,pending_events:10};
  else if(url.includes('/transcripts/'))result={checks:[{original:{name:'anna.login'},status:'matched',basis:'login',person}]};
  else if(options.method==='GET')result={items:[person],has_more:false};else result={saved:true};
  return {ok:true,json:async()=>result};
 };
 d.querySelector('[data-person-directory]').classList.add('active');
 w.eval(fs.readFileSync(path.join(root,'assets/persons.js'),'utf8'));await settle();
 assert.match(d.getElementById('directory-persons').textContent,/Анна Примерова/);
 assert.match(d.getElementById('directory-observations').textContent,/Неоднозначно/);
 assert.equal(d.getElementById('directory-observations').querySelector('img'),null);
 assert.match(d.getElementById('directory-status').textContent,/Ожидают включения: 10/);
 const form=d.getElementById('person-transcript');form.elements.id.value=person.id;form.dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));await settle();
 assert.match(d.getElementById('person-checks').textContent,/Сопоставлено/);
 assert.match(d.getElementById('person-checks').textContent,/anna@example.test/);
 assert.ok(calls.every(c=>c.options.method==='GET'),'Reading/checking must not silently confirm a mapping');
 const edit=d.getElementById('directory-persons').querySelector('form');edit.elements.name.value='Анна Тестовая';edit.dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));await settle();
 const changed=calls.find(c=>c.options.method==='PATCH');assert.equal(JSON.parse(changed.options.body).name,'Анна Тестовая');
});

test('settings people tab loads on demand, supports deep links and localizes only UI text',async t=>{
 for(const hash of ['', '#persons']){
  const dom=new JSDOM(fs.readFileSync(path.join(root,'index.html'),'utf8'),{url:'http://localhost/admin'+hash,runScripts:'outside-only'});t.after(()=>dom.window.close());
  const w=dom.window,d=w.document,calls=[];w.structuredClone=structuredClone;w.localStorage.setItem('secretary.language','en');
  w.fetch=async(url,options={})=>{
   calls.push(String(url));let result=[];
   if(url==='/api/v1/admin/settings')result={settings:{llm:{provider:'ollama',base_url:'http://localhost:11434',model:'synthetic-model'},identity:{},server:{timezone:'UTC'},calendar:{},communication_sources:{},worker:{},notifications:{},document_parser:{}}};
   else if(url==='/api/v1/persons/status')result={persons:1,observations:0,pending_events:0};
   else if(url.startsWith('/api/v1/persons/observations'))result={items:[]};
   else if(url.startsWith('/api/v1/persons?'))result={items:[{id:'11111111-1111-4111-8111-111111111111',display_name:'Персоны',primary_email:'synthetic@example.test',aliases:[]}],has_more:false};
   else if(url.endsWith('/status'))result={};
   else if(url.endsWith('/llm/models'))result={models:['synthetic-model']};
   return {ok:true,json:async()=>result};
  };
  for(const name of ['translations.js','i18n.js','admin.js','persons.js'])w.eval(fs.readFileSync(path.join(root,'assets',name),'utf8'));
  await settle();
  const button=d.querySelector('.tab[data-panel="persons"]');
  assert.equal(button.textContent,'People');
  const ids=[...d.querySelectorAll('[id]')].map(el=>el.id);assert.equal(new Set(ids).size,ids.length,'Settings IDs must be unique');
  if(!hash){assert.equal(calls.filter(url=>url.startsWith('/api/v1/persons')).length,0);button.click();await settle();}
  assert.equal(d.querySelectorAll('.panel.active').length,1);
  assert.equal(d.querySelector('.panel.active').id,'persons');
  assert.equal(d.querySelector('#persons h2').textContent,'People');
  assert.match(d.getElementById('directory-status').textContent,/People: 1/);
  assert.match(d.getElementById('directory-persons').textContent,/Персоны/,'Archive names must not be translated');
  assert.match(d.getElementById('directory-persons').textContent,/Save name/);
  assert.equal(calls.filter(url=>url.startsWith('/api/v1/persons?')).length,1,'One load per tab activation');
  d.querySelector('.tab[data-panel="dictionary"]').click();
  assert.equal(d.querySelector('.panel.active').id,'dictionary');
 }
});

test('address book search ignores stale results, keeps contact data inert and imports only on click',async t=>{
 const dom=new JSDOM(fs.readFileSync(path.join(root,'index.html'),'utf8'),{url:'http://localhost/admin#persons',runScripts:'outside-only'});t.after(()=>dom.window.close());
 const w=dom.window,d=w.document,calls=[];let release,imported=false;
 const contact={name:'Вымышленная Персона <img src=x>',email:'second@example.test',provider_id:'synthetic_exchange',provider_label:'Synthetic Exchange',phones:[{label:'BusinessPhone',value:'+10000000001'}]};
 w.fetch=async(url,options={})=>{
  calls.push({url,options});let result;
  if(url.includes('/address-book/search')){
   if(url.includes('First'))return new Promise(resolve=>{release=()=>resolve({ok:true,json:async()=>({items:[{...contact,name:'Stale contact',email:'first@example.test'}],complete:true,errors:[]})});});
   result={items:[contact],complete:false,truncated:true,errors:[{provider_label:'Synthetic unavailable'}]};
  }else if(url.endsWith('/address-book/contacts')){imported=true;result={saved:true};}
  else if(url.includes('/observations'))result={items:[]};
  else if(url.endsWith('/status'))result={persons:0,observations:0,pending_events:0};
  else result={items:imported?[{id:'11111111-1111-4111-8111-111111111111',display_name:'Вымышленная Персона',primary_email:contact.email,aliases:[]}]:[],has_more:false};
  return {ok:true,json:async()=>result};
 };
 d.querySelector('[data-person-directory]').classList.add('active');w.eval(fs.readFileSync(path.join(root,'assets/persons.js'),'utf8'));await settle();
 const form=d.getElementById('person-search');
 form.elements.query.value='First';form.dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));await settle();
 form.elements.query.value='Second';form.dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));await settle();
 assert.match(d.getElementById('address-book-contacts').textContent,/second@example.test/);
 assert.match(d.getElementById('address-book-message').textContent,/неполный/);
 assert.equal(d.querySelector('#address-book-contacts img'),null);
 release();await settle();assert.doesNotMatch(d.getElementById('address-book-contacts').textContent,/first@example.test|Stale contact/);
 assert.equal(calls.filter(c=>c.options.method==='POST').length,0);
 d.querySelector('#address-book-contacts button').click();await settle();await settle();
 const write=calls.find(c=>c.options.method==='POST');assert.deepEqual(JSON.parse(write.options.body),{provider_id:'synthetic_exchange',email:'second@example.test'});
 assert.equal(d.getElementById('address-book-results').hidden,true);assert.match(d.getElementById('directory-persons').textContent,/second@example.test/);
});
