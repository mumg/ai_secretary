import { before, test } from "node:test";
import assert from "node:assert/strict";
import { inflateSync } from "node:zlib";
import { createRenderer, MAX_SOURCE_LENGTH } from "./renderer.mjs";
import { loadResources } from "./build-resources.mjs";

let resources, render;
before(async () => {
  resources = await loadResources();
  render = createRenderer(resources);
});
const source =
  "flowchart TD\nA[Учебный запрос] --> B{Проверка}\nB -->|Готово| C[Результат]";

function decodePNG(png) {
  assert.deepEqual(
    png.subarray(0, 8),
    Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]),
  );
  assert.equal(png[24], 8); // Eight-bit RGBA, as produced by resvg.
  assert.equal(png[25], 6);
  const chunks = [];
  for (let offset = 8; offset < png.length; ) {
    const size = png.readUInt32BE(offset);
    if (png.toString("ascii", offset + 4, offset + 8) === "IDAT")
      chunks.push(png.subarray(offset + 8, offset + 8 + size));
    offset += 12 + size;
  }
  const width = png.readUInt32BE(16),
    height = png.readUInt32BE(20);
  const data = inflateSync(Buffer.concat(chunks));
  const stride = width * 4;
  const pixels = Buffer.alloc(stride * height);
  const paeth = (a, b, c) => {
    const p = a + b - c,
      x = Math.abs(p - a),
      y = Math.abs(p - b),
      z = Math.abs(p - c);
    return x <= y && x <= z ? a : y <= z ? b : c;
  };
  for (let y = 0; y < height; y++) {
    const filter = data[y * (stride + 1)];
    assert.ok(filter <= 4);
    for (let x = 0; x < stride; x++) {
      const at = y * stride + x,
        left = x >= 4 ? pixels[at - 4] : 0;
      const up = y > 0 ? pixels[at - stride] : 0,
        upperLeft = y > 0 && x >= 4 ? pixels[at - stride - 4] : 0;
      const correction = [
        0,
        left,
        up,
        Math.floor((left + up) / 2),
        paeth(left, up, upperLeft),
      ][filter];
      pixels[at] = (data[y * (stride + 1) + 1 + x] + correction) & 255;
    }
  }
  return { width, height, pixels };
}

test("Cyrillic flowchart produces a nonblank opaque PNG within host bounds", async () => {
  const result = await render(source);
  const png = decodePNG(result.png);
  assert.equal(png.width, result.width);
  assert.equal(png.height, result.height);
  assert.deepEqual([...png.pixels.subarray(0, 4)], [255, 255, 255, 255]);
  let ink = 0;
  for (let i = 0; i < png.pixels.length; i += 4) {
    assert.equal(png.pixels[i + 3], 255);
    if (png.pixels[i] < 200) ink++;
  }
  assert.ok(ink > 100, "Shapes, arrows and labels must actually be drawn");
  assert.ok(
    png.width <= 2048 &&
      png.height <= 4096 &&
      png.width * png.height <= 8294400,
  );
});

