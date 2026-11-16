import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { runInNewContext } from 'node:vm';
import { deflateRaw } from 'pako';
import * as engine from './dist/engine.mjs';

const model = (body) => `<mxGraphModel><root><mxCell id="0"/><mxCell id="1" parent="0"/>${body}</root></mxGraphModel>`;
const node = (id, x, y) => `<mxCell id="${id}" value="Учебный ${id}" vertex="1" parent="1" style="rounded=1;"><mxGeometry x="${x}" y="${y}" width="140" height="70" as="geometry"/></mxCell>`;
const simple = model(node('a', 500, 800) + node('b', 900, 400) + '<mxCell id="ab" source="a" target="b" edge="1" parent="1"><mxGeometry relative="1" as="geometry"/></mxCell>');
const cells = (xml) => new Map(engine.inspect(xml).cells.map((c) => [c.id, c]));
const compressed = (xml) => Buffer.from(deflateRaw(encodeURIComponent(xml))).toString('base64');

test('C1 composition keeps roles above the focus and external/MTS systems on opposite sides', () => {
  const { xml } = engine.create({ title: 'C1 — Учебный контекст', nodes: [
    { id: 'role', label: 'Учебная роль', kind: 'person' },
    { id: 'focus', label: 'Учебная система', kind: 'system', metadata: { c4Type: 'product', note: 'Сохранить без изменений' } },
    { id: 'external', label: 'Внешняя система', kind: 'external' },
    { id: 'mts', label: 'Корпоративная система', kind: 'external', metadata: { c4Type: 'externalMTSSystem' } },
  ], edges: [
    { id: 'rf', source: 'role', target: 'focus' },
    { id: 'ef', source: 'external', target: 'focus' },
    { id: 'mf', source: 'mts', target: 'focus' },
  ] });
  const result = engine.layout(xml), c = cells(result.xml);
  assert.equal(result.reports[0].algorithm, 'c1');
  assert.ok(c.get('role').geometry.y < c.get('focus').geometry.y);
  assert.ok(c.get('external').geometry.x < c.get('focus').geometry.x);
  assert.ok(c.get('mts').geometry.x > c.get('focus').geometry.x);
  assert.equal(c.get('focus').attributes.note, 'Сохранить без изменений');
  assert.equal(result.semantics.ok, true);
  assert.throws(() => engine.layout(xml, { layout_options: { algorithm: 'ring' } }), /C1/);
});

test('an explicit C1 page title takes priority over a nested system boundary', () => {
  const { xml } = engine.create({ title: 'C1 — Учебный контекст', nodes: [
    { id: 'product', label: 'Учебная граница', kind: 'boundary' },
    { id: 'system', label: 'Учебная система', kind: 'system', parent: 'product' },
  ] });
  assert.equal(engine.layout(xml).reports[0].algorithm, 'c1');
});

test('C2 composition keeps internal tiers and user placement without changing ownership or endpoints', () => {
  const { xml } = engine.create({ title: 'C2 — Учебные контейнеры', nodes: [
    { id: 'system', label: 'Учебная граница', kind: 'boundary' },
    { id: 'role', label: 'Учебный пользователь', kind: 'person' },
    { id: 'ui', label: 'Учебный интерфейс', kind: 'ui', parent: 'system' },
    { id: 'service', label: 'Учебный сервис', kind: 'service', parent: 'system' },
    { id: 'db', label: 'Учебная база', kind: 'db', parent: 'system' },
  ], edges: [
    { id: 'ru', source: 'role', target: 'ui' },
    { id: 'us', source: 'ui', target: 'service' },
    { id: 'sd', source: 'service', target: 'db' },
  ] });
  const result = engine.layout(xml), c = cells(result.xml);
  assert.equal(result.reports[0].algorithm, 'c2');
  assert.ok(c.get('role').geometry.y < c.get('system').geometry.y);
  assert.ok(c.get('ui').geometry.y < c.get('service').geometry.y);
  assert.ok(c.get('service').geometry.y < c.get('db').geometry.y);
  for (const id of ['ui', 'service', 'db']) assert.equal(c.get(id).parent, 'system');
  assert.equal(c.get('sd').source, 'service');
  assert.equal(c.get('sd').target, 'db');
  assert.equal(result.reports[0].check.ok, true);
  assert.equal(result.semantics.ok, true);
});

test('layer opt-out leaves the original document intact and explicit force can override it', () => {
  const xml = simple.replace('<mxCell id="1" parent="0"/>', '<object id="1" autolayout="off"><mxCell parent="0"/></object>');
  const result = engine.layout(xml);
  assert.equal(result.xml, xml);
  assert.equal(result.reports[0].skipped, true);
  const forced = engine.layout(xml, { layout_options: { force: true } });
  assert.notEqual(cells(forced.xml).get('a').geometry.x, 500);
  assert.equal(forced.semantics.ok, true);
});

test('per-page mode detection and compressed page selection preserve all unselected bytes', () => {
  const untouched = `<diagram id="keep" name="Исходная страница">${compressed(simple)}</diagram>`;
  const xml = `<mxfile agent="Synthetic">${untouched}<diagram id="edit" name="Колонки">${simple}</diagram></mxfile>`;
  const result = engine.layout(xml, { page: 1 });
  assert.ok(result.xml.includes(untouched));
  assert.equal(result.reports.length, 1);
  assert.equal(result.reports[0].page, 1);
  assert.equal(result.reports[0].algorithm, 'columns');
  assert.equal(result.semantics.ok, true);
});

test('legacy options warn about removed controls while native values take precedence over aliases', () => {
  assert.deepEqual(engine.layout(simple, { layout_options: { nodeGap: 60, vgap: 80 } }), engine.layout(simple, { layout_options: { vgap: 80 } }));
  assert.match(engine.layout(simple, { layout_options: { seed: 42 } }).reports[0].warnings.join(' '), /seed/);
  for (const layout_options of [{ algorithm: 'unknown' }, { columnsCount: 0 }, { force: 'true' }, { system: '../path' }, { constructor: 1 }])
    assert.throws(() => engine.layout(simple, { layout_options }), /Invalid layout option/);
});

test('bundled browser worker lays out compressed Cyrillic pages without Buffer or native Node modules', async () => {
  const xml = `<mxfile><diagram id="worker" name="Учебная страница">${compressed(simple)}</diagram></mxfile>`;
  const self = {};
  let response;
  self.postMessage = (message) => { response = message; };
  runInNewContext(await readFile(new URL('./dist/layout-worker.js', import.meta.url), 'utf8'), { self, TextEncoder, TextDecoder, atob, btoa, console });
  self.onmessage({ data: { xml, options: {} } });
  assert.equal(response.error, undefined);
  assert.equal(response.result.reports[0].algorithm, 'columns');
  assert.equal(engine.inspect(response.result.xml).cells.find((c) => c.id === 'a').label, 'Учебный a');
});
