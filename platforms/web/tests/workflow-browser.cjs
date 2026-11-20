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
    await page
      .getByRole("button", { name: "Изменить через LLM", exact: true })
      .click();
    await page
      .getByLabel("Сообщение редактору")
      .fill("Rename the transformation step");
    // Cancel must discard even a response that arrives later.
    let delayedRequest;
    await page.route("**/admin/workflows/*/prompt/stream", async (route) => {
      delayedRequest = route;
    });
    const pendingChat = page.waitForRequest((r) =>
      r.url().endsWith("/prompt/stream"),
    );
    await page.getByRole("button", { name: "Отправить", exact: true }).click();
    await pendingChat;
    await page
      .getByRole("button", { name: "Отменить запрос", exact: true })
      .waitFor();
    await page
      .getByRole("button", { name: "Отменить запрос", exact: true })
      .click();
    if (delayedRequest) await delayedRequest.abort().catch(() => {});
    await page.unroute("**/admin/workflows/*/prompt/stream");
    await page
      .getByRole("button", { name: "Новый диалог", exact: true })
      .click();
    await page
      .getByLabel("Сообщение редактору")
      .fill("Rename the transformation step");
    const beforePrompt = await page.evaluate(
      async (id) => (await fetch(`/api/v1/admin/workflows/${id}`)).json(),
      definitionID,
    );
    await page.getByRole("button", { name: "Отправить", exact: true }).click();
    await page
      .locator(".wf-prompt-message.assistant.complete")
      .filter({ hasText: "Как назвать этап преобразования?" })
      .waitFor();
    assert.equal(
      await page
        .getByRole("button", { name: "Применить к черновику", exact: true })
        .count(),
      0,
    );
    for (const width of [1100, 1600]) {
      await page.setViewportSize({ width, height: 1000 });
      const layout = await page.evaluate(() => {
        const box = (selector) =>
          document.querySelector(selector).getBoundingClientRect();
        const workspace = box(".wf-workspace"),
          panel = box(".wf-prompt-panel"),
          input = box("#wf-llm-prompt"),
          send = box(".wf-prompt-compose button"),
          canvas = box(".wf-canvas");
        return {
          workspaceWidth: workspace.width,
          panelWidth: panel.width,
          panelRight: panel.right,
          workspaceRight: workspace.right,
          panelLeft: panel.left,
          canvasRight: canvas.right,
          inputRight: input.right,
          sendLeft: send.left,
          inputBottom: input.bottom,
          sendBottom: send.bottom,
          panelBottom: panel.bottom,
        };
      });
      assert.ok(
        layout.panelWidth <= layout.workspaceWidth / 3 + 1,
        "chat exceeds one third",
      );
      assert.ok(
        Math.abs(layout.panelRight - layout.workspaceRight) < 2,
        "chat is not on right",
      );
      assert.ok(
        layout.panelLeft >= layout.canvasRight - 1,
        "chat overlaps canvas",
      );
      assert.ok(
        layout.sendLeft >= layout.inputRight &&
          Math.abs(layout.sendBottom - layout.inputBottom) < 2,
        "send is not beside input",
      );
      assert.ok(layout.inputBottom < layout.panelBottom, "composer is clipped");
      const scroll = await page.evaluate(() => {
        const log = document.querySelector(".wf-prompt-log"),
          input = document.querySelector("#wf-llm-prompt");
        const before = input.getBoundingClientRect().top;
        const filler = document.createElement("p");
        filler.textContent = "Synthetic long history ".repeat(1000);
        log.prepend(filler);
        const overflows = log.scrollHeight > log.clientHeight;
        log.scrollTop = log.scrollHeight;
        const after = input.getBoundingClientRect().top;
        filler.remove();
        return { overflows, before, after };
      });
      assert.ok(scroll.overflows, "long history does not scroll internally");
      assert.ok(
        Math.abs(scroll.before - scroll.after) < 1,
        "history displaced composer",
      );
    }
    if (process.env.WORKFLOW_SCREENSHOT_DIR)
      await page.screenshot({
        path: process.env.WORKFLOW_SCREENSHOT_DIR + "/workflow-prompt-chat.png",
      });
    await page
      .getByLabel("Сообщение редактору")
      .fill("Synthetic LLM edited step");
    await page.getByRole("button", { name: "Отправить", exact: true }).click();
    await page
      .locator(".wf-prompt-message.assistant.complete")
      .filter({ hasText: "Процесс «Synthetic browser workflow» обновлён." })
      .waitFor();
    assert.equal(
      await page
        .getByRole("button", { name: "Применить к черновику", exact: true })
        .count(),
      0,
    );
    const savedReply = await page.locator(".wf-prompt-message.assistant.complete").last().innerText();
    assert.doesNotMatch(savedReply, /Предлагаю|будет/);
    assert.match(savedReply, /Обновлены шаги/);
    assert.match(savedReply, /Процесс «Synthetic browser workflow» обновлён/);
    await page
      .locator(".vue-flow__node")
      .filter({ hasText: "Synthetic LLM edited step" })
      .waitFor();
    await page.waitForFunction(
      async ({ id, published }) => {
        const d = await (await fetch(`/api/v1/admin/workflows/${id}`)).json();
        return (
          d.draft.nodes.some((n) => n.name === "Synthetic LLM edited step") &&
          d.published_version === published
        );
      },
      { id: definitionID, published: beforePrompt.published_version },
    );
    const graphAfterAutomaticSave = await page.evaluate(
      async (id) =>
        (await (await fetch(`/api/v1/admin/workflows/${id}`)).json()).draft,
      definitionID,
    );
    await page.getByLabel("Сообщение редактору").fill("Invalid port request");
    await page.getByRole("button", { name: "Отправить", exact: true }).click();
    await page
      .locator(".wf-prompt-message.assistant.complete")
      .filter({ hasText: "Предложение не прошло проверку" })
      .waitFor();
    assert.deepEqual(
      await page.evaluate(
        async (id) =>
          (await (await fetch(`/api/v1/admin/workflows/${id}`)).json()).draft,
        definitionID,
      ),
      graphAfterAutomaticSave,
    );
    await page.route(
      `**/api/v1/admin/workflows/${definitionID}`,
      async (route) => {
        const request = route.request();
        if (
          request.method() === "PUT" &&
          request
            .postDataJSON()
            .graph.nodes.some((n) => n.name === "Synthetic rejected save")
        )
          return route.fulfill({
            status: 409,
            contentType: "application/json",
            body: JSON.stringify({ detail: "Synthetic save conflict" }),
          });
        return route.continue();
      },
    );
    await page.getByLabel("Сообщение редактору").fill("Synthetic failed save");
    await page.getByRole("button", { name: "Отправить", exact: true }).click();
    await page
      .locator(".wf-prompt-message.assistant.error")
      .filter({ hasText: "Synthetic save conflict" })
      .waitFor();
    assert.equal(
      await page
        .locator(".vue-flow__node")
        .filter({ hasText: "Synthetic rejected save" })
        .count(),
      0,
    );
    assert.deepEqual(
      await page.evaluate(
        async (id) =>
          (await (await fetch(`/api/v1/admin/workflows/${id}`)).json()).draft,
        definitionID,
      ),
      graphAfterAutomaticSave,
    );
    await page.unroute(`**/api/v1/admin/workflows/${definitionID}`);
    await page.locator('.wf-error button[aria-label="Закрыть"]').click();
    await page.locator(".wf-canvas").click({ position: { x: 12, y: 12 } });
    await page.keyboard.press("Control+z");
    await page.waitForFunction(
      () =>
        !Array.from(document.querySelectorAll(".vue-flow__node")).some((n) =>
          n.textContent.includes("Synthetic LLM edited step"),
        ),
    );
    await page.keyboard.press("Control+Shift+z");
    await page
      .locator(".vue-flow__node")
      .filter({ hasText: "Synthetic LLM edited step" })
      .waitFor();
    await page.waitForFunction(
      async (id) =>
        (
          await (await fetch(`/api/v1/admin/workflows/${id}`)).json()
        ).draft.nodes.some((n) => n.name === "Synthetic LLM edited step"),
      definitionID,
    );

    await page
      .getByRole("button", { name: "Изменить через LLM", exact: true })
      .click();

    await page
      .getByRole("button", { name: "Изменить через LLM", exact: true })
      .click();
    assert.ok(
      (
        await page.getByRole("log", { name: "Диалог с LLM" }).textContent()
      ).includes("Rename the transformation step"),
    );
    await page
      .getByRole("button", { name: "Изменить через LLM", exact: true })
      .click();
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
    const connectionSelect = page.getByLabel("Источник Confluence", {
      exact: true,
    });
    await connectionSelect.waitFor();
    assert.equal(
      await connectionSelect.locator("option:not([disabled])").count(),
      0,
    );
    assert.match(
      await connectionSelect.textContent(),
      /Нет источников Confluence/,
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
    await page.getByRole("button", { name: "Изменить: Название" }).click();
    await page.locator("#review-field-input").fill("Synthetic browser edited");
    assert.equal(
      await page.locator('[data-review-decision="APPROVED"]').isDisabled(),
      true,
    );
    await page.locator("#review-field-done").click();
    await page.locator("#review-field-dialog").waitFor({ state: "hidden" });
    await page.locator('[data-review-decision="APPROVED"][data-revision="2"]').click();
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
