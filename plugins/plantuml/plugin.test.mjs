import {before, test} from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {handlers} from './plugin.mjs';
import {createRenderer} from './renderer.mjs';
import {loadResources} from './build-resources.mjs';
import {runToolWorker} from '../../plugin-sdk/tools.mjs';

const source = '@startuml\nClient -> Service : Check\n@enduml';
let tools;
before(async () => {tools = handlers(createRenderer(await loadResources()));});

test('handler returns exactly the existing generic PNG preview envelope', async () => {
  const result = await tools.preview_plantuml({source, title: 'Учебная схема'});
  assert.equal(result.preview_output.format, 'pages');
  assert.equal(result.preview_output.pages.length, 1);
  const page = result.preview_output.pages[0];
  assert.equal(page.key, 'diagram');
  assert.equal(page.position, 0);
  assert.equal(page.title, 'Учебная схема');
  assert.equal(page.media_type, 'image/png');
  assert.equal(Buffer.from(page.data_base64, 'base64').toString('ascii', 1, 4), 'PNG');
  assert.equal(result.binary_output, undefined);
  assert.equal(result.download_url, undefined);
  assert.equal(result.source, undefined);
});

test('invalid requests fail with a known outcome and never create a preview', async () => {
  for (const args of [{source: ''}, {source, title: 'x'.repeat(501)}, {source, width: 10000}]) {
    await assert.rejects(tools.preview_plantuml(args), error => error.outcomeUnknown === false);
  }
});

test('ordinary SDK completion separates PNG bytes from the model-visible result', async () => {
  const controller = new AbortController();
  let completion;
  await runToolWorker({signal: controller.signal, pollMs: 1, handlers: tools,
    transport: {baseUrl: 'http://localhost', pluginId: 'synthetic', secret: 'a'.repeat(64), fetchImpl: async (url, options) => {
      if (url.endsWith('component-claim')) return {status: 200, json: async () => ({step: {id: 'step', component: 'synthetic:preview_plantuml',
        mode: 'live', lease_token: 'lease', parameters: {source}, file_transport: 'binary'}})};
      completion = JSON.parse(options.body);
      controller.abort();
      return {status: 200, json: async () => ({accepted: true})};
    }}});
  assert.deepEqual(Object.keys(completion.result).sort(), ['height', 'width']);
  assert.equal(completion.preview_output.format, 'pages');
  assert.equal(completion.outputs[0], 0);
  assert.equal(completion.binary_output, undefined);
});

test('declaration uses the existing pages transport without a fictitious export tool', async () => {
  const declarations = JSON.parse(await readFile(new URL('tools.json', import.meta.url)));
  assert.equal(declarations.length, 1);
  const tool = declarations[0];
  assert.equal(tool.id, 'preview_plantuml');
  assert.equal(tool.preview_format, 'pages');
  assert.equal(tool.preview_export_tool, undefined);
  assert.equal(tool.side_effects, true);
  assert.equal(tool.idempotent, true);
  assert.equal(tool.binary_output, undefined);
  assert.deepEqual(tool.input_schema.anyOf, [{required: ['source']}, {required: ['context_id', 'context_revision']}]);
});


test('SDK delivers bounded source validation diagnostics to the caller', async () => {
  const controller = new AbortController();
  let completion;
  await runToolWorker({signal: controller.signal, pollMs: 1, handlers: tools,
    transport: {baseUrl: 'http://localhost', pluginId: 'synthetic', secret: 'a'.repeat(64), fetchImpl: async (url, options) => {
      if (url.endsWith('component-claim')) return {status: 200, json: async () => ({step: {id: 'step', component: 'synthetic:preview_plantuml',
        mode: 'live', lease_token: 'lease', parameters: {source: ''}, file_transport: 'binary'}})};
      completion = JSON.parse(options.body);
      controller.abort();
      return {status: 200, json: async () => ({accepted: true})};
    }}});
  assert.match(completion.error, /^Invalid tool input: .*source/);
  assert.ok(completion.error.length < 900);
  assert.equal(completion.outcome_unknown, false);
  assert.equal(completion.preview_output, undefined);
});