for (const [name, diagram] of Object.entries({
  sequence:
    "sequenceDiagram\nparticipant Client as Учебный клиент\nparticipant Service as Сервис\nClient->>Service: Проверка\nService-->>Client: Готово",
  state:
    "stateDiagram-v2\n[*] --> Pending\nPending --> Complete\nComplete --> [*]",
  class:
    "classDiagram\nclass Request {\n+String id\n+check() bool\n}\nRequest --> Service",
  er: "erDiagram\nREQUEST ||--o{ RESULT : produces\nREQUEST {\nstring id PK\n}",
  chart:
    'xychart-beta\ntitle "Учебные показатели"\nx-axis [A, B, C]\ny-axis 0 --> 10\nbar [2, 5, 8]\nline [1, 4, 7]',
  subgraphs:
    "flowchart LR\nsubgraph Group[Учебная группа]\nA --> B\nend\nB --> C",
  shapes:
    "flowchart LR\nA>Запрос] --> B([Проверка]) --> C((Итог))\nC --> D[(Данные)]",
  journey:
    "journey\ntitle Учебный путь\nsection Запрос\nПроверка: 5: Пользователь",
  timeline: "timeline\ntitle Учебный план\n2026 : Запуск\n2027 : Развитие",
  sankey: "sankey-beta\nA,B,10\nB,C,5",
  block: 'block-beta\ncolumns 2\nA["Запрос"] B["Ответ"]\nA --> B',
  architecture:
    "architecture-beta\nservice api(server)[API]\nservice db(database)[DB]\napi:R -- L:db",
  packet: 'packet-beta\n0-7: "Запрос"\n8-15: "Ответ"',
  c4Context:
    'C4Context\nPerson(user, "Учебный пользователь")\nSystem(app, "Учебная система", "Обработка запросов")\nRel(user, app, "Использует")',
  c4Container:
    'C4Container\nPerson(user, "Пользователь")\nContainer(api, "Сервис", "HTTP", "Обработка")\nContainerDb(db, "Хранилище", "PostgreSQL", "Данные")\nRel(user, api, "Запрос")\nRel(api, db, "Чтение")',
  c4Component:
    'C4Component\nContainer_Boundary(api, "Сервис") {\nComponent(handler, "Обработчик", "HTTP", "Приём запросов")\nComponent(store, "Хранилище", "SQL", "Данные")\n}\nRel(handler, store, "Чтение")',
  c4Dynamic:
    'C4Dynamic\nContainer(client, "Клиент", "Web", "Запросы")\nContainer(api, "Сервис", "HTTP", "Обработка")\nRelIndex(1, client, api, "Запрос")',
  c4Deployment:
    'C4Deployment\nDeployment_Node(server, "Учебный узел", "Linux") {\nContainer(api, "Сервис", "HTTP", "Обработка")\n}',
  pie: 'pie title Учебные доли\n"Запросы" : 60\n"Ответы" : 40',
  gantt:
    "gantt\ntitle Учебный план\ndateFormat YYYY-MM-DD\nsection Этап\nПодготовка :a1, 2026-01-01, 3d",
  mindmap: "mindmap\n root((Учебная система))\n  Сервис\n  Хранилище",
  gitGraph:
    "gitGraph\ncommit\nbranch feature\ncheckout feature\ncommit\ncheckout main\nmerge feature",
})) {
  test(`actual engine renders ${name} offline`, async () => {
    const result = await render(diagram);
    assert.ok(result.png.length > 100 && result.png.length <= 4 << 20);
    assert.ok(result.width > 0 && result.height > 0);
  });
}

test("dark mode changes actual pixels and requested width bounds the raster", async () => {
  const light = await render(source, { width: 320 });
  const dark = await render(source, { width: 320, dark: true });
  assert.ok(light.width <= 320 && dark.width <= 320);
  assert.notDeepEqual(light.png, dark.png);
  assert.deepEqual(
    [...decodePNG(dark.png).pixels.subarray(0, 4)],
    [24, 24, 27, 255],
  );
});

test("inline styles survive CSS materialization and affect PNG color", async () => {
  const result = await render(
    "flowchart TD\nA[Учебный узел]\nstyle A fill:#ff0000,stroke:#0000ff,color:#ffffff",
  );
  const { pixels } = decodePNG(result.png);
  let red = 0;
  for (let i = 0; i < pixels.length; i += 4)
    if (pixels[i] > 240 && pixels[i + 1] < 15 && pixels[i + 2] < 15) red++;
  assert.ok(
    red > 100,
    "Explicit source fill must not be lost during conversion",
  );
});

