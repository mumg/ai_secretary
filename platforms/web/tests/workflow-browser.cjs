// Executed by the Go integration test against a real, isolated PostgreSQL schema.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const { chromium } = require("playwright-core");
(async () => {
  const [base, definitionID, title] = process.argv.slice(2);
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
      viewport: { width: 1600, height: 1000 },
    });
    const errors = [];
    page.on("pageerror", (e) => errors.push(e.message));
    // Onboarding is independent of this synthetic UI journey.
    await page.route("**/api/v1/admin/setup-wizard", (r) =>
      r.fulfill({ json: { required: false, steps: [] } }),
    );
    await page.goto(base + "/admin#workflows");
    await page.waitForTimeout(800);
    if (errors.length) throw Error(errors.join("\n"));
    console.log(
      "initial workflows",
      await page.locator(".wf-list-item").count(),
      await page.locator(".wf-error").allTextContents(),
    );
    const importButton = page.getByRole("button", {
      name: "Импортировать процесс",
      exact: true,
    });
    await importButton.waitFor();
    assert.equal(await page.locator(".wf-file-input").isVisible(), false);
    const fileChooser = page.waitForEvent("filechooser");
    await importButton.click();
    await fileChooser;
    for (const width of [1600, 640]) {
      await page.setViewportSize({ width, height: 1000 });
      const importBox = await importButton.boundingBox();
      const createBox = await page
        .getByRole("button", { name: "Создать процесс", exact: true })
        .boundingBox();
      assert.ok(
        importBox.x + importBox.width <= createBox.x ||
          importBox.y + importBox.height <= createBox.y,
        "workflow actions overlap",
      );
      assert.ok(
        createBox.x + createBox.width <= width,
        "workflow action overflows viewport",
      );
      if (process.env.WORKFLOW_SCREENSHOT_DIR)
        await page.screenshot({
          path:
            process.env.WORKFLOW_SCREENSHOT_DIR + `/workflow-list-${width}.png`,
        });
    }
    await page.setViewportSize({ width: 1600, height: 1000 });
    await page
      .locator(".wf-list-item")
      .filter({ hasText: "Synthetic browser workflow" })
      .click();
    await page.waitForTimeout(300);
    if (errors.length) throw Error(errors.join("\n"));
    const editorErrors = await page.locator(".wf-error").allTextContents();
    assert.deepEqual(editorErrors, []);
    await page.locator(".vue-flow__node").first().waitFor();
    if (process.env.WORKFLOW_SCREENSHOT_DIR)
      await page.screenshot({
        path: process.env.WORKFLOW_SCREENSHOT_DIR + "/workflow-editor.png",
      });
    for (const name of [
      "Сохранить в Confluence",
      "Отправить письмо",
      "Выполнить JavaScript",
      "Опциональный вызов",
    ]) {
      const button = page
        .locator(".wf-catalog button")
        .filter({ hasText: name });
      await button.waitFor();
      await button.locator("img").evaluate((img) => img.decode());
      assert.ok(
        await button.locator("img").evaluate((img) => img.naturalWidth > 0),
      );
    }
    assert.equal(
      await page
        .locator(".wf-catalog button")
        .filter({ hasText: "Ревью изменений кода" })
        .count(),
      0,
    );
    const confluenceTool = page
      .locator(".wf-catalog button")
      .filter({ hasText: "Сохранить в Confluence" });
    await confluenceTool.click();
    const connectionSelect = page.getByLabel("Подключение Confluence", {
      exact: true,
    });
    await connectionSelect.waitFor();
    assert.equal(
      await connectionSelect.locator("option:not([disabled])").count(),
      0,
    );
    assert.match(
      await connectionSelect.textContent(),
      /Нет подключений Confluence/,
    );
    await page
      .getByRole("button", { name: "Удалить шаг", exact: true })
      .click();
    await page.locator(".vue-flow__node").first().click();
    const objectType = page.getByLabel("Тип объекта", { exact: true });
    await objectType.selectOption("merge_request");
    assert.equal(
      await objectType
        .locator("option:checked")
        .textContent()
        .then((s) => s.trim()),
      "MR",
    );
    await objectType.selectOption("message");
    assert.equal(
      await page.getByText("Действия на объектах", { exact: true }).count(),
      0,
    );
    await page
      .getByLabel("Кнопка действия на объекте", { exact: true })
      .check();
    await page
      .getByLabel("Код действия", { exact: true })
      .fill("synthetic-browser-action");
    await page
      .getByLabel("Текст кнопки", { exact: true })
      .fill("Synthetic browser action");
    await page
      .getByRole("button", { name: "Добавить условие", exact: true })
      .click();
    await page.getByLabel("Поле условия", { exact: true }).fill("title");
    await page
      .getByLabel("Тип значения условия", { exact: true })
      .selectOption("object");
    assert.equal(
      await page.getByLabel("Значение условия", { exact: true }).inputValue(),
      "[]",
    );
    await page
      .getByLabel("Тип значения условия", { exact: true })
      .selectOption("string");
    await page
      .getByLabel("Значение условия", { exact: true })
      .fill("Synthetic");
    await page
      .getByRole("button", { name: "Добавить условие", exact: true })
      .click();
    await page
      .getByLabel("Поле условия", { exact: true })
      .nth(1)
      .fill("creator");
    await page
      .getByLabel("Проверка условия", { exact: true })
      .nth(1)
      .selectOption("is_me");
    await page.getByRole("button", { name: "Сохранить", exact: true }).click();
    await page.waitForFunction(async (id) => {
      const d = await (await fetch("/api/v1/admin/workflows/" + id)).json();
      const a = d.draft.nodes.find((n) => n.parameters.action)?.parameters
        .action;
      return (
        a?.id === "synthetic-browser-action" &&
        a.checks?.length === 2 &&
        a.checks[1].operator === "is_me"
      );
    }, definitionID);
    const savedAction = await page.evaluate(
      async (id) =>
        (
          await (await fetch("/api/v1/admin/workflows/" + id)).json()
        ).draft.nodes.find((n) => n.parameters.action)?.parameters.action,
      definitionID,
    );
    assert.equal(savedAction.id, "synthetic-browser-action");
    assert.equal(savedAction.checks.length, 2);
    assert.equal(savedAction.checks[1].operator, "is_me");
    const downloadPromise = page.waitForEvent("download");
    await page.getByRole("button", { name: "Экспорт", exact: true }).click();
    const download = await downloadPromise;
    const pack = JSON.parse(fs.readFileSync(await download.path(), "utf8"));
    assert.equal(pack.format, "improver.workflow");
    assert.equal(pack.format_version, 1);
    pack.workflow.name = "Synthetic imported browser workflow";
    await page.locator(".wf-file-input").setInputFiles({
      name: "synthetic.improver.json",
      mimeType: "application/json",
      buffer: Buffer.from(JSON.stringify(pack)),
    });
    await page
      .getByRole("button", { name: "Импортировать черновик", exact: true })
      .click();
    await page.waitForFunction(
      () =>
        document.querySelector('[aria-label="Название процесса"]')?.value ===
        "Synthetic imported browser workflow",
    );
    assert.equal(await page.locator(".wf-enabled input").isChecked(), false);
    await page
      .getByRole("button", { name: "Удалить процесс", exact: true })
      .click();
    await page
      .getByRole("alertdialog")
      .getByRole("button", { name: "Отмена", exact: true })
      .click();
    assert.equal(await page.getByRole("alertdialog").count(), 0);
    await page
      .getByRole("button", { name: "Удалить процесс", exact: true })
      .click();
    await page
      .getByRole("alertdialog")
      .getByRole("button", { name: "Удалить", exact: true })
      .click();
    await page.locator(".wf-list").waitFor();
    await page
      .locator(".wf-list-item")
      .filter({ hasText: "Synthetic imported browser workflow" })
      .waitFor({ state: "hidden" });
    await page
      .locator(".wf-list-item")
      .filter({ hasText: "Базовая обработка объекта" })
      .click();
    assert.equal(
      await page
        .getByRole("button", { name: "Удалить процесс", exact: true })
        .count(),
      0,
    );
    await page.getByRole("button", { name: "← Список", exact: true }).click();
    await page
      .locator(".wf-list-item")
      .filter({ hasText: "Synthetic browser workflow" })
      .click();
    await page.getByRole("button", { name: "← Список", exact: true }).click();
    await page
      .locator(".wf-list-item")
      .filter({ hasText: "Synthetic merge local" })
      .click();
    const updatePanel = page.locator("details.wf-update-panel");
    await updatePanel.waitFor();
    assert.equal(await updatePanel.locator(".wf-merge-conflict").count(), 1);
    await updatePanel.locator("select").selectOption("incoming");
    await updatePanel
      .getByRole("button", { name: "Применить слияние", exact: true })
      .click();
    await page.waitForFunction(
      () =>
        document.querySelector('[aria-label="Название процесса"]')?.value ===
        "Synthetic merge incoming",
    );
    assert.equal(await page.locator("details.wf-update-panel").count(), 0);
    await page.getByRole("button", { name: "← Список", exact: true }).click();
    await page
      .locator(".wf-list-item")
      .filter({ hasText: "Synthetic structural process" })
      .click();
    await updatePanel.waitFor();
    let sawStructural = false;
    for (let attempt = 0; attempt < 12; attempt++) {
      const selects = updatePanel.locator(".wf-merge-conflict select");
      const unresolved = await selects.evaluateAll((elements) =>
        elements.findIndex((element) => element.selectedIndex === 0),
      );
      if (unresolved < 0) break;
      const response = page.waitForResponse(
        (r) =>
          r.url().endsWith("/preview-update") &&
          r.request().method() === "POST",
      );
      await selects.nth(unresolved).selectOption("incoming");
      assert.equal((await response).status(), 200);
      await page.waitForFunction(
        () => !document.querySelector(".wf-merge-conflict select[disabled]"),
      );
      sawStructural ||=
        (await updatePanel.textContent()).includes("графа") &&
        (await updatePanel.textContent()).includes("целиком");
    }
    assert.equal(
      sawStructural,
      true,
      "structural conflict was not exposed in the editor",
    );
    const applied = page.waitForResponse(
      (r) =>
        r.url().endsWith("/resolve-update") && r.request().method() === "POST",
    );
    await updatePanel
      .getByRole("button", { name: "Применить слияние", exact: true })
      .click();
    assert.equal((await applied).status(), 200);
    await updatePanel.waitFor({ state: "hidden" });
    assert.deepEqual(await page.locator(".wf-error").allTextContents(), []);

    await page.getByRole("button", { name: "← Список", exact: true }).click();
    await page
      .locator(".wf-list-item")
      .filter({ hasText: "Synthetic browser workflow" })
      .click();
    const area = await page.locator(".wf-canvas").boundingBox();
    assert.ok(area.width > 650 && area.height > 500, JSON.stringify(area));
    await page.getByRole("button", { name: "Симуляция", exact: true }).click();
    await page.getByPlaceholder("Найти по теме или названию").fill(title);
    await page
      .locator(".wf-input-results button")
      .filter({ hasText: title })
      .click();
    await page
      .getByRole("button", { name: "Запустить симуляцию", exact: true })
      .click();
    await page
      .locator(".wf-debug-banner")
      .filter({ hasText: "Ожидает Review" })
      .waitFor({ timeout: 15000 });
    const session = await page.evaluate(
      async () => await (await fetch("/api/v1/admin/workflow-session")).json(),
    );
    assert.equal(session.definition_id, definitionID);
    assert.ok(session.run_id);
    if (process.env.WORKFLOW_SCREENSHOT_DIR)
      await page.screenshot({
        path: process.env.WORKFLOW_SCREENSHOT_DIR + "/workflow-review.png",
      });
    await page.getByRole("link", { name: "Открыть Review" }).click();
    await page
      .locator('[data-open-kind="review"]')
      .filter({ hasText: "Synthetic browser approval" })
      .click();
    await page
      .locator("#review-context-editor")
      .fill(JSON.stringify({ name: "Synthetic browser edited" }));
    assert.equal(
      await page.locator('[data-review-decision="APPROVED"]').isDisabled(),
      true,
    );
    await page.locator("[data-review-save]").click();
    await page.locator('#review-context-editor[data-revision="2"]').waitFor();
    await page.locator('[data-review-decision="APPROVED"]').click();
    await page.goto(base + "/admin");
    await page
      .locator(".wf-debug-banner")
      .filter({ hasText: "Завершено" })
      .waitFor({ timeout: 15000 });
    const restored = await page.evaluate(
      async () => await (await fetch("/api/v1/admin/workflow-session")).json(),
    );
    assert.equal(restored.run_id, session.run_id);
    await page.getByRole("button", { name: "Контекст", exact: true }).click();
    await page.locator(".wf-context-entry").first().waitFor();
    const run = await page.evaluate(
      async (id) =>
        await (await fetch("/api/v1/admin/workflow-runs/" + id)).json(),
      session.run_id,
    );
    assert.equal(run.state, "COMPLETED");
    assert.equal(
      run.output.context.created_task.title,
      "Synthetic browser edited",
    );
    assert.ok(run.history.some((e) => e.kind === "transition"));
    assert.ok(run.history.some((e) => e.kind === "review_edit"));
    assert.ok(
      (await page.locator(".vue-flow__edge-path.traversed").count()) > 0,
    );
    await page.reload();
    await page
      .locator(".wf-debug-banner")
      .filter({ hasText: "Завершено" })
      .waitFor();
    if (process.env.WORKFLOW_SCREENSHOT_DIR)
      await page.screenshot({
        path: process.env.WORKFLOW_SCREENSHOT_DIR + "/workflow-completed.png",
      });
    assert.deepEqual(errors, []);
    console.log(
      "Workflow browser journey passed: selection, isolated simulation, Review edit, navigation and reload restore.",
    );
  } finally {
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
