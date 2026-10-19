'use strict';
// Synthetic subprocess for process lifecycle tests. No model data is loaded.
const http = require('node:http');
const fs = require('node:fs');
const args = process.argv.slice(2), value = flag => args[args.indexOf(flag) + 1];
const gpu = value('--gpu-layers') !== '0';
if (gpu && process.env.FAKE_LLAMA_MODE === 'startup-failure') process.exit(1);
if (gpu) process.stderr.write(process.env.FAKE_LLAMA_MODE === 'zero-offload' ? 'offloaded 0/9 layers to GPU\n' : 'offloaded 9/9 layers to GPU\n');
const key = fs.readFileSync(value('--api-key-file'), 'utf8').trim();
const server = http.createServer(async (req, res) => {
  if (req.url === '/health') { res.end('{}'); return; }
  if (req.headers.authorization !== 'Bearer ' + key) { res.writeHead(401); res.end('{}'); return; }
  if (gpu && process.env.FAKE_LLAMA_MODE === 'inference-failure') { res.writeHead(500); res.end('{}'); return; }
  const parts = []; for await (const part of req) parts.push(part);
  const body = JSON.parse(Buffer.concat(parts));
  res.setHeader('Content-Type', 'application/json');
  res.end(JSON.stringify({ data: body.input.map((_, index) => ({ index, embedding: [1, ...Array(767).fill(0)] })) }));
});
server.listen(Number(value('--port')), '127.0.0.1');
process.on('SIGTERM', () => { server.closeAllConnections(); server.close(() => process.exit(0)); });
