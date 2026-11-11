const { test } = require('node:test');
const assert = require('node:assert/strict');
const { execFile } = require('node:child_process');
const { promisify } = require('node:util');
const fs = require('node:fs/promises');
const path = require('node:path');
const os = require('node:os');
const run = promisify(execFile);
const root = path.resolve(__dirname, '../..');
const electron = process.env.SECRETARY_EDITOR_TEST_RUNTIME || (process.platform === 'darwin'
  ? path.join(root, 'platforms/macos/node_modules/electron/dist/Electron.app/Contents/MacOS/Electron') : '');

// Exercise the real desktop worker with a different, synthetic editor format.
// A managed profile is essential: asynchronous profile deletion previously
// masked the premature Electron exit when the worker owned its profile.
test('desktop editor delivers complete large JSON before closing its last window',
  { skip: !electron, timeout: 60000 }, async () => {
    for (const size of [16384, 1048576]) {
      const directory = await fs.mkdtemp(path.join(os.tmpdir(), 'secretary-editor-output-'));
      try {
        const assets = path.join(directory, 'assets');
        await fs.mkdir(assets);
        // Real plugin editors declare their charset; without it Chromium sniffs
        // the file locale and the non-ASCII marker arrives already mangled.
        await fs.writeFile(path.join(assets, 'editor.html'), '<!doctype html><meta charset="utf-8"><script>window.SecretaryEditor={execute:(_op,args)=>({data_base64:"x".repeat(args.size),marker:"Конец ответа"})};</script>');
        const job = { root: assets, profile_directory: path.join(directory, 'profile'),
          entrypoint: 'editor.html', operation: 'preview', arguments: { size } };
        const promise = run(electron, [path.join(root, 'platforms/macos/editor-worker.cjs')],
          { encoding: 'utf8', maxBuffer: 24 << 20, timeout: 25000, env: { ...process.env, ELECTRON_ENABLE_LOGGING: '0' } });
        promise.child.stdin.end(JSON.stringify(job));
        const { stdout } = await promise;
        const prefix = 'SECRETARY_EDITOR_RESULT:';
        const frames = stdout.split('\n').filter(line => line.startsWith(prefix));
        assert.equal(frames.length, 1, 'one complete protocol response');
        const response = JSON.parse(frames[0].slice(prefix.length));
        assert.equal(response.result.data_base64, 'x'.repeat(size));
        assert.equal(response.result.marker, 'Конец ответа');
      } finally {
        await fs.rm(directory, { recursive: true, force: true });
      }
    }
  });
