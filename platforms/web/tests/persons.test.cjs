const {test}=require('node:test');
const assert=require('node:assert/strict');
const {JSDOM}=require('jsdom');
const fs=require('node:fs'),path=require('node:path');
const root=path.resolve(__dirname,'../public');
const settle=()=>new Promise(resolve=>setTimeout(resolve,30));
test('person observations explain email matches and name ambiguity',async t=>{
 const dom=new JSDOM(fs.readFileSync(path.join(root,'persons.html'),'utf8'),{url:'http://localhost/admin/persons',runScripts:'outside-only'});t.after(()=>dom.window.close());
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
 w.eval(fs.readFileSync(path.join(root,'assets/persons.js'),'utf8'));await settle();
 const rows=[...d.querySelectorAll('#observations tbody tr')];
 assert.equal(rows.length,3);
 assert.match(rows[0].cells[2].textContent,/Сопоставлено: Примеров Павел Сергеевич · pavel@example.test/);
 assert.equal(rows[0].cells[3].textContent,'Почта');
 assert.equal((rows[0].cells[1].textContent.match(/pavel@example.test/gi)||[]).length,1);
 assert.match(rows[0].cells[1].textContent,/ID: synthetic-profile/);
 assert.match(rows[1].cells[2].textContent,/Неоднозначно/);
 assert.equal(rows[1].cells[3].textContent,'Имя и фамилия');
 const candidates=[...rows[1].cells[2].querySelectorAll('li')].map(n=>n.textContent);
 assert.deepEqual(candidates,[first.display_name+' · '+first.primary_email,second.display_name+' · '+second.primary_email]);
 assert.equal(d.querySelector('#observations img'),null);
 assert.equal(rows[2].cells[2].textContent,'Сопоставлено: email-only@example.test');
 assert.ok(calls.every(c=>c.options.method==='GET'),'Explaining ambiguity must not silently choose or merge a person');
});
test('person directory shows provenance and ambiguity, checks transcripts and keeps source text inert',async t=>{
 const dom=new JSDOM(fs.readFileSync(path.join(root,'persons.html'),'utf8'),{url:'http://localhost/admin/persons',runScripts:'outside-only'});t.after(()=>dom.window.close());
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
 w.eval(fs.readFileSync(path.join(root,'assets/persons.js'),'utf8'));await settle();
 assert.match(d.getElementById('persons').textContent,/Анна Примерова/);
 assert.match(d.getElementById('observations').textContent,/Неоднозначно/);
 assert.equal(d.getElementById('observations').querySelector('img'),null);
 assert.match(d.getElementById('directory-status').textContent,/Ожидают включения: 10/);
 const form=d.getElementById('person-transcript');form.elements.id.value=person.id;form.dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));await settle();
 assert.match(d.getElementById('person-checks').textContent,/Сопоставлено/);
 assert.match(d.getElementById('person-checks').textContent,/anna@example.test/);
 assert.ok(calls.every(c=>c.options.method==='GET'),'Reading/checking must not silently confirm a mapping');
 const edit=d.getElementById('persons').querySelector('form');edit.elements.name.value='Анна Тестовая';edit.dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));await settle();
 const changed=calls.find(c=>c.options.method==='PATCH');assert.equal(JSON.parse(changed.options.body).name,'Анна Тестовая');
});
