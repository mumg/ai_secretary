// Real browser and API, isolated PostgreSQL. Only the external catalog is mocked.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const { chromium } = require("playwright-core");
(async () => {
  const [base, id, project] = process.argv.slice(2);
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
  try {
    const page = await browser.newPage({
      viewport: { width: 1600, height: 1100 },
    });
    const errors = [];
    page.on("pageerror", (e) => errors.push(e.message));
    await page.route("**/api/v1/admin/setup-wizard", (r) =>
      r.fulfill({ json: { required: false, steps: [] } }),
    );
    await page.route("**/settings/tracking_scopes/catalog", (r) => {
      const data = r.request().postDataJSON(),
        space = data.scope_type === "space";
      return r.fulfill({
        json: {
          items: [
            {
              id: space ? "TEAM" : "42",
              name: space ? "Synthetic section" : "Synthetic page",
            },
          ],
        },
      });
    });
    await page.goto(base + "/admin#sources");
    const card = page
      .locator("#sourceList .source-card")
      .filter({ hasText: "Synthetic tracked source" });
    await card.getByRole("button", { name: "Настроить", exact: true }).click();
    const dialog = page.locator("#pluginSourceWizardDialog");
    await dialog.locator("#pluginSourceWizardNext").click();
    await dialog.locator("#pluginSourceWizardNext").click();
    await dialog.locator("[data-scope-add]").click();
    await dialog
      .locator('[data-scope-query="0"]')
      .fill("https://wiki.example.test/pages/viewpage.action?pageId=42");
    await dialog.locator('[data-scope-find="0"]').click();
    await dialog.locator('[data-scope-project="0"]').selectOption(project);
    await dialog.locator("[data-scope-add]").click();
    await dialog.locator('[data-scope-type="1"]').selectOption("space");
    await dialog.locator('[data-scope-query="1"]').fill("TEAM");
    await dialog.locator('[data-scope-find="1"]').click();
    await dialog.locator('[data-scope-find="1"]').waitFor({ state: "visible" });
    await page.waitForFunction(
      () =>
        document.querySelector('[data-scope-query="1"]') &&
        document.querySelector('[data-scope-query="1"]').value === "Synthetic section",
    );
    for (const width of [1600, 1000]) {
      await page.setViewportSize({ width, height: 1100 });
      const input = await dialog
        .locator('[data-scope-query="0"]')
        .boundingBox();
      const find = await dialog.locator('[data-scope-find="0"]').boundingBox();
      assert.ok(Math.abs(input.y - find.y) < 5, "Find is not beside the input");
      assert.ok(input.width > 100, "page input is too narrow");
      assert.ok(find.x + find.width <= width, "Find overflows viewport");
      if (process.env.WORKFLOW_SCREENSHOT_DIR)
        await page.screenshot({
          path:
            process.env.WORKFLOW_SCREENSHOT_DIR +
            `/source-tracking-${width}.png`,
        });
    }
    await dialog.locator("#pluginSourceWizardNext").click();
    await dialog.waitFor({ state: "hidden" });
    assert.equal(
      await card.getByRole("button", { name: "Проекты", exact: true }).count(),
      0,
    );
    assert.equal(await page.locator("#pluginAdapterDialog").count(), 0);
    assert.match(await card.textContent(), /Synthetic page/);
    assert.match(await card.textContent(), /Synthetic section/);
    assert.match(await card.textContent(), /Synthetic browser project/);
    await page.goto(base + "/admin?palette-check=1#workflows");
    await page
      .getByRole("button", { name: "Создать процесс", exact: true })
      .click();
    await page
      .locator(".wf-catalog button")
      .filter({ hasText: "Сохранить в Confluence" })
      .click();
    const sourceSelect = page.getByLabel("Источник Confluence", {
      exact: true,
    });
    await sourceSelect.waitFor();
    assert.match(await sourceSelect.textContent(), /Synthetic tracked source/);
    await sourceSelect.selectOption(id);
    assert.equal(await sourceSelect.inputValue(), id);
    assert.deepEqual(errors, []);
    console.log(
      "Source tracking rows, mapping persistence and responsive layout passed",
    );
  } finally {
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
