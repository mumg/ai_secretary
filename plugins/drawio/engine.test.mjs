import { test } from "node:test";
import assert from "node:assert/strict";
import { deflateRaw } from "pako";
import * as engine from "./dist/engine.mjs";
import { handlers } from "./plugin.mjs";
const node = (id, x = 0, y = 0, parent = "1", style = "rounded=1;") =>
  `<mxCell id="${id}" value="Учебный ${id}" vertex="1" parent="${parent}" style="${style}"><mxGeometry x="${x}" y="${y}" width="140" height="70" as="geometry"/></mxCell>`;
const edge = (id, s, t, parent = "1") =>
  `<mxCell id="${id}" edge="1" source="${s}" target="${t}" parent="${parent}" value="Связь"><mxGeometry relative="1" as="geometry"/></mxCell>`;
const model = (body) =>
  `<mxGraphModel><root><mxCell id="0"/><mxCell id="1" parent="0"/>${body}</root></mxGraphModel>`;
const simple = model(
  node("a", 500, 800) +
    node("b", 900, 400) +
    node("c", 0, 0) +
    edge("ab", "a", "b") +
    edge("bc", "b", "c"),
);
const cells = (xml, page = 0) =>
  new Map(engine.inspect(xml, { page }).cells.map((c) => [c.id, c]));
const compressed = (xml) =>
  Buffer.from(deflateRaw(encodeURIComponent(xml))).toString("base64");
