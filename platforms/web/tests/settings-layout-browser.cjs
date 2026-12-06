// Check the rendered form against a running server without saving settings.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const { chromium } = require("playwright-core");

async function checkLayout() {
  const executablePath = [
    process.env.CHROME_BIN,
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
    "/usr/bin/chromium",
    "/usr/bin/google-chrome",
  ].find((candidate) => candidate && fs.existsSync(candidate));
  const browser = await chromium.launch({ executablePath });
  try {
    for (const width of [390, 1280]) {
      const page = await browser.newPage({ viewport: { width, height: 900 }, locale: "ru-RU" });
      await page.goto(new URL("/admin", process.argv[2]).href);
      await page.locator('[data-panel="analysisConfig"]').click();
      const checkbox = page.locator("#llmChatHistoryLogging");
      const caption = page.locator("label", { has: checkbox }).locator("span");
      const hint = page.locator("#llmChatHistoryHint");
      const checked = await checkbox.isChecked();
      await caption.click();
      assert.equal(await checkbox.isChecked(), !checked);
      await checkbox.focus();
      await page.keyboard.press("Space");
      assert.equal(await checkbox.isChecked(), checked);
      const box = await checkbox.boundingBox();
      const label = await caption.boundingBox();
      const description = await hint.boundingBox();
      assert.ok(box.width >= 13 && box.width <= 24 && box.height === box.width);
      assert.ok(label.x >= box.x + box.width);
      assert.ok(description.y >= label.y + label.height - 1);
      assert.ok(Math.max(label.x + label.width, description.x + description.width) <= width);
      await page.close();
    }
  } finally {
    await browser.close();
  }
}

checkLayout().catch((error) => { console.error(error); process.exitCode = 1; });
