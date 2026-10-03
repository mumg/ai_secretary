import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtemp, writeFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { EventEmitter } from 'node:events';
import { Readable } from 'node:stream';
import { RecordsPage, DataError, DATASHEET_ID, isWorkTime, nextRun,
  makeTask, poll, loadConfig, fetchRecordsPage } from '../plugin.mjs';

const CLUSTER = 'Примерный кластер';

function fixture(records = [{ recordId: 'sample', fields: {
  'Статус согласования': 'Новый запрос', 'Кластер продукта': [CLUSTER],
  'Название сервиса': 'Тестовый сервис', 'Описание сервиса': 'Нейтральное описание',
  'Номер согласования': 42,
}, createdAt: Date.parse('2026-09-02T13:20:36Z'),
updatedAt: Date.parse('2026-09-02T13:30:00Z') }], pageNum = 1, total = records.length) {
  return { success: true, code: 200, data: { records, pageNum, pageSize: 500, total } };
}

test('Tabs API lookup selects only new approvals in the configured cluster', () => {
  const record = new RecordsPage(fixture(), 1).candidates(CLUSTER)[0];
  assert.equal(record.name, 'Тестовый сервис');
  assert.equal(record.number, '42');
  assert.equal(record.description, 'Нейтральное описание');
  const approved = fixture();
  approved.data.records[0].fields['Статус согласования'] = 'Согласовано';
  assert.deepEqual(new RecordsPage(approved, 1).candidates(CLUSTER), []);
  assert.deepEqual(new RecordsPage(fixture(), 1).candidates('Другой кластер'), []);
  assert.throws(() => new RecordsPage(fixture(), 1).candidates(''), DataError);
  const broken = fixture();
  broken.data.records[0].fields['Кластер продукта'] = { unexpected: 'shape' };
  assert.throws(() => new RecordsPage(broken, 1).candidates(CLUSTER), DataError);
});

test('deadline is three days from detection and recurring polls preserve server task', async () => {
  const detected = new Date('2026-09-18T14:45:00Z');
  const record = new RecordsPage(fixture(), 1).candidates(CLUSTER)[0];
  const task = makeTask(record, detected, CLUSTER);
  assert.equal(task.due_at, '2026-09-21T14:45:00.000Z');
  assert.equal(task.priority, 'HIGH');
  assert.match(task.description, /Кластер продукта: Примерный кластер/);
  const sent = [];
  const result = await poll({ sendTasks: async tasks => {
    sent.push(tasks);
    return { created: 1, unchanged: 0 };
  } }, { api_key: 'example', cluster: CLUSTER }, detected, async () => fixture());
  assert.deepEqual(result, { records: 1, candidates: 1, created: 1, updated: 0, unchanged: 0 });
  assert.equal(sent[0][0].external_id, 'sample');
});

test('Moscow work window resumes after weekends and uses quarter-hour boundaries', () => {
  assert.equal(isWorkTime(new Date('2026-09-14T05:59:00Z')), false);
  assert.equal(isWorkTime(new Date('2026-09-14T06:00:00Z')), true);
  assert.equal(nextRun(new Date('2026-09-14T06:00:00Z')).toISOString(), '2026-09-14T06:15:00.000Z');
  assert.equal(nextRun(new Date('2026-09-18T14:45:00Z')).toISOString(), '2026-09-21T06:00:00.000Z');
});

test('API key is read from a private file and missing key fails closed', async () => {
  const dir = await mkdtemp(join(tmpdir(), 'tabs-plugin-test-'));
  try {
    const path = join(dir, 'settings.json');
    await writeFile(path, JSON.stringify({ api_key: ' sample-key ', cluster: ` ${CLUSTER} ` }));
    assert.deepEqual(await loadConfig(path), { api_key: 'sample-key', cluster: CLUSTER });
    await writeFile(path, JSON.stringify({ cookie: 'sample=token', cluster: CLUSTER }));
    await assert.rejects(loadConfig(path), DataError);
    await writeFile(path, JSON.stringify({ api_key: 'sample-key', cluster: '  ' }));
    await assert.rejects(loadConfig(path), DataError);
    await writeFile(path, JSON.stringify({ api_key: 'sample-key\r\nInjected: yes', cluster: CLUSTER }));
    await assert.rejects(loadConfig(path), DataError);
    await writeFile(path, '{}');
    await assert.rejects(loadConfig(path), DataError);
  } finally { await rm(dir, { recursive: true, force: true }); }
});

test('every page is validated before any task is submitted', async () => {
  const sent = [];
  const client = { sendTasks: async tasks => { sent.push(tasks); return { created: tasks.length, unchanged: 0 }; } };
  const second = fixture([{ ...fixture().data.records[0], recordId: 'sample-2' }], 2, 2);
  const fetcher = async (_config, pageNum) => pageNum === 1 ? fixture(undefined, 1, 2) : second;
  const result = await poll(client, { api_key: 'test-key', cluster: CLUSTER }, new Date(), fetcher);
  assert.deepEqual(result, { records: 2, candidates: 2, created: 2, updated: 0, unchanged: 0 });
  assert.equal(sent.length, 1);
  sent.length = 0;
  second.data.records[0].recordId = 'sample';
  await assert.rejects(poll(client, { api_key: 'test-key', cluster: CLUSTER }, new Date(), fetcher), DataError);
  assert.equal(sent.length, 0);
});

test('Tabs API request uses Bearer API_KEY and named fields', async () => {
  let requested;
  const get = (url, options, callback) => {
    requested = { url: String(url), headers: options.headers };
    const request = new EventEmitter();
    queueMicrotask(() => {
      const response = Readable.from([Buffer.from(JSON.stringify(fixture()))]);
      response.statusCode = 200;
      callback(response);
    });
    return request;
  };
  assert.deepEqual(await fetchRecordsPage({ api_key: 'fictional-key' }, 1, { get }), fixture());
  assert.equal(requested.headers.Authorization, 'Bearer fictional-key');
  assert.match(requested.url, /\/fusion\/v1\/datasheets\/dstnDMrn5AA7AWGZa3\/records\?/);
  assert.match(requested.url, /fieldKey=name/);
  assert.match(requested.url, /pageNum=1/);
  assert.equal(requested.headers.Cookie, undefined);
});
