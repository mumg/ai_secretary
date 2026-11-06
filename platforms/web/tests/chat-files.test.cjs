const {test}=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
const {JSDOM}=require('jsdom');
function fixture(t,native) {
 const dom=new JSDOM('<div id="pane"><div id="list"></div><button id="pick"></button><input id="input" type="file" multiple></div>',{url:'http://localhost/app/',runScripts:'outside-only'});
 t.after(()=>dom.window.close());const w=dom.window,d=w.document;w.SecretaryDesktopFiles=native;
 w.eval(fs.readFileSync(path.join(__dirname,'../public/assets/chat-files.js'),'utf8'));
 let key='one',fail=false;const uploads=[],errors=[];
 const files=w.SecretaryChatFiles.create({pane:d.getElementById('pane'),list:d.getElementById('list'),button:d.getElementById('pick'),input:d.getElementById('input'),getKey:()=>key,onError:error=>errors.push(error),async upload(session,file){uploads.push({session,file});if(fail)throw Error('Upload failed');return {id:'saved-'+file.name};}});
 files.render();return {w,d,files,uploads,errors,setKey(value){key=value;files.render();},fail(value){fail=value;}};
}
test('paperclip and drop keep files local until send and allow removing them',async t=>{
 const f=fixture(t);let picked=0;f.d.getElementById('input').click=()=>picked++;f.d.getElementById('pick').click();assert.equal(picked,1);
 const file=new f.w.File(['Synthetic text'],'overview.txt');const drop=new f.w.Event('drop',{bubbles:true,cancelable:true});Object.defineProperty(drop,'dataTransfer',{value:{types:['Files'],files:[file]}});
 f.d.getElementById('pane').dispatchEvent(drop);assert.equal(drop.defaultPrevented,true);assert.equal(f.uploads.length,0);assert.match(f.d.getElementById('list').textContent,/overview.txt/);
 f.d.querySelector('#list button').click();assert.equal(f.files.items().length,0);assert.equal(f.uploads.length,0);
 f.files.add([file]);assert.deepEqual(Array.from(await f.files.collect('session')),['saved-overview.txt']);assert.equal(f.uploads.length,1);
 await f.files.collect('session');assert.equal(f.uploads.length,1);
});
test('attachment drafts remain separate by conversation and survive failed sending',async t=>{
 const f=fixture(t);f.files.add([new f.w.File(['a'],'first.txt')]);f.setKey('two');assert.equal(f.files.items().length,0);
 f.files.add([new f.w.File(['b'],'second.txt')]);f.setKey('one');assert.match(f.d.getElementById('list').textContent,/first.txt/);assert.doesNotMatch(f.d.getElementById('list').textContent,/second.txt/);
 f.fail(true);await assert.rejects(f.files.collect('one'));assert.equal(f.files.items().length,1);
 f.fail(false);await f.files.collect('one');assert.equal(f.files.items().length,1);f.files.clear('one');assert.equal(f.files.items().length,0);
});
test('native paperclip passes opaque tokens to the local broker without HTTP upload',async t=>{
 const calls=[],forgot=[];const f=fixture(t,{async choose(){return {files:[{token:'opaque',filename:'overview.pptx',size_bytes:4}]};},async attach(token,session){calls.push({token,session});return {id:'native-file'};},forget(token){forgot.push(token);}});
 f.d.getElementById('pick').click();await new Promise(resolve=>setTimeout(resolve,0));assert.equal(f.uploads.length,0);assert.equal(calls.length,0);
 assert.deepEqual(Array.from(await f.files.collect('one')),['native-file']);assert.equal(f.uploads.length,0);assert.equal(calls.length,1);
 f.files.clear('one');assert.deepEqual(forgot,['opaque']);
});
test('attachments reject unsupported types, empty files and oversized batches before sending',t=>{
 const f=fixture(t);for(const file of [new f.w.File(['x'],'run.exe'),new f.w.File([],'empty.txt'),{name:'large.txt',size:2*1024*1024*1024+1}])f.files.add([file]);
 f.files.add(Array.from({length:11},(_,i)=>new f.w.File(['x'],`file-${i}.txt`)));
 assert.equal(f.files.items().length,0);assert.equal(f.uploads.length,0);assert.equal(f.errors.length,4);
});

test('file transport accepts a 2 GiB attachment without the previous batch cap',t=>{
 const f=fixture(t);f.files.add([{name:'large.txt',size:2*1024*1024*1024}]);
 assert.equal(f.files.items().length,1);assert.equal(f.errors.length,0);
});

test('architecture YAML and JSON attachments remain drafts until sent',async t=>{
 const f=fixture(t);
 const names=['product.yaml','system.YML','schema.json'];
 f.files.add(names.map(name=>new f.w.File(['name: Демонстрация'],name)));
 assert.equal(f.errors.length,0);assert.equal(f.files.items().length,3);assert.equal(f.uploads.length,0);
 assert.deepEqual(Array.from(await f.files.collect('one')),names.map(name=>'saved-'+name));
});
