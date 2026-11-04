const {test}=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs/promises'),path=require('node:path'),os=require('node:os');
const {EventEmitter}=require('node:events');
const {DesktopNotifications,notificationURL}=require('../desktop-notifications.cjs');
const id='11111111-2222-4333-8444-555555555555',revision='22222222-2222-4333-8444-555555555555';
async function fixture(t){
 const root=await fs.mkdtemp(path.join(os.tmpdir(),'secretary-notify-'));
 let focused=null,items=[];const shown=[],badges=[],receipts=[],opened=[];
 class Notification extends EventEmitter{static isSupported(){return true;}constructor(data){super();this.data=data;}show(){shown.push(this);}close(){this.emit('close');}}
 const electron={Notification,app:{dock:{setBadge(v){badges.push(v);}}},BrowserWindow:{getFocusedWindow:()=>focused},session:{defaultSession:{cookies:{get:async()=>[]}}}};
 const client=new DesktopNotifications({electron,platform:'darwin',stateFile:path.join(root,'state.json'),iconPath:'',open:i=>opened.push(i),fetchImpl:async(url,options)=>{
  if(url.endsWith('/delivered'))receipts.push(JSON.parse(options.body));
  return new Response(JSON.stringify({items,new_counts:{chat:1,results:2,tasks:3,delegations:4},has_more:false}));
 }});
 await client.load();client.origin='http://127.0.0.1:18000';client.stopped=false;
 t.after(async()=>{client.destroy();await fs.rm(root,{recursive:true,force:true});});
 return {client,shown,badges,receipts,opened,focus:v=>{focused=v;},items:v=>{items=v;}};
}
test('any focused app window suppresses banners without clearing unread badges',async t=>{
 const f=await fixture(t);f.items([{kind:'task',object_id:id,revision,title:'Учебная задача'}]);f.focus({name:'debug'});
 await f.client.refresh();assert.equal(f.shown.length,0);assert.equal(f.badges.at(-1),'10');assert.equal(f.receipts.length,1);
 f.focus(null);await f.client.refresh();assert.equal(f.shown.length,0,'suppressed revision must not be replayed');
});
test('background update shows native banner, opens exact object, deduplicates across restart',async t=>{
 const f=await fixture(t);f.items([{kind:'result',object_id:id,revision,title:'Учебный итог'}]);await f.client.refresh();
 assert.equal(f.shown.length,1);assert.equal(f.shown[0].data.title,'Обновление итогов встречи');
 f.shown[0].emit('click');assert.equal(f.opened[0].object_id,id);
 f.client.seen.clear();await f.client.load();await f.client.refresh();assert.equal(f.shown.length,1);
 f.items([{kind:'result',object_id:id,revision:id,title:'Обновлённый итог'}]);await f.client.refresh();assert.equal(f.shown.length,2);
 f.items([]);f.client.updateBadge({});assert.equal(f.badges.at(-1),'');
});
test('deep links accept only local origins, supported kinds and verified UUIDs',()=>{
 assert.match(notificationURL('http://127.0.0.1:18000',{kind:'chat',object_id:id,session_id:revision}),/chat_id=22222222/);
 for(const origin of ['https://example.test','http://localhost:18000','http://127.0.0.1:18000/'])
  assert.equal(notificationURL(origin,{kind:'task',object_id:id}),null);
 assert.equal(notificationURL('http://127.0.0.1:18000',{kind:'task',object_id:'../admin'}),null);
 assert.equal(notificationURL('http://127.0.0.1:18000',{kind:'chat',object_id:id}),null);
});
test('stop during a pending fetch prevents late banners and badge changes',async t=>{
 const f=await fixture(t);let release;f.client.fetch=()=>new Promise(resolve=>{release=resolve;});
 const pending=f.client.refresh();f.client.stop();release(new Response(JSON.stringify({items:[{kind:'task',object_id:id,revision}],new_counts:{tasks:1}})));await pending;
 assert.equal(f.shown.length,0);assert.equal(f.badges.length,0);
});
test('Windows overlay and Linux tray/launcher keep unread state while focused',async t=>{
 const {PNG}=require('pngjs');const bytes=PNG.sync.write(new PNG({width:22,height:22}));
 for(const platform of ['win32','linux']){
  const f=await fixture(t),overlays=[],launcher=[],tray=[];f.client.platform=platform;
  f.client.electron.nativeImage={createFromPath:()=>({resize(){return this;},toPNG:()=>bytes}),createFromBuffer:buffer=>({buffer})};
  f.client.electron.Tray=class{setToolTip(){}on(){}setContextMenu(){}setImage(value){tray.push(value);}destroy(){}};
  f.client.electron.Menu={buildFromTemplate:items=>items};
  f.client.electron.BrowserWindow.getAllWindows=()=>[{setOverlayIcon:(...args)=>overlays.push(args)}];
  f.client.electron.app.setBadgeCount=value=>launcher.push(value);
  f.focus({});f.client.updateBadge({results:7});f.client.updateBadge({});
  assert.equal(tray.length,2);
  if(platform==='win32'){assert.ok(overlays[0][0]);assert.equal(overlays[1][0],null);}
  else assert.deepEqual(launcher,[7,0]);
 }
});
test('main-process socket uses authenticated local origin, heartbeat and invalidation',async t=>{
 const f=await fixture(t);let socket,headers,url;
 f.client.electron.session.defaultSession.cookies.get=async()=>[{name:'session',value:'synthetic'}];
 f.client.socketFactory=(address,value)=>{url=address;headers=value;socket=new EventEmitter();socket.readyState=1;socket.send=value=>{socket.sent=value;};socket.terminate=()=>{};return socket;};
 await f.client.connect(f.client.generation);
 assert.equal(url,'ws://127.0.0.1:18000/api/v1/realtime');assert.equal(headers.Origin,f.client.origin);assert.equal(headers.Cookie,'session=synthetic');
 socket.emit('message',Buffer.from('{"type":"ping"}'));assert.equal(socket.sent,'pong');
 let count=0;f.client.refresh=async()=>{count++;};socket.emit('message',Buffer.from('{"type":"changed","topics":["results"]}'));assert.equal(count,1);
});
