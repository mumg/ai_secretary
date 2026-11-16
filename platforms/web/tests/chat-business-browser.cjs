// Explicit real-model UI acceptance against an isolated llm_lab.py stand.
// No API stubs, injected results or technical rescue messages.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { chromium } = require("playwright-core");

(async () => {
  const root = path.resolve(__dirname, "../../..");
  const statePath = path.resolve(
    process.argv[2] || path.join(root, "dist/llm-lab-business-ui/state.json"),
  );
  assert.ok(
    statePath.startsWith(path.join(root, "dist") + path.sep),
    "use a disposable lab state",
  );
  const state = JSON.parse(fs.readFileSync(statePath, "utf8"));
  assert.equal(state.checkout, root);
  assert.equal(state.root, path.dirname(statePath));
  assert.equal(state.running, true);
  assert.equal(new URL(state.url).hostname, "127.0.0.1");
  const output = path.join(state.root, "artifacts", "browser-" + Date.now());
  fs.mkdirSync(output, { recursive: true, mode: 0o700 });
  const executablePath = [
    process.env.CHROME_BIN,
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
    "/usr/bin/chromium",
    "/usr/bin/google-chrome",
  ].find((p) => p && fs.existsSync(p));
  const browser = await chromium.launch({
    executablePath,
    headless: true,
    args: ["--disable-background-networking", "--no-first-run"],
  });
  const context = await browser.newContext({
    viewport: { width: 1440, height: 1100 },
    permissions: ["clipboard-read", "clipboard-write"],
  });
  const page = await context.newPage();
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  const started = Date.now();
  const result = {
    passed: false,
    model: state.model,
    user_query:
      "Подготовь короткую памятку для руководителя проекта: проверить сроки, согласовать бюджет, назначить ответственного. Сохрани её текстовым файлом и покажи здесь.",
  };
  try {
    await page.goto(state.url);
    await page.locator('[data-tab="chat"]').click();
    await page.getByRole("button", { name: "Новый чат", exact: true }).click();
    await page.locator("#message").fill(result.user_query);
    await page.getByRole("button", { name: "Отправить", exact: true }).click();
    await page
      .locator(".chat-turn .chat-meta")
      .filter({ hasText: "Завершена" })
      .waitFor({ timeout: 12 * 60 * 1000 });
    const source = page.locator(".preview-source code");
    await source.waitFor({ timeout: 12 * 60 * 1000 });
    assert.equal(await source.count(), 1);
    const text = await source.innerText();
    for (const invented of ["до конца", "завтра", "сегодня"])
      assert.ok(
        !text.toLowerCase().includes(invented),
        "unsolicited deadline: " + invented,
      );
    for (const topic of ["срок", "бюджет", "ответствен"])
      assert.ok(text.toLowerCase().includes(topic), topic);
    await page
      .getByRole("button", { name: "Скопировать", exact: true })
      .click();
    await page
      .getByRole("button", { name: "Скопировано", exact: true })
      .waitFor();
    await page.locator("#message").focus();
    await page.keyboard.press("ControlOrMeta+V");
    await page.waitForFunction(
      (expected) => document.querySelector("#message").value === expected,
      text,
    );
    assert.equal(
      await page.locator("#message").inputValue(),
      text,
      "paste must reproduce the literal file",
    );
    await page.locator("#message").fill("");
    await page.screenshot({
      path: path.join(output, "desktop.png"),
      fullPage: true,
    });
    await page.reload();
    await page.locator('[data-tab="chat"]').click();
    await source.waitFor();
    assert.equal(
      await source.innerText(),
      text,
      "saved preview survives reopening",
    );
    await page.setViewportSize({ width: 640, height: 1000 });
    const copy = page.getByRole("button", { name: "Скопировать", exact: true });
    await copy.scrollIntoViewIfNeeded();
    const box = await copy.boundingBox();
    assert.ok(
      box && box.x >= 0 && box.x + box.width <= 640,
      "copy remains on screen",
    );
    await page.screenshot({
      path: path.join(output, "narrow.png"),
      fullPage: true,
    });
    assert.deepEqual(errors, [], "uncaught browser errors");
    Object.assign(result, {
      passed: true,
      source_characters: [...text].length,
      exact_clipboard_paste: true,
      persisted_after_reload: true,
      narrow_layout: true,
    });
  } catch (error) {
    result.error = error.message;
    await page
      .screenshot({ path: path.join(output, "failure.png"), fullPage: true })
      .catch(() => {});
    process.exitCode = 1;
  } finally {
    Object.assign(result, {
      elapsed_seconds: (Date.now() - started) / 1000,
      browser_errors: errors,
    });
    fs.writeFileSync(
      path.join(output, "result.json"),
      JSON.stringify(result, null, 2),
      { mode: 0o600 },
    );
    console.log(JSON.stringify({ ...result, output }));
    await browser.close();
  }
})().catch((error) => {
  console.error(error.message);
  process.exitCode = 1;
});