test("Markdown skill guidance is not a drawio document and explains how to recover", async () => {
  const guidance = '# Diagram guidance\nUse <font> labels.\nExample: <mxfile><diagram><mxGraphModel><root><object><UserObject>';
  await assert.rejects(handlers(async request => engine.inspect(Buffer.from(request.arguments.data_base64, 'base64').toString()))
    .inspect_drawio({file_id:'synthetic-guidance'}, {workspace:{read:async()=>Buffer.from(guidance)}}),
    /Expected a draw\.io XML document.*file_id of a saved diagram/);
  assert.equal(engine.inspect(simple).cells.length, 7);
});
test("AI edit automatically lays out only the edited page and preserves semantic changes", async () => {
  const xml = `<mxfile><diagram id="first">${simple}</diagram><diagram id="second">${simple}</diagram></mxfile>`;
  const result = await engine.editAndLayout(xml, { page: 1, operations: [{ op: "update", id: "b", label: "Учебный сервис обновлён" }] });
  assert.equal(result.reports.length, 1);
  assert.deepEqual(engine.inspect(result.xml, { page: 0 }), engine.inspect(xml, { page: 0 }));
  const edited = cells(result.xml, 1);
  assert.equal(edited.get("b").label, "Учебный сервис обновлён");
  assert.ok(edited.get("a").geometry.x < edited.get("b").geometry.x);
  assert.ok(edited.get("b").geometry.x < edited.get("c").geometry.x);
});
test("AI edit returns no intermediate source when automatic layout fails", async () => {
  let input;
  await assert.rejects(engine.editAndLayout(simple, { operations: [{ op: "update", id: "a", label: "Новое имя" }] }, async xml => {
    input = xml; throw Error("Synthetic layout failure");
  }), /Synthetic layout failure/);
  assert.equal(cells(input).get("a").label, "Новое имя");
  assert.equal(cells(simple).get("a").label, "Учебный a");
});
test("ordinary graph without C4 metadata gets directed columns and deterministic routes", () => {
  const first = engine.layout(simple),
    second = engine.layout(simple);
  assert.equal(first.xml, second.xml);
  const c = cells(first.xml);
  assert.ok(c.get("a").geometry.x < c.get("b").geometry.x);
  assert.ok(c.get("b").geometry.x < c.get("c").geometry.x);
  assert.equal(first.reports[0].check.edgeHits.length, 0);
  assert.equal(first.reports[0].diagonal_segments, 0);
  for (const id of ["a", "b", "c"]) assert.equal(c.get(id).style, "rounded=1;");
  const repeated = cells(engine.layout(first.xml).xml).get("ab").style;
  assert.equal((repeated.match(/exitX=/g) || []).length, 1);
  assert.ok(
    !repeated.startsWith(";"),
    "layout must preserve default stroke and arrow styles",
  );
});
test("cycles and self loops survive with finite metrics", () => {
  const xml = model(
    node("a") +
      node("b") +
      edge("ab", "a", "b") +
      edge("ba", "b", "a") +
      edge("aa", "a", "a"),
  );
  const result = engine.layout(xml),
    c = cells(result.xml);
  assert.equal(result.reports[0].edges, 3);
  assert.equal(c.get("aa").source, "a");
  assert.deepEqual(c.get("aa").geometry, cells(xml).get("aa").geometry);
  assert.ok(result.reports[0].skippedEdges.some((e) => e.id === "aa" && e.reason === "петля"));
  assert.equal(result.reports[0].diagonal_segments, 0);
  for (const n of Object.values(result.reports[0].after))
    assert.ok(Number.isFinite(n));
  assert.equal(engine.layout(model("")).reports[0].after.width, 0);
});
test("compressed multipage roundtrip changes selected page and keeps metadata", () => {
  const xml = `<mxfile agent="Synthetic"><diagram id="one" name="Первый">${compressed(simple)}</diagram><diagram id="two" name="Второй">${compressed(simple)}</diagram></mxfile>`;
  const result = engine.layout(xml, { page: 1 });
  assert.equal(result.reports.length, 1);
  assert.equal(result.reports[0].page, 1);
  assert.deepEqual(
    engine.inspect(result.xml, { page: 0 }),
    engine.inspect(xml, { page: 0 }),
  );
  assert.notEqual(cells(result.xml, 1).get("a").geometry.y, 800);
  assert.equal(engine.layout(xml).reports.length, 2);
  assert.match(result.xml, /agent="Synthetic"/);
});
test("ordinary edit preserves other coordinates and custom UserObject metadata", () => {
  const xml = model(
    `<UserObject id="a" label="До" custom="https://example.invalid/spec"><mxCell vertex="1" parent="1"><mxGeometry x="80" y="90" width="140" height="70" as="geometry"/></mxCell></UserObject>` +
      node("b", 900, 400) +
      edge("ab", "a", "b"),
  );
  const result = engine.edit(xml, {
    operations: [{ op: "update", id: "a", label: "После" }],
  });
  assert.equal(cells(result.xml).get("a").label, "После");
  assert.equal(
    cells(result.xml).get("a").attributes.custom,
    "https://example.invalid/spec",
  );
  assert.deepEqual(cells(result.xml).get("b"), cells(xml).get("b"));
  assert.deepEqual(cells(result.xml).get("ab"), cells(xml).get("ab"));
});
test("nested groups, connected text and table parts retain hierarchy and source objects", () => {
  const xml = model(
    node("g", 900, 800, "1", "group;") +
      node("nested", 300, 200, "g", "group;") +
      node("a", 100, 200, "nested", "text;html=1;") +
      node("b", 10, 80, "nested") +
      edge("ab", "a", "b", "nested") +
      node("table", 0, 400, "1", "shape=table;") +
      node("row", 0, 0, "table", "shape=tableRow;"),
  );
  const result = engine.layout(xml),
    c = cells(result.xml);
  assert.equal(c.size, cells(xml).size);
  assert.equal(c.get("a").parent, "nested");
  assert.equal(c.get("a").style, "text;html=1;");
  assert.deepEqual(c.get("row"), cells(xml).get("row"));
  const points = c.get("ab").geometry.points;
  assert.ok(
    points.every((p) => p.x >= 0 && p.y >= 0),
    "nested routes use one absolute parent origin",
  );
});
test("invalid or unsafe sources fail without repairs or XML entity expansion", () => {
  for (const xml of [
    '<!DOCTYPE x [<!ENTITY a SYSTEM "file:///secret">]>' + simple,
    simple.replace('id="b"', 'id="a"'),
    simple.replace('source="a"', 'source="missing"'),
    simple.replace('x="500"', 'x="NaN"'),
    simple.replace(
      'parent="1" style="rounded=1;"',
      'parent="a" style="rounded=1;"',
    ),
    simple.replace(
      'value="Учебный a"',
      'value="&lt;img src=x onerror=evil()&gt;"',
    ),
    simple.replace("rounded=1;", "image=https://example.invalid/x.png;"),
  ])
    assert.throws(() => engine.validate(xml));
  assert.throws(() =>
    engine.layout(simple, { layout_options: { multiStart: 999 } }),
  );
  const bomb = `<mxfile><diagram id="p">${compressed(" ".repeat(7 * 1024 * 1024))}</diagram></mxfile>`;
  assert.throws(() => engine.validate(bomb));
});
test("tool forwards source and lease to isolated editor and returns file transport only", async () => {
  let request;
  const tools = handlers(async (body) => {
    request = body;
    return { data_base64: "c291cmNl", reports: [] };
  });
  const output = await tools.layout_drawio(
    { file_id: "source-id", filename: "example.drawio" },
    {
      stepId: "step-id",
      leaseToken: "lease",
      workspace: { read: async () => Buffer.from(simple) },
    },
  );
  assert.equal(request.step_id, "step-id");
  assert.equal(request.lease_token, "lease");
  assert.equal(
    request.arguments.data_base64,
    Buffer.from(simple).toString("base64"),
  );
  assert.deepEqual(output.binary_output, { data_base64: "c291cmNl" });
  assert.equal(output.xml, undefined);
});

test("structured C4 nodes preserve escaped metadata and editable native objects", () => {
 const {xml}=engine.create({nodes:[{id:"shop",label:"<b>Учебный магазин — BI_SAMPLE</b>",kind:"system",metadata:{c4Name:'Магазин "учебный"',product_id:"BI_SAMPLE",in_current_project:true,mts_affiliation:"unknown",basis:"Учебные требования",source:"synthetic",evidence_quote:"передаёт признак",alias:"shop",source_url:"https://example.test/?a=1&b=2"}}]});
 assert.match(xml,/product_id="BI_SAMPLE"/);
 assert.match(xml,/in_current_project="true"/);
 assert.match(xml,/basis="Учебные требования"/);
 assert.match(xml,/alias="shop"/);
 assert.match(xml,/source_url="https:\/\/example\.test\/\?a=1&amp;b=2"/);
 assert.match(xml,/evidence_quote="передаёт признак"/);
 assert.match(xml,/c4Name="Магазин &quot;учебный&quot;"/);
 assert.match(xml,/<object /);
 assert.throws(()=>engine.create({nodes:[{id:"bad",label:"Учебный",metadata:{onclick:"x"}}]}),/Invalid node metadata/);
});
