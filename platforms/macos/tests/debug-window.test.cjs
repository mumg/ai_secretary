const { test } = require('node:test');
const assert = require('node:assert/strict');
const { debugWindowOptions } = require('../debug-window.cjs');
test('only a same-origin debug page without request-specific windows opens as a separate isolated window', () => {
  const origin = 'http://127.0.0.1:18000';
  const route = '/app/chat-debug';
  const options = debugWindowOptions(origin + route, origin);
  assert.equal(options.webPreferences.nodeIntegration, false);
  assert.equal(options.webPreferences.contextIsolation, true);
  assert.equal(options.webPreferences.sandbox, true);
  assert.equal(options.webPreferences.webSecurity, true);
  for (const url of ['https://other.example.test' + route, 'http://127.0.0.1:18001' + route, origin + '/admin', origin + '/app/chat-debug?request_id=bad', 'file:///app/chat-debug', 'http://user:password@127.0.0.1:18000' + route]) {
    assert.equal(debugWindowOptions(url, origin), null);
  }
});
test('failed LLM exchanges use the isolated debug window with strictly validated history parameters', () => {
  const origin = 'http://127.0.0.1:18000', route = origin + '/app/chat-debug';
  for (const query of ['?errors=1', '?errors=1&request_id=123']) {
    const options = debugWindowOptions(route + query, origin);
    assert.equal(options.title, 'Ошибки LLM');
    assert.equal(options.webPreferences.nodeIntegration, false);
  }
  for (const query of ['?errors=0', '?errors=1&request_id=bad', '?errors=1&request_id=0', '?errors=1&url=https://other.example.test', '?errors=1&errors=1']) {
    assert.equal(debugWindowOptions(route + query, origin), null);
  }
});
