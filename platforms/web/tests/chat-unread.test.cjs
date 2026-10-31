const {test}=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
const {JSDOM}=require('jsdom');
const tick=()=>new Promise(resolve=>setImmediate(resolve));
function fixture(t,handler){
 const dom=new JSDOM('<div id="scroll"><div id="host"></div></div>',{url:'http://localhost/app/',runScripts:'outside-only',pretendToBeVisual:true});
 const w=dom.window,d=w.document,host=d.getElementById('host'),scroller=d.getElementById('scroll'),calls=[],viewed=[];
 let visible=true,hidden=false,frames=[];
 w.requestAnimationFrame=fn=>(frames.push(fn),frames.length);w.cancelAnimationFrame=()=>{};
 Object.defineProperty(d,'hidden',{get:()=>hidden});
 const rect=(top,bottom)=>({top,bottom,left:0,right:500,width:500,height:bottom-top});
 scroller.getBoundingClientRect=()=>rect(0,500);
 w.eval(fs.readFileSync(path.join(__dirname,'../public/assets/chat-unread.js'),'utf8'));
 const controller=w.SecretaryChatUnread.create({host,scroller,isVisible:()=>visible,api:async(url,options)=>{assert.equal(typeof options.body,'string');calls.push({url,options});const decoded={...options,body:JSON.parse(options.body)};return handler?handler(url,decoded):{request:{id:url.split('/')[3],read_revision:decoded.body.result_revision}};},onViewed:(result,session)=>viewed.push({result,session})});
 t.after(()=>{controller.destroy();dom.window.close();});
 return {w,d,host,controller,calls,viewed,set visible(v){visible=v;},set hidden(v){hidden=v;},
  row(id,revision=1,seen=0,top=100,bottom=200){const article=d.createElement('article');article.dataset.requestId=id;article.dataset.resultRevision=revision;article.dataset.readRevision=seen;article.innerHTML='<div class="answer">Synthetic answer</div>';article.querySelector('.answer').getBoundingClientRect=()=>rect(top,bottom);host.append(article);return article;},
  async flush(session){controller.refresh(session);const run=frames;frames=[];run.forEach(fn=>fn());await tick();}};
}
test('only visible results in the active chat are read, not background fetches or offscreen history',async t=>{
 const f=fixture(t);f.row('visible');f.row('above',1,0,-200,-100);f.row('below',1,0,700,800);f.row('already-read',1,1);
 f.visible=false;await f.flush('first');assert.equal(f.calls.length,0);
 f.visible=true;f.hidden=true;await f.flush('first');assert.equal(f.calls.length,0);
 f.hidden=false;await f.flush('first');assert.equal(f.calls.length,1);assert.match(f.calls[0].url,/visible\/viewed$/);assert.equal(f.viewed[0].session,'first');
 await f.flush('first');assert.equal(f.calls.length,1,'re-render must not send duplicate receipts');
 f.host.replaceChildren();f.row('other-session');await f.flush('second');assert.equal(f.viewed[1].session,'second');
});
test('a pending old receipt cannot acknowledge the next result version or a different session',async t=>{
 let resolve;const f=fixture(t,(_url,options)=>new Promise(r=>{resolve=()=>r({request:{id:'turn',read_revision:options.body.result_revision}});}));
 const row=f.row('turn');await f.flush('first');await f.flush('first');assert.equal(f.calls.length,1);
 const oldResolve=resolve;row.dataset.resultRevision=2;await f.flush('first');assert.equal(f.calls.length,2);assert.equal(JSON.parse(f.calls[1].options.body).result_revision,2);
 const newResolve=resolve;f.host.replaceChildren();await f.flush('second');oldResolve();await tick();assert.equal(f.viewed[0].session,'first');assert.equal(f.viewed[0].result.request.read_revision,1);
 newResolve();await tick();assert.equal(f.viewed[1].result.request.read_revision,2);
});
test('a failed receipt leaves the result unread and retries on the next visible refresh',async t=>{
 let fail=true;const f=fixture(t,(_url,options)=>{if(fail)throw Error('Offline');return {request:{id:'turn',read_revision:options.body.result_revision}};});f.row('turn');
 await f.flush('first');assert.equal(f.viewed.length,0);fail=false;await f.flush('first');assert.equal(f.calls.length,2);assert.equal(f.viewed.length,1);
});
test('an entire chat outside the viewport never consumes results',async t=>{
 const f=fixture(t);f.row('tall-answer',1,0,-100,2000);
 f.d.getElementById('scroll').getBoundingClientRect=()=>({top:1000,bottom:1500,left:0,right:500,width:500,height:500});
 await f.flush('first');assert.equal(f.calls.length,0);
});
