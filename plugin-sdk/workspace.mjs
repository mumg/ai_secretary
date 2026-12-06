import path from 'node:path';
import {createReadStream, createWriteStream} from 'node:fs';
import {mkdir, readFile, rename, rm} from 'node:fs/promises';
import {pipeline} from 'node:stream/promises';
import {Readable, Transform} from 'node:stream';

export function createFileWorkspace(spec, signal) {
  if (!spec || !path.isAbsolute(spec.root)) throw new TypeError('A host file workspace is required');
  const resolve = relative => {
    if (typeof relative !== 'string' || !relative || relative.includes('\\') || path.posix.normalize(relative) !== relative || relative.startsWith('../') || path.isAbsolute(relative)) throw new TypeError('Invalid workspace file path');
    const file = path.resolve(spec.root, relative);
    if (!file.startsWith(spec.root + path.sep)) throw new TypeError('File is outside the plugin workspace');
    return file;
  };
  const input = id => {
    const item = spec.inputs?.[id];
    if (!item) throw new TypeError('The host did not supply this input file');
    return {...item.file, path: resolve(item.path)};
  };
  return {
    root: spec.root,
    cacheDirectory: resolve(spec.cache_directory),
    scopeDirectory: spec.scope_directory ? resolve(spec.scope_directory) : undefined,
    input,
    read: id => readFile(input(id).path, {signal}),
    readStream: id => createReadStream(input(id).path, {signal}),
    async writeOutput(data, name = 'result.bin') {
      if (typeof name !== 'string' || path.basename(name) !== name || /[\\/\x00]/.test(name)) throw new TypeError('A simple output filename is required');
      const relative = spec.output_directory + '/' + name, destination = resolve(relative);
      await mkdir(path.dirname(destination), {recursive:true, mode:0o700});
      let size = 0;
      const counter = new Transform({transform(chunk, encoding, done) {
        size += chunk.length;
        done(size > spec.max_file_bytes ? new Error('Output file exceeds 2 GiB') : null, chunk);
      }});
      const source = Buffer.isBuffer(data) || data instanceof Uint8Array ? Readable.from((function*(){for(let at=0;at<data.length;at+=1024*1024)yield data.subarray(at,at+1024*1024);})()) : data;
      try {
        await pipeline(source, counter, createWriteStream(destination+'.partial', {mode:0o600}), {signal});
        if (!size) throw new Error('Empty output file');
        await rename(destination+'.partial', destination);
      } catch(error) {await rm(destination+'.partial', {force:true});throw error;}
      return {path:relative};
    },
  };
}
