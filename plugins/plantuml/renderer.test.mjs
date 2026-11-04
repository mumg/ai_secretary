import {before, test} from 'node:test';
import assert from 'node:assert/strict';
import {inflateSync} from 'node:zlib';
import {loadResources} from './build-resources.mjs';
import {createRenderer, MAX_SOURCE_LENGTH} from './renderer.mjs';

let resources, render;
before(async () => {resources = await loadResources(); render = createRenderer(resources);});
const sequence = '@startuml\nparticipant "Учебный клиент" as Client\nparticipant "Сервис" as Service\nClient -> Service : Проверка\nService --> Client : Готово\n@enduml';

export function inspectPNG(png) {
  assert.deepEqual(png.subarray(0, 8), Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]));
  assert.equal(png.readUInt32BE(8), 13);
  const chunks = [];
  for (let offset = 8; offset < png.length;) {
    const length = png.readUInt32BE(offset);
    if (png.toString('ascii', offset + 4, offset + 8) === 'IDAT') chunks.push(png.subarray(offset + 8, offset + 8 + length));
    offset += 12 + length;
  }
  return {width: png.readUInt32BE(16), height: png.readUInt32BE(20),
    firstPixel: [...inflateSync(Buffer.concat(chunks)).subarray(1, 5)]};
}

test('real PlantUML sequence diagram renders Cyrillic with an opaque light background', async () => {
  const result = await render(sequence);
  const png = inspectPNG(result.png);
  assert.equal(png.width, result.width);
  assert.equal(png.height, result.height);
  assert.ok(result.width > 200 && result.height > 100);
  assert.deepEqual(png.firstPixel, [255, 255, 255, 255]);
});

for (const [name, source] of Object.entries({
  classes: '@startuml\nclass Request\nclass Service\nRequest --> Service\n@enduml',
  components: '@startuml\n[Client] --> [Service]\n[Service] --> database\n@enduml',
  activity: '@startuml\nstart\n:Check;\nif (Ready?) then (yes)\n:Finish;\nendif\nstop\n@enduml',
  states: '@startuml\n[*] --> Pending\nPending --> Complete\nComplete --> [*]\n@enduml',
  mindmap: '@startmindmap\n* Учебная схема\n** Первая ветвь\n** Вторая ветвь\n@endmindmap',
  themed: '@startuml\n!theme plain\nClient -> Service : Check\n@enduml',
  icons: '@startuml\nrectangle "<&cloud> Service" as Service\n@enduml',
})) {
  test(`bundled engine renders ${name} offline`, async () => {
    const result = await render(source);
    assert.ok(result.png.length > 100);
    assert.ok(result.width > 0 && result.height > 0);
    assert.ok(result.width <= 4096 && result.height <= 4096 && result.width * result.height <= 8294400);
  });
}

test('dark rendering and requested width affect the actual raster', async () => {
  const light = await render(sequence, {width: 320});
  const dark = await render(sequence, {width: 320, dark: true});
  assert.ok(light.width <= 320 && dark.width <= 320);
  assert.notDeepEqual(light.png, dark.png);
  assert.deepEqual(inspectPNG(dark.png).firstPixel, [24, 24, 24, 255]);
});

test('syntax error pictures are rejected rather than published as successful diagrams', async () => {
  await assert.rejects(render('@startuml\nThis is not a diagram !!!\n@enduml'), /Invalid PlantUML diagram at line 2/);
  assert.ok((await render(sequence)).png.length > 0, 'A failed diagram must not poison subsequent renders');
});

test('source, includes and size limits fail before rendering', async () => {
  for (const source of ['', 'Client -> Service', '@startuml\n@endmindmap',
    '@startuml\n@enduml\n@startuml\n@enduml', 'x'.repeat(MAX_SOURCE_LENGTH + 1),
    '@startuml\n' + '\n'.repeat(2001) + '@enduml',
    '@startuml\n!includeurl https://example.invalid/diagram\n@enduml',
    '@startuml\n!include /private/example.puml\n@enduml',
    '@startuml\n!include <C4/C4_Context>\n@enduml',
    '@startuml\n!$x = %load_json("https://example.invalid/data")\n@enduml']) {
    await assert.rejects(render(source));
  }
  await assert.rejects(render(sequence, {width: 10000}), /width/);
  await assert.rejects(render(sequence, {dark: 'yes'}), /dark/);
});

test('oversized upstream diagrams fail without allocating an oversized PNG', async () => {
  await assert.rejects(render(`@startuml\nparticipant "${'W'.repeat(1000)}" as Client\nClient -> Service : Check\n@enduml`), /large|dimensions/i);
});

test('caller cancellation and synchronous engine runaway terminate with recoverable errors', async () => {
  const cancelled = AbortSignal.abort(new Error('Synthetic cancellation'));
  await assert.rejects(render(sequence, {signal: cancelled}), /Synthetic cancellation/);
  const slow = createRenderer({...resources, engine: 'var PlantUMLCore={renderToString(){while(true){}}};'}, {timeoutMs: 100});
  await assert.rejects(slow(sequence), /timed out/);
  const callback = createRenderer({...resources, engine: 'var PlantUMLCore={renderToString(){setTimeout(()=>{while(true){}},0);}};'}, {timeoutMs: 100});
  await assert.rejects(callback(sequence), /timed out/);
  const waiting = createRenderer({...resources, engine: 'var PlantUMLCore={renderToString(){}};'});
  await assert.rejects(waiting(sequence, {signal: AbortSignal.timeout(100)}), /abort|timeout/i);
});

test('render contexts do not share globals or include loaders between calls', async () => {
  const originalDocument = globalThis.document;
  const [first, second] = await Promise.all([render(sequence), render(sequence)]);
  assert.deepEqual(first.png, second.png);
  assert.equal(globalThis.document, originalDocument);
  assert.equal(globalThis.PLANTUML_VIZ, undefined);
});