test("common Markdown fences, comments and semicolon-separated syntax are accepted", async () => {
  for (const diagram of [
    "graph TD; A[Start] --> B[Finish];",
    "```mermaid\ngraph TD\nA --> B\n```",
    '%% Нейтральный комментарий\nflowchart LR\nA["Текст; с разделителем"] --> B',
    "flowchart TD\n%% Комментарий; не отдельный узел\nA --> B",
    "\uFEFFflowchart TD\r\nA --> B",
  ])
    assert.ok((await render(diagram)).png.length > 0);
});

test("invalid or oversized input and active configuration are rejected", async () => {
  for (const diagram of [
    "",
    "invalid diagram",
    "x".repeat(MAX_SOURCE_LENGTH + 1),
    "flowchart TD\n" + "\n".repeat(2001) + "A --> B",
    '%%{init: {"securityLevel":"loose"}}%%\nflowchart TD\nA --> B',
    "---\ntitle: Example\n---\nflowchart TD\nA --> B",
    'flowchart TD\nA --> B\nclick A "https://example.invalid"',
    'flowchart TD\nA["Unterminated]',
    "flowchart TD\nA[Unterminated",
    "flowchart TD\nA -->",
  ])
    await assert.rejects(render(diagram));
  await assert.rejects(render(source, { width: 2049 }), /width/);
  await assert.rejects(render(source, { dark: "yes" }), /dark/);
  await assert.rejects(render("flowchart TD"));
});

test("pre-cancelled requests and synchronous runaway layout fail predictably", async () => {
  await assert.rejects(
    render(source, {
      signal: AbortSignal.abort(new Error("Synthetic cancellation")),
    }),
    /Synthetic cancellation/,
  );
  const stalled = createRenderer(
    {
      ...resources,
      engine:
        "var MermaidEngine={mermaid:{initialize(){},render(){while(true){}}}};",
    },
    { timeoutMs: 50 },
  );
  await assert.rejects(stalled(source), /timed out/);
  const asynchronous = createRenderer(
    {
      ...resources,
      engine:
        "var MermaidEngine={mermaid:{initialize(){},render(){return Promise.resolve().then(()=>{while(true){}})}}};",
    },
    { timeoutMs: 100 },
  );
  await assert.rejects(asynchronous(source), /timed out/);
});

test("fresh VM contexts make repeated rendering deterministic without global mutations", async () => {
  const originalTimeout = globalThis.setTimeout;
  const [first, second] = await Promise.all([render(source), render(source)]);
  assert.deepEqual(first.png, second.png);
  assert.equal(globalThis.setTimeout, originalTimeout);
  assert.equal(globalThis.MermaidEngine, undefined);
});

test("C4 labels remain visible inside blue nodes in both themes and sequential renders", async () => {
  const diagram =
    'C4Container\ntitle Учебная архитектура\nPerson(user,"Пользователь","Работает с системой")\nSystem_Boundary(system,"Система обработки") {\nContainer(api,"Сервис обработки","HTTP","Принимает запросы")\nContainerDb(db,"Хранилище","PostgreSQL","Данные и результаты")\n}\nRel(user,api,"Отправляет запрос")\nRel(api,db,"Чтение и запись")';
  for (const dark of [false, true]) {
    const { pixels, width, height } = decodePNG(
      (await render(diagram, { dark })).png,
    );
    let visible = 0;
    const blue = (i) =>
      pixels[i] < 110 && pixels[i + 2] > 100 && pixels[i + 2] > pixels[i] + 40;
    for (let y = 2; y < height - 2; y++)
      for (let x = 2; x < width - 2; x++) {
        const i = (y * width + x) * 4;
        if (
          pixels[i] > 220 &&
          pixels[i + 1] > 220 &&
          pixels[i + 2] > 220 &&
          [i - 8, i + 8, i - width * 8, i + width * 8].some(blue)
        )
          visible++;
      }
    assert.ok(
      visible > 100,
      `C4 node labels disappeared (dark=${dark}, visible=${visible})`,
    );
  }
});
