// Optional integration check: build the package and extract its editor.zip to
// DRAWIO_EDITOR_ASSETS, then run with EDITOR_TEST_BROWSER pointing to Chromium.
import { test } from "node:test";
import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { createServer } from "node:http";
import { readFile, realpath } from "node:fs/promises";
import path from "node:path";
import * as engine from "./dist/engine.mjs";
const { chromium } = createRequire(
  new URL("../../platforms/web/package.json", import.meta.url),
)("playwright-core");
const enabled =
  !!process.env.DRAWIO_EDITOR_ASSETS && !!process.env.EDITOR_TEST_BROWSER;
test(
  "packaged opaque editor: ordinary layout, undo, export and blocked network",
  { skip: !enabled, timeout: 90000 },
  async (t) => {
    const root = await realpath(process.env.DRAWIO_EDITOR_ASSETS),
      source = engine
        .create({
          nodes: [
            { id: "a", label: "Учебный клиент", x: 800, y: 600 },
            { id: "b", label: "Учебный сервис", x: 300, y: 200 },
          ],
          edges: [{ id: "ab", source: "a", target: "b", label: "Запрос" }],
        })
        .xml.replace(/ c4Type="[^"]*"/g, "")
        .replace(/ type="[^"]*"/g, "");
    const server = createServer(async (req, res) => {
      try {
        if (req.url === "/") {
          res.setHeader("Content-Type", "text/html");
          return res.end(
            `<iframe sandbox="allow-scripts" src="/assets/editor.html" style="width:1600px;height:1000px"></iframe><script>window.events=[];window.addEventListener('message',e=>events.push(e.data));document.querySelector('iframe').onload=()=>document.querySelector('iframe').contentWindow.postMessage({channel:'secretary-editor',version:1,session:'test-session',type:'load',revision:1,data_base64:'${Buffer.from(source).toString("base64")}'},'*');</script>`,
          );
        }
        if (!req.url.startsWith("/assets/")) {
          res.statusCode = 403;
          return res.end();
        }
        const name = decodeURIComponent(
            new URL(req.url, "http://localhost").pathname,
          ).slice(8),
          file = await realpath(path.join(root, name));
        if (!file.startsWith(root + path.sep)) throw Error("Invalid path");
        const types = {
          ".html": "text/html",
          ".js": "text/javascript",
          ".css": "text/css",
          ".xml": "application/xml",
          ".png": "image/png",
          ".svg": "image/svg+xml",
          ".ttf": "font/ttf",
          ".txt": "text/plain",
          ".gif": "image/gif",
          ".json": "application/json",
        };
        res.setHeader(
          "Content-Type",
          types[path.extname(file)] || "application/octet-stream",
        );
        res.setHeader("Access-Control-Allow-Origin", "*");
        res.setHeader(
          "Content-Security-Policy",
          `sandbox allow-scripts; default-src 'none'; script-src ${req.headers.host}/assets/ 'unsafe-inline' 'unsafe-eval'; style-src ${req.headers.host}/assets/ 'unsafe-inline'; img-src ${req.headers.host}/assets/ data: blob:; font-src ${req.headers.host}/assets/ data:; connect-src ${req.headers.host}/assets/; frame-src ${req.headers.host}/assets/; worker-src ${req.headers.host}/assets/ blob:; base-uri 'none'; form-action 'none'; object-src 'none'`,
        );
        res.end(await readFile(file));
      } catch {
        res.statusCode = 404;
        res.end();
      }
    });
    await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
    t.after(() => server.close());
    const browser = await chromium.launch({
      executablePath: process.env.EDITOR_TEST_BROWSER,
      headless: true,
      chromiumSandbox: true,
    });
    t.after(() => browser.close());
    const page = await browser.newPage({
      viewport: { width: 1800, height: 1200 },
    });
    const errors = [];
    page.on("pageerror", (e) => errors.push(e.message));
    await page.goto(`http://127.0.0.1:${server.address().port}/`);
    await page.waitForFunction(
      () => events.some((e) => e.type === "ready"),
      null,
      { timeout: 45000 },
    );
    const outer = page
      .frames()
      .find((f) => f.url().endsWith("/assets/editor.html"));
    const read = () =>
      outer.evaluate(
        () =>
          new Promise((resolve, reject) => {
            const id = crypto.randomUUID(),
              frame = document.getElementById("diagram");
            const timer = setTimeout(
              () => reject(Error("read timeout")),
              10000,
            );
            const listener = (e) => {
              if (e.source === frame.contentWindow && e.data?.id === id) {
                clearTimeout(timer);
                removeEventListener("message", listener);
                resolve(e.data);
              }
            };
            addEventListener("message", listener);
            frame.contentWindow.postMessage(
              { channel: "secretary-drawio-inner", id, action: "read" },
              "*",
            );
          }),
      );
    const imported = await outer.evaluate(
      (xml) =>
        window.SecretaryEditor.execute("create", { xml, auto_layout: true }),
      source,
    );
    assert.ok(
      imported.reports?.length === 1,
      "import honors explicit auto_layout",
    );
    const aiEdited = await outer.evaluate(xml => window.SecretaryEditor.execute("edit", {
      xml, operations: [{ op: "update", id: "b", label: "Учебный сервис после изменения" }],
    }), source);
    assert.equal(aiEdited.reports?.length, 1, "AI edit always runs layout without an extra tool call");
    const aiCells = engine.inspect(Buffer.from(aiEdited.data_base64, "base64").toString("utf8")).cells;
    assert.equal(aiCells.find(c => c.id === "b").label, "Учебный сервис после изменения");
    assert.ok(aiCells.find(c => c.id === "a").geometry.y < aiCells.find(c => c.id === "b").geometry.y);
    const before = await read();
    await outer.locator("#layout").click();
    await outer.waitForFunction(
      () =>
        document
          .getElementById("status")
          .textContent.includes("Можно отменить"),
      null,
      { timeout: 45000 },
    );
    const after = await read();
    assert.notDeepEqual(
      engine.inspect(after.xml).cells.map((c) => c.geometry),
      engine.inspect(before.xml).cells.map((c) => c.geometry),
    );
    const inner = outer.childFrames()[0];
    const paths = await inner.evaluate(() =>
      Array.from(document.querySelectorAll(".geDiagramContainer svg path"))
        .filter(
          (p) =>
            p.getAttribute("stroke") &&
            !["none", "white"].includes(p.getAttribute("stroke")),
        )
        .map((p) => p.getAttribute("d")),
    );
    assert.ok(
      paths.length >= 2,
      "layout keeps the native edge stroke and arrow visible",
    );
    await inner.locator("body").click({ position: { x: 900, y: 500 } });
    await page.keyboard.press(
      process.platform === "darwin" ? "Meta+z" : "Control+z",
    );
    const undo = await read();
    assert.deepEqual(
      engine.inspect(undo.xml).cells.map((c) => c.geometry),
      engine.inspect(before.xml).cells.map((c) => c.geometry),
      "layout is one undoable edit",
    );
    await outer.locator("#png").click();
    await page.waitForFunction(
      () => events.some((e) => e.type === "download"),
      null,
      { timeout: 30000 },
    );
    const exported = await page.evaluate(() =>
      events.find((e) => e.type === "download"),
    );
    assert.equal(
      Buffer.from(exported.data_base64, "base64").subarray(1, 4).toString(),
      "PNG",
    );
    assert.ok(
      Buffer.from(exported.data_base64, "base64").readUInt32BE(16) > 500,
      "small diagrams export at presentation resolution",
    );
    assert.deepEqual(
      engine.inspect((await read()).xml).cells,
      engine.inspect(undo.xml).cells,
      "export does not replace unsaved document",
    );
    const send = (message) =>
      page.evaluate(
        (message) =>
          document.querySelector("iframe").contentWindow.postMessage(
            {
              channel: "secretary-editor",
              version: 1,
              session: "test-session",
              ...message,
            },
            "*",
          ),
        message,
      );
    await send({ type: "save-request" });
    await page.waitForFunction(() => events.some((e) => e.type === "save"));
    await send({ type: "saved", revision: 2, dirty: false });
    await page.waitForFunction(
      () => events.filter((e) => e.type === "changed").at(-1)?.dirty === false,
    );
    const saves = await page.evaluate(
      () => events.filter((e) => e.type === "save").length,
    );
    await send({ type: "save-request" });
    await page.waitForFunction(
      (count) => events.filter((e) => e.type === "save").length > count,
      saves,
    );
    await outer.locator("#layout").click();
    await outer.waitForFunction(() =>
      document.getElementById("status").textContent.includes("Можно отменить"),
    );
    await send({ type: "saved", revision: 3, dirty: false });
    await outer.waitForFunction(() =>
      document
        .getElementById("status")
        .textContent.includes("ещё не сохранены"),
    );
    assert.equal(
      await page.evaluate(
        () => events.filter((e) => e.type === "changed").at(-1).dirty,
      ),
      true,
      "save acknowledgement preserves newer draft changes",
    );
    const blocked = await outer.evaluate(() =>
      fetch("/api/v1/files/formats").then(
        () => false,
        () => true,
      ),
    );
    assert.ok(blocked, "opaque editor cannot access host API");
    await page
      .screenshot({ path: "dist/drawio/editor-browser.png", fullPage: true })
      .catch(() => {});
    assert.deepEqual(errors, []);
  },
);
