'use strict';
// The private service key lives in its own shared volume, never in the image.
const fs = require('node:fs/promises');
const path = require('node:path');
const crypto = require('node:crypto');
async function start() {
  const key = process.env.RAG_EMBEDDING_KEY_FILE || '/run/embedding/service-key';
  await fs.mkdir(path.dirname(key), { recursive: true, mode: 0o700 });
  try { await fs.writeFile(key, crypto.randomBytes(48).toString('hex'), { flag: 'wx', mode: 0o600 }); }
  catch (error) { if (error.code !== 'EEXIST') throw error; }
  if ((await fs.readFile(key, 'utf8')).trim().length < 32) throw Error('Invalid private service key');
  process.env.RAG_EMBEDDING_KEY_FILE = key;
  await require('./desktop.cjs').main();
}
start().catch(() => { console.error('Embedding service startup failed'); process.exit(1); });
