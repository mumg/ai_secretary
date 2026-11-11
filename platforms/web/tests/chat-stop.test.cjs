const {test}=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs'),path=require('node:path'),vm=require('node:vm');
const {JSDOM}=require('jsdom');
const source=fs.readFileSync(path.join(__dirname,'../public/assets/app.js'),'utf8');
function setup(t,api){
 const dom=new JSDOM('<button id="chat-stop"></button><div id="chat-error"></div>');
 t.after(()=>dom.window.close());
 const state={chatSession:'a',chatRows:[{id:'one',status:'PROCESSING'},{id:'done',status:'COMPLETED'}]};
 const context=vm.createContext({state,api,$:id=>dom.window.document.getElementById(id),tr:(s,...args)=>s.replace(/\{(\d+)\}/g,(_,i)=>args[i]),errorBox:(id,text)=>{dom.window.document.getElementById(id).textContent=text;},failText:e=>e.message,renderChat(){},watchChatRows(){}});
 vm.runInContext(source.slice(source.indexOf('  let chatSubmission = null;'),source.indexOf(' function renderChat() {')),context);
 context.updateChatStop();
 return {context,state,button:dom.window.document.getElementById('chat-stop'),error:dom.window.document.getElementById('chat-error')};
}
test('stop dispatches immediately once and stays pending until acknowledged',async t=>{
 let finish,calls=0;
 const {context,state,button}=setup(t,(url,options)=>{calls++;assert.equal(url,'/chat/requests/one/control');assert.equal(JSON.parse(options.body).action,'cancel');return new Promise(resolve=>finish=resolve)});
 const pending=context.stopChat();
 assert.equal(calls,1);assert.equal(button.disabled,true);assert.equal(button.textContent,'Останавливаю…');
 assert.equal(state.chatRows[0].status,'PROCESSING');
 await context.stopChat();assert.equal(calls,1);
 finish({status:'FAILED',control_state:'CANCELLED'});await pending;
 assert.equal(state.chatRows[0].control_state,'CANCELLED');assert.equal(state.chatRows[1].status,'COMPLETED');assert.equal(button.disabled,true);
});
test('network failure does not claim success and allows retry',async t=>{
 const {context,state,button,error}=setup(t,async()=>{throw Error('offline')});
 await context.stopChat();assert.equal(state.chatRows[0].status,'PROCESSING');assert.equal(button.disabled,false);assert.match(error.textContent,/offline/);
});
test('stop marks an in-flight submission and leaves other sessions alone',async t=>{
 const {context,state,button}=setup(t,async()=>{throw Error('unexpected call')});
 state.chatRows=[];
 vm.runInContext("chatSubmission={session:'a',stopped:false}",context);
 context.updateChatStop();assert.equal(button.disabled,false);await context.stopChat();
 assert.equal(vm.runInContext('chatSubmission.stopped',context),true);
 state.chatSession='b';context.updateChatStop();assert.equal(button.disabled,true);assert.equal(button.textContent,'Стоп');
});
test('completion winning the cancellation race is displayed as completed',async t=>{
 const {context,state}=setup(t,async(url,options)=>{if(options){const e=Error('finished');e.status=409;throw e}return {status:'COMPLETED',answer:'готово'}});
 await context.stopChat();assert.equal(state.chatRows[0].status,'COMPLETED');assert.equal(state.chatRows[0].control_state,undefined);
});
