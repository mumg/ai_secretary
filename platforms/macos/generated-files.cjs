'use strict';
const fs = require('node:fs/promises');
const path = require('node:path');
const os = require('node:os');
const { createHash, randomUUID } = require('node:crypto');
const { promisify } = require('node:util');
const execFile = promisify(require('node:child_process').execFile);
const { tr } = require('./i18n.cjs');

const channel = 'secretary:open-generated-file';
const maxBytes = 2 * 1024 * 1024 * 1024;
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
function filenameAllowed(value, extensions) {
  return typeof value === 'string' && Buffer.byteLength(value) <= 200 &&
    value === value.trim().replace(/[. ]+$/, '') &&
    !/[\\/:\x00-\x1f\x7f<>"|?*]/.test(value) &&
    !/^(?:CON|PRN|AUX|NUL|COM[1-9]|LPT[1-9])(?:[ .]|$)/i.test(value) &&
    (extensions ? extensions.includes(path.extname(value).toLowerCase()) : /\.(?:docx|xlsx|pptx|png|jpe?g|pdf|txt|md|csv|ya?ml|json)$/i.test(value));
}
// Only the host fetches and materializes an immutable generated artifact. The
// renderer supplies a UUID, never a URL, command or local destination.
function registerIPC(ipcMain, getContents, getOrigin, shell, tempRoot = os.tmpdir(), options = {}) {
  const copies = new Map(), pending = new Map(), selected = new Map();
  const local = origin => { try { const u=new URL(origin); return u.protocol==='http:'&&u.hostname==='127.0.0.1'; } catch { return false; } };
  function trusted(event) {
    const contents=getContents(), origin=getOrigin();
    try {
      const url=new URL(event.senderFrame?.url);
      return contents && event.sender===contents && event.senderFrame===contents.mainFrame && url.origin===origin &&
        ['http:','https:'].includes(url.protocol) && ['/app','/app/','/admin','/admin/'].includes(url.pathname);
    } catch { return false; }
  }
  async function transfer(writable, action) {
    const token=randomUUID(), directory=path.join(await fs.realpath(tempRoot),'AI-Secretary-transfer-'+token);
    await fs.mkdir(directory,{mode:0o700});
    try {
      await fs.writeFile(path.join(directory,'grant.json'),JSON.stringify({token}),{mode:0o600});
      // Only the local background service gets access to this one temporary
      // copy. Source files and their ACLs are never changed.
      if (process.platform==='win32') await execFile('icacls',[directory,'/grant',`*S-1-5-19:(OI)(CI)${writable?'M':'RX'}`,'/T'],{windowsHide:true});
      return await action({directory,token});
    } catch(error) { await fs.rm(directory,{recursive:true,force:true}); throw error; }
  }
  async function localRequest(route, body) {
    const response=await (options.fetch||globalThis.fetch)(getOrigin()+route,{method:'POST',redirect:'error',
      signal:AbortSignal.timeout(300000),headers:{'Content-Type':'application/json','X-Secretary-Desktop':'files-v1'},body:JSON.stringify(body)});
    if(!response.ok)throw Error('Local file transfer failed');return response.json();
  }
  async function supportedFormats() {
    const response=await (options.fetch||globalThis.fetch)(getOrigin()+"/api/v1/files/formats",{redirect:"error",signal:AbortSignal.timeout(10000)});
    if(!response.ok)throw Error("File formats unavailable");
    return Object.keys((await response.json()).extensions||{}).filter(ext=>/^\.[a-z][a-z0-9]{0,15}$/.test(ext));
  }
  async function remember(paths) {
    const extensions=await supportedFormats();
    if(!Array.isArray(paths)||paths.length>10)throw Error('Too many files');
    const files=[],pendingSelections=[];
    if(selected.size+paths.length>100)throw Error('Too many pending selections');
    for(const source of paths) {
      if(typeof source!=='string'||!path.isAbsolute(source)||!filenameAllowed(path.basename(source),extensions))throw Error('Unsupported file');
      const info=await fs.stat(source);
      if(!info.isFile()||info.size<1||info.size>maxBytes)throw Error('Invalid file size');
      const token=randomUUID();pendingSelections.push([token,{source,size:info.size}]);
      files.push({token,filename:path.basename(source),size_bytes:info.size});
    }
    for(const [token,file] of pendingSelections)selected.set(token,file);return {files};
  }
  ipcMain.handle('secretary:choose-chat-files',async event=>{
    if(!trusted(event)||!local(getOrigin())||!options.dialog)return {files:[],error:true};
    let extensions;try{extensions=(await supportedFormats()).map(ext=>ext.slice(1));}catch{return {files:[],error:true};}
    const result=await options.dialog.showOpenDialog({properties:['openFile','multiSelections'],filters:[{name:tr('Документы'),extensions}]});
    if(result.canceled)return {files:[]};
    try{return await remember(result.filePaths);}catch{return {files:[],error:true};}
  });
  ipcMain.handle('secretary:select-chat-files',async(event,paths)=>{
    if(!trusted(event)||!local(getOrigin()))return {files:[],error:true};
    try{return await remember(paths);}catch{return {files:[],error:true};}
  });
  ipcMain.handle('secretary:attach-chat-file',async(event,token,session)=>{
    if(!trusted(event)||!local(getOrigin())||typeof session!=='string'||!uuid.test(session)||!selected.has(token))return {error:true};
    const file=selected.get(token);
    if(file.saved?.session===session)return file.saved.metadata;
    try {
      return await transfer(false,async grant=>{
        await fs.copyFile(file.source,path.join(grant.directory,'payload'));
        await fs.chmod(path.join(grant.directory,'payload'),0o600);
        const metadata=await localRequest(`/api/v1/chat/sessions/${session}/files`,{...grant,filename:path.basename(file.source)});
        file.saved={session,metadata};await fs.rm(grant.directory,{recursive:true,force:true});return metadata;
      });
    }catch{return {error:true};}
  });
  ipcMain.handle('secretary:forget-chat-file',(event,token)=>{if(trusted(event))selected.delete(token);});
  async function materialize(contents, origin, id) {
    const previous = copies.get(id);
    if (previous) {
      const info = await fs.lstat(previous);
      if (!info.isFile() || info.isSymbolicLink()) throw Error('Invalid working copy');
      return previous; // Preserve edits made by the external application.
    }
    if(local(origin)) {
      return transfer(true,async grant=>{
        const metadata=await localRequest(`/api/v1/files/${id}/open-local`,grant);
        if(metadata.id!==id||!filenameAllowed(metadata.filename))throw Error('Invalid file metadata');
        const target=path.join(grant.directory,metadata.filename),info=await fs.lstat(target);
        if(!info.isFile()||info.isSymbolicLink())throw Error('Invalid working copy');
        copies.set(id,target);return target;
      });
    }
    const fetch = suffix => contents.session.fetch(`${origin}/api/v1/files/${id}${suffix}`, {
      redirect: 'error', signal: AbortSignal.timeout(300000),
    });
    const response = await fetch('');
    if (!response.ok) throw Error('File metadata unavailable');
    const metadata = await response.json();
    if (metadata.id !== id || !filenameAllowed(metadata.filename) ||
        !Number.isInteger(metadata.size_bytes) || metadata.size_bytes < 1 || metadata.size_bytes > maxBytes ||
        !/^[a-f0-9]{64}$/.test(metadata.sha256)) throw Error('Invalid generated file');
    const download = await fetch('/download');
    if (!download.ok || !download.body) throw Error('File unavailable');
    const directory = await fs.mkdtemp(path.join(tempRoot, 'AI-Secretary-file-'));
    await fs.chmod(directory, 0o700);
    const target = path.join(directory, metadata.filename);
    const output = await fs.open(target, 'wx', 0o600), hash = createHash('sha256');
    const reader = download.body.getReader(); let length = 0;
    try {
      while (true) {
        const part = await reader.read(); if (part.done) break;
        length += part.value.length;
        if (length > metadata.size_bytes) throw Error('File exceeds declared size');
        const chunk=Buffer.from(part.value); hash.update(chunk); await output.writeFile(chunk);
      }
      if (length !== metadata.size_bytes || hash.digest('hex') !== metadata.sha256) throw Error('File integrity check failed');
    } catch(error) { await output.close();await fs.rm(directory,{recursive:true,force:true});throw error; }
    finally { await output.close().catch(()=>{});await reader.cancel().catch(()=>{}); }
    copies.set(id, target);
    return target;
  }
  ipcMain.handle(channel, async (event, id) => {
    const contents = getContents(), origin = getOrigin();
    try {
      if (!trusted(event) || typeof id !== 'string' || !uuid.test(id))
        throw Error('Untrusted file request');
      // Coalesce double clicks without opening duplicate windows or copies.
      if (pending.has(id)) return await pending.get(id);
      const operation = (async () => {
        const target = await materialize(contents, origin, id);
        const error = await shell.openPath(target);
        if (error) throw Error('No application available');
        return { ok: true };
      })();
      pending.set(id, operation);
      try { return await operation; } finally { pending.delete(id); }
    } catch { return { ok: false }; }
  });
}
module.exports = { registerIPC, channel };
