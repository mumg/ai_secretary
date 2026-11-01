const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const { spawn } = require('node:child_process');
const { once } = require('node:events');
const wrapper = path.resolve(__dirname, '../postgres-launch.sh');

test('PostgreSQL supervisor converts logout TERM to fast INT and waits for the child',
 {skip:process.platform==='win32',timeout:15000},async t=>{
 const directory=await fs.mkdtemp(path.join(os.tmpdir(),'secretary-postgres-stop-'));
 const ready=path.join(directory,'ready'),stopped=path.join(directory,'stopped');
 const program=`const fs=require('node:fs');process.on('SIGTERM',()=>{});process.on('SIGINT',()=>{setTimeout(()=>{fs.writeFileSync(${JSON.stringify(stopped)},'fast');process.exit(0)},100)});fs.writeFileSync(${JSON.stringify(ready)},String(process.pid));setInterval(()=>{},1000);`;
 const child=spawn('/bin/sh',[wrapper,process.execPath,'-e',program],{stdio:['ignore','pipe','pipe']});
 const done=once(child,'close');let pid;
 t.after(async()=>{child.kill('SIGKILL');if(pid)try{process.kill(pid,'SIGKILL')}catch{}await fs.rm(directory,{recursive:true,force:true});});
 for(let n=0;n<300;n++){try{pid=Number(await fs.readFile(ready,'utf8'));break}catch{await new Promise(r=>setTimeout(r,10));}}
 assert.ok(pid,'child did not start');child.kill('SIGTERM');
 const [code,signal]=await done;
 assert.equal(signal,null);assert.equal(code,0);assert.equal(await fs.readFile(stopped,'utf8'),'fast');
});

test('PostgreSQL supervisor preserves a database crash exit code',
 {skip:process.platform==='win32',timeout:10000},async()=>{
 const child=spawn('/bin/sh',[wrapper,process.execPath,'-e','process.exit(17)'],{stdio:'ignore'});
 const [code,signal]=await once(child,'close');assert.equal(signal,null);assert.equal(code,17);
});
