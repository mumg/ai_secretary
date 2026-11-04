'use strict';
const fs=require('node:fs/promises');
const path=require('node:path');
const {randomUUID}=require('node:crypto');
const WebSocket=require('ws');
const {PNG}=require('pngjs');
const kinds=new Set(['task','delegation','result','chat']);
const uuid=value=>typeof value==='string'&&/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(value);
function notificationURL(origin,item){
 let base;try{base=new URL(origin);}catch{return null;}if(base.protocol!=='http:'||base.hostname!=='127.0.0.1'||base.origin!==origin)return null;
 if(!kinds.has(item?.kind)||!uuid(item.object_id)||(item.kind==='chat'&&!uuid(item.session_id)))return null;
 const params=new URLSearchParams({tab:{task:'tasks',delegation:'delegations',result:'results',chat:'chat'}[item.kind]});
 if(item.kind==='chat'){params.set('chat','1');params.set('chat_id',item.session_id);params.set('chat_scope','*');}
 else{params.set('kind',item.kind);params.set('id',item.object_id);}
 return new URL('/app/#'+params,origin).href;
}
function badgeImages(nativeImage,iconPath){
 const base=nativeImage.createFromPath(iconPath).resize({width:22,height:22});
 function dot(image){
  const png=image?PNG.sync.read(image.toPNG()):new PNG({width:16,height:16});
  const cx=image?png.width-6:8,cy=image?6:8,r=image?5:7;
  for(let y=0;y<png.height;y++)for(let x=0;x<png.width;x++){
   const d=Math.hypot(x-cx,y-cy);if(d>r)continue;
   const i=(y*png.width+x)*4,c=d>r-1?[255,255,255]:[255,0,55];
   png.data[i]=c[0];png.data[i+1]=c[1];png.data[i+2]=c[2];png.data[i+3]=255;
  }
  return nativeImage.createFromBuffer(PNG.sync.write(png));
 }
 return {base,unread:dot(base),overlay:dot()};
}
class DesktopNotifications{
 constructor({electron,stateFile,iconPath,open,tr=s=>s,platform=process.platform,appId='net.muratov.secretary.desktop',fetchImpl,socketFactory,log=()=>{}}){
  Object.assign(this,{electron,stateFile,iconPath,open,tr,platform,log});
  this.fetch=fetchImpl||((...args)=>electron.net.fetch(...args));
  this.socketFactory=socketFactory||((url,headers)=>new WebSocket(url,{headers}));
  this.notifications=new Set();this.seen=new Set();this.generation=0;this.stopped=true;this.busy=false;this.again=false;this.retryDelay=1000;
  if(platform==='win32')electron.app.setAppUserModelId(appId);
 }
 async load(){
  try{const state=JSON.parse(await fs.readFile(this.stateFile,'utf8'));if(uuid(state.device_id)){this.device=state.device_id;this.seen=new Set(Array.isArray(state.seen)?state.seen.slice(-1000):[]);}}
  catch{/* First launch starts with a silent server baseline. */}
  if(!this.device)this.device=randomUUID();
  await this.save();
 }
 async save(){
  const value=JSON.stringify({device_id:this.device,seen:[...this.seen].slice(-1000)});
  this.persist=(this.persist||Promise.resolve()).catch(()=>{}).then(async()=>{
   await fs.mkdir(path.dirname(this.stateFile),{recursive:true,mode:0o700});
   await fs.writeFile(this.stateFile+'.tmp',value,{mode:0o600});
   await fs.rename(this.stateFile+'.tmp',this.stateFile);
  });
  return this.persist;
 }
 setupTray(){
  if(this.platform==='darwin'||this.tray)return;
  this.images=badgeImages(this.electron.nativeImage,this.iconPath);
  this.tray=new this.electron.Tray(this.images.base);
  this.tray.setToolTip(this.tr('AI Секретарь'));
  this.tray.on('click',()=>this.open(null));
  this.tray.setContextMenu(this.electron.Menu.buildFromTemplate([
   {label:this.tr('Открыть приложение'),click:()=>this.open(null)},
   {type:'separator'},{label:this.tr('Выйти из приложения'),click:()=>this.electron.app.quit()}
  ]));
 }
 updateBadge(counts){
  const count=['chat','tasks','delegations','results','review'].reduce((sum,key)=>sum+Math.min(1000000,Math.max(0,Math.floor(Number(counts?.[key])||0))),0);
  const label=this.tr('Непрочитанных элементов: {0}').replace('{0}',String(count));
  if(this.platform==='darwin')this.electron.app.dock?.setBadge(count?(count>999?'999+':String(count)):'');
  else{
   try{this.setupTray();this.tray?.setImage(count?this.images.unread:this.images.base);this.tray?.setToolTip(this.tr('AI Секретарь')+' · '+label);}catch(error){this.log(error.name);}
   if(this.platform==='win32'&&this.images)for(const win of this.electron.BrowserWindow.getAllWindows())win.setOverlayIcon(count?this.images.overlay:null,label);
   else this.electron.app.setBadgeCount(count);
  }
  this.count=count;
 }
 async start(origin){
  const url=new URL(origin);if(url.protocol!=='http:'||url.hostname!=='127.0.0.1'||url.origin!==origin)throw Error('Invalid desktop notification origin');
  this.stop();this.origin=origin;this.stopped=false;const generation=this.generation;
  if(!this.device)try{await (this.loading??=this.load());}catch(error){this.loading=null;throw error;}
  if(generation!==this.generation)return;
  try{this.setupTray();}catch(error){this.log(error.name);}
  this.connect(generation);
 }
 async request(endpoint,body){
  const response=await this.fetch(this.origin+'/api/v1'+endpoint,{method:body?'POST':'GET',headers:{Origin:this.origin,...(body?{'Content-Type':'application/json'}:{})},credentials:'include',body:body?JSON.stringify(body):undefined,redirect:'error',signal:AbortSignal.timeout(15000)});
  if(!response.ok)throw Error('Notification API unavailable');return response.json();
 }
 async connect(generation){
  if(this.stopped||generation!==this.generation)return;
  try{
   const registered=await this.request('/ui/desktop-notifications/register',{device_id:this.device});
   if(this.stopped||generation!==this.generation)return;
   this.updateBadge(registered.new_counts);
   const cookies=await this.electron.session.defaultSession.cookies.get({url:this.origin});
   if(this.stopped||generation!==this.generation)return;
   const headers={Origin:this.origin};if(cookies.length)headers.Cookie=cookies.map(c=>c.name+'='+c.value).join('; ');
   const socket=this.socketFactory(this.origin.replace(/^http/,'ws')+'/api/v1/realtime',headers);this.socket=socket;
   this.lastMessage=Date.now();
   socket.on('open',()=>{if(generation!==this.generation||this.socket!==socket)return;this.retryDelay=1000;void this.refresh(generation);});
   socket.on('message',data=>{
    if(generation!==this.generation||this.socket!==socket||data.length>1024*1024)return;
    this.lastMessage=Date.now();let message;try{message=JSON.parse(String(data));}catch{return;}
    if(message.type==='status'&&message.data?.new_counts){const previous=this.count;this.updateBadge(message.data.new_counts);if(this.count>previous)void this.refresh(generation);return;}
    if(message.type==='ping'){if(socket.readyState===1)socket.send('pong');return;}
    if(message.type==='changed'&&Array.isArray(message.topics)&&message.topics.some(t=>['all','tasks','delegations','results','chat','review'].includes(t)))void this.refresh(generation);
   });
   socket.on('error',()=>{});
   socket.on('close',()=>{if(generation!==this.generation||this.stopped||this.socket!==socket)return;this.socket=null;clearInterval(this.watchdog);this.reconnect(generation);});
   this.watchdog=setInterval(()=>{if(Date.now()-this.lastMessage>60000)socket.terminate();},20000);this.watchdog.unref?.();
  }catch(error){this.log(error.name);this.reconnect(generation);}
 }
 reconnect(generation){
  if(this.stopped||generation!==this.generation||this.retryTimer)return;
  this.retryTimer=setTimeout(()=>{this.retryTimer=null;void this.connect(generation);},this.retryDelay);this.retryTimer.unref?.();this.retryDelay=Math.min(this.retryDelay*2,30000);
 }
 async refresh(generation=this.generation){
  if(this.stopped||generation!==this.generation)return;
  if(this.busy){this.again=true;return;}this.busy=true;
  try{
   do{
    this.again=false;
    const snapshot=await this.request('/ui/desktop-notifications/'+this.device);
    if(this.stopped||generation!==this.generation)return;
    this.updateBadge(snapshot.new_counts);
    const items=(Array.isArray(snapshot.items)?snapshot.items:[]).filter(i=>kinds.has(i.kind)&&uuid(i.object_id)&&uuid(i.revision)&&notificationURL(this.origin,i));
    const fresh=items.filter(i=>!this.seen.has(i.kind+':'+i.object_id+':'+i.revision));
    for(const i of fresh)this.seen.add(i.kind+':'+i.object_id+':'+i.revision);
    while(this.seen.size>1000)this.seen.delete(this.seen.values().next().value);
    if(fresh.length)await this.save();
    if(this.stopped||generation!==this.generation)return;
    // Focus is checked at presentation time, including settings/debug windows.
    if(!this.electron.BrowserWindow.getFocusedWindow())this.present(fresh);
    if(items.length)await this.request('/ui/desktop-notifications/'+this.device+'/delivered',{items:items.map(i=>({kind:i.kind,object_id:i.object_id,revision:i.revision}))});
    this.again=Boolean(snapshot.has_more)||this.again;
   }while(this.again&&!this.stopped&&generation===this.generation);
  }catch(error){this.log(error.name);this.socket?.terminate();this.reconnect(generation);}
  finally{if(generation===this.generation)this.busy=false;}
 }
 present(items){
  if(this.electron.BrowserWindow.getFocusedWindow()||!this.electron.Notification.isSupported())return;
  const labels={task:'Обновление задачи',delegation:'Обновление поручения',result:'Обновление итогов встречи',chat:'AI-чат: обработка завершена'};
  for(const kind of kinds){
   const group=items.filter(i=>i.kind===kind);if(!group.length)continue;
   const first=group[0];const body=group.length===1?String(first.title||'').slice(0,200):this.tr('Новых обновлений: {0}').replace('{0}',String(group.length));
   try{const notification=new this.electron.Notification({title:this.tr(labels[kind]),body,silent:false});this.notifications.add(notification);
   notification.on('click',()=>this.open(first));notification.on('close',()=>this.notifications.delete(notification));notification.on('failed',()=>this.notifications.delete(notification));
   notification.show();}catch(error){this.log(error.name);}
  }
 }
 stop(){
  this.stopped=true;this.generation++;this.busy=false;this.again=false;clearTimeout(this.retryTimer);this.retryTimer=null;clearInterval(this.watchdog);this.watchdog=null;
  const socket=this.socket;this.socket=null;socket?.terminate();
 }
 destroy(){this.stop();this.tray?.destroy();this.tray=null;for(const n of this.notifications)n.close();this.notifications.clear();}
}
module.exports={DesktopNotifications,notificationURL,badgeImages};
