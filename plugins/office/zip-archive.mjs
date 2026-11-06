import {zipSync,unzipSync,strToU8,strFromU8} from 'fflate';

// The in-memory ZIP contract used by the pinned ExcelJS and PptxGenJS versions.
// No browser polyfills, workers, filesystem access or JSZip runtime are needed.
const MAX_PART=16<<20,MAX_TOTAL=64<<20,MAX_FILES=10000;
function safeName(name){
 if(typeof name!=='string'||!name||name.startsWith('/')||/[\\\0]/.test(name)||name.split('/').some(part=>part==='..'||part==='__proto__'))
  throw Error('Unsafe ZIP path');
 return name;
}
async function bytes(value,options={}){
 value=await value;
 if(typeof value==='string'){
  if(options.base64){
   const clean=value.replace(/[\t\r\n ]/g,'');
   if(clean.length%4!==0||!/^[A-Za-z0-9+/]*={0,2}$/.test(clean))throw Error('Invalid base64 ZIP input');
   return Buffer.from(clean,'base64');
  }
  return options.binary?Buffer.from(value,'latin1'):strToU8(value);
 }
 if(value instanceof ArrayBuffer)return new Uint8Array(value);
 if(ArrayBuffer.isView(value))return new Uint8Array(value.buffer,value.byteOffset,value.byteLength);
 if(Array.isArray(value))return Uint8Array.from(value);
 if(typeof Blob!=='undefined'&&value instanceof Blob)return new Uint8Array(await value.arrayBuffer());
 throw Error('Unsupported ZIP input');
}
function output(data,type,mimeType){
 switch(type){
  case 'uint8array':return data;
  case 'nodebuffer':return Buffer.from(data);
  case 'arraybuffer':return data.buffer.slice(data.byteOffset,data.byteOffset+data.byteLength);
  case 'array':return Array.from(data);
  case 'base64':return Buffer.from(data).toString('base64');
  case 'binarystring':return Buffer.from(data).toString('latin1');
  case 'blob':return new Blob([data],{type:mimeType||'application/zip'});
  default:throw Error('Unsupported ZIP output type: '+type);
 }
}
function level(compression='STORE'){
 if(compression==='STORE')return 0;
 if(compression==='DEFLATE')return 6;
 throw Error('Unsupported ZIP compression');
}
class Entry{
 constructor(name,data,options){this.name=name;this.dir=options.dir||name.endsWith('/');this.data=data;this.options=options;}
 async async(type){
  const data=await bytes(this.data,this.options);
  return type==='string'||type==='text'?strFromU8(data):output(data,type);
 }
}
export default class ZipArchive{
 constructor(files=Object.create(null),prefix=''){this.files=files;this.prefix=prefix;}
 file(name,data,options={}){
  name=safeName(this.prefix+name);
  if(arguments.length===1)return this.files[name]??null;
  this.files[name]=new Entry(name,data,options);
  return this;
 }
 folder(name){
  const prefix=safeName(this.prefix+name.replace(/\/?$/,'/'));
  this.files[prefix]=new Entry(prefix,new Uint8Array(),{dir:true});
  return new ZipArchive(this.files,prefix);
 }
 async generateAsync(options={}){
  const archive=Object.create(null);let total=0;
  const entries=Object.values(this.files);
  if(entries.length>=MAX_FILES)throw Error('Too many ZIP parts');
  for(const entry of entries){
   const data=await bytes(entry.data,entry.options);total+=data.length;
   if(data.length>=0xffffffff||total>=0xffffffff)throw Error('ZIP64 output is unsupported');
   archive[entry.name]=[data,{level:level(entry.options.compression??options.compression),...(entry.options.date?{mtime:entry.options.date}:{})}];
  }
  const data=zipSync(archive);
  return output(data,options.type==='string'?'binarystring':options.type,options.mimeType);
 }
 static async loadAsync(value,options={}){return new ZipArchive().loadAsync(value,options);}
 async loadAsync(value,options={}){
  const raw=await bytes(value,options);
  if(raw.length<22||raw.length>MAX_PART)throw Error('Invalid or oversized ZIP input');
  const names=new Set();let total=0;
  const contents=unzipSync(raw,{filter:entry=>{
   safeName(entry.name);total+=entry.originalSize;
   if(names.has(entry.name)||names.size>=MAX_FILES||entry.originalSize>MAX_PART||total>MAX_TOTAL||![0,8].includes(entry.compression))
    throw Error('Unsafe ZIP expansion');
   names.add(entry.name);return true;
  }});
  for(const [name,data] of Object.entries(contents))this.file(name,data,{dir:name.endsWith('/')});
  return this;
 }
}
