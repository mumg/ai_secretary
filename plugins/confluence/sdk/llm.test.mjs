import test from 'node:test';
import assert from 'node:assert/strict';
import { PluginClient, createLLMTransport } from './index.mjs';

test('plugin controls the prompt and receives an analysis result', async () => {
  const calls = [];
  const transport = createLLMTransport({
    baseUrl: 'http://127.0.0.1:18000', pluginId: 'sample_source', secret: 'a'.repeat(64),
    fetchImpl: async (url, options) => {
      calls.push({url, body: JSON.parse(options.body)});
      assert.match(options.headers['X-Plugin-Signature'], /^[a-f0-9]{64}$/);
      return {status: 200, json: async () => ({answer: 'Sample analysis'})};
    },
  });
  const client = new PluginClient({llmTransport: transport});
  assert.equal(await client.analyze({system: 'Summarize', input: 'Fictional text',
    subject: 'Sample', request_type: 'review'}), 'Sample analysis');
  assert.equal(new URL(calls[0].url).pathname, '/api/v1/plugins/sample_source/llm:analyze');
  assert.deepEqual(calls[0].body, {system: 'Summarize', input: 'Fictional text',
    subject: 'Sample', request_type: 'review'});
  await assert.rejects(client.analyze({input: 'Text', request_type: 'Invalid'}), /invalid plugin LLM request/);
});

test('model calls are not repeated after a gateway timeout', async () => {
  let calls = 0;
  const transport = createLLMTransport({
    baseUrl: 'http://127.0.0.1:18000', pluginId: 'sample_source', secret: 'a'.repeat(64),
    fetchImpl: async () => { calls++; return {status: 504, json: async () => ({detail: 'Timeout'})}; },
  });
  await assert.rejects(transport({input: 'Fictional text', request_type: 'review'}), /Timeout/);
  assert.equal(calls, 1);
});
