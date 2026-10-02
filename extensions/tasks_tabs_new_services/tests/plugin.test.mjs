import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtemp, writeFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { DataPack, DataError, DATASHEET_ID, isWorkTime, nextRun,
  makeTask, poll, loadConfig } from '../plugin.mjs';

const CLUSTER = 'Примерный кластер';

function fixture() {
  return { success: true, code: 200, data: {
    snapshot: { datasheetId: DATASHEET_ID, meta: { fieldMap: {
      status: { name: 'Статус согласования', type: 3,
        property: { options: [{ id: 'new', name: 'Новый запрос' }, { id: 'done', name: 'Согласовано' }] } },
      cluster: { name: 'Кластер продукта', type: 14,
        property: { relatedLinkFieldId: 'product', lookUpTargetFieldId: 'cluster_text' } },
      product: { name: 'Реализующий продукт', type: 7,
        property: { foreignDatasheetId: 'products' } },
      name: { name: 'Название сервиса', type: 1 },
      desc: { name: 'Описание сервиса', type: 1 },
      number: { name: 'Номер согласования', type: 20 },
    } }, recordMap: { sample: { data: {
      status: 'new', product: ['one'], name: [{ text: 'Тестовый сервис' }],
      desc: [{ text: 'Нейтральное описание' }],
    }, recordMeta: { fieldUpdatedMap: { number: { autoNumber: 42 } } },
    createdAt: Date.parse('2026-09-02T13:20:36Z'), updatedAt: Date.parse('2026-09-02T13:30:00Z'),
    } } },
    foreignDatasheetMap: { products: { snapshot: { meta: { fieldMap: {
      cluster_text: { name: 'Кластер', type: 19 },
    } }, recordMap: { one: { data: { cluster_text: [{ text: CLUSTER }] } } } } } },
  } };
}

test('Tabs lookup selects only new approvals in the configured cluster', () => {
  const record = new DataPack(fixture()).candidates(CLUSTER)[0];
  assert.equal(record.name, 'Тестовый сервис');
  assert.equal(record.number, '42');
  assert.equal(record.description, 'Нейтральное описание');
  const approved = fixture();
  approved.data.snapshot.recordMap.sample.data.status = 'done';
  assert.deepEqual(new DataPack(approved).candidates(CLUSTER), []);
  assert.deepEqual(new DataPack(fixture()).candidates('Другой кластер'), []);
  assert.throws(() => new DataPack(fixture()).candidates(''), DataError);
  const broken = fixture();
  broken.data.foreignDatasheetMap = {};
  assert.throws(() => new DataPack(broken).candidates(CLUSTER), DataError);
});

test('deadline is three days from detection and recurring polls preserve server task', async () => {
  const detected = new Date('2026-09-18T14:45:00Z');
  const record = new DataPack(fixture()).candidates(CLUSTER)[0];
  const task = makeTask(record, detected, CLUSTER);
  assert.equal(task.due_at, '2026-09-21T14:45:00.000Z');
  assert.equal(task.priority, 'HIGH');
  assert.match(task.description, /Кластер продукта: Примерный кластер/);
  const sent = [];
  const result = await poll({ sendTasks: async tasks => {
    sent.push(tasks);
    return { created: 1, unchanged: 0 };
  } }, { cookie: 'example', cluster: CLUSTER }, detected, async () => fixture());
  assert.deepEqual(result, { candidates: 1, created: 1, unchanged: 0 });
  assert.equal(sent[0][0].external_id, 'sample');
});

test('Moscow work window resumes after weekends and uses quarter-hour boundaries', () => {
  assert.equal(isWorkTime(new Date('2026-09-14T05:59:00Z')), false);
  assert.equal(isWorkTime(new Date('2026-09-14T06:00:00Z')), true);
  assert.equal(nextRun(new Date('2026-09-14T06:00:00Z')).toISOString(), '2026-09-14T06:15:00.000Z');
  assert.equal(nextRun(new Date('2026-09-18T14:45:00Z')).toISOString(), '2026-09-21T06:00:00.000Z');
});

test('credentials are read from a private file and missing auth fails closed', async () => {
  const dir = await mkdtemp(join(tmpdir(), 'tabs-plugin-test-'));
  try {
    const path = join(dir, 'settings.json');
    await writeFile(path, JSON.stringify({ cookie: 'sample=token', cluster: ` ${CLUSTER} ` }));
    assert.equal((await loadConfig(path)).cluster, CLUSTER);
    await writeFile(path, JSON.stringify({ cookie: 'sample=token' }));
    await assert.rejects(loadConfig(path), DataError);
    await writeFile(path, JSON.stringify({ cookie: 'sample=token', cluster: '  ' }));
    await assert.rejects(loadConfig(path), DataError);
    await writeFile(path, '{}');
    await assert.rejects(loadConfig(path), DataError);
  } finally { await rm(dir, { recursive: true, force: true }); }
});
