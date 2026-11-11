"use strict";
// Server implementation of the same editor interface used by the desktop.
const { chromium } = require("playwright-core");
const fs = require("node:fs/promises");
const path = require("node:path");
const types = {
  ".html": "text/html",
  ".js": "text/javascript",
  ".css": "text/css",
  ".json": "application/json",
  ".xml": "application/xml",
  ".txt": "text/plain",
  ".png": "image/png",
  ".jpg": "image/jpeg",
  ".jpeg": "image/jpeg",
  ".gif": "image/gif",
  ".svg": "image/svg+xml",
  ".woff": "font/woff",
  ".woff2": "font/woff2",
  ".ttf": "font/ttf",
  ".ico": "image/x-icon",
};
let browser,
  finished = false;
async function finish(result, error) {
  if (finished) return;
  finished = true;
  clearTimeout(timer);
  const encoded = JSON.stringify(error ? { error } : { result });
  // stdout is a pipe to the host. Exiting before its write callback drops
  // the tail of large PNG/JSON responses even when the operation succeeded.
  const frame = "SECRETARY_EDITOR_RESULT:" + encoded + "\n";
  let delivered = false;
  if (Buffer.byteLength(frame) <= 24 * 1024 * 1024)
    delivered = await new Promise((resolve) => {
      process.stdout.once("error", () => resolve(false));
      process.stdout.write(frame, (error) => resolve(!error));
    });
  await browser?.close().catch(() => {});
  process.exit(error || !delivered ? 1 : 0);
}
const timer = setTimeout(
  () => finish(null, "Editor operation timed out"),
  50000,
);
process.on("SIGTERM", () => finish(null, "Editor operation cancelled"));
process.on("SIGINT", () => finish(null, "Editor operation cancelled"));
async function main() {
  let raw = "";
  for await (const chunk of process.stdin) {
    raw += chunk;
    if (Buffer.byteLength(raw) > 8 * 1024 * 1024) throw Error("Input limit");
  }
  const job = JSON.parse(raw);
  if (
    !path.isAbsolute(job.root) ||
    !job.entrypoint ||
    job.entrypoint.includes("..") ||
    !job.operation
  )
    throw Error("Invalid job");
  const root = await fs.realpath(job.root),
    origin = "https://editor.invalid/";
  browser = await chromium.launch({
    executablePath: process.env.SECRETARY_EDITOR_BROWSER || "/usr/bin/chromium",
    headless: true,
    chromiumSandbox: true,
    args: [
      "--disable-dev-shm-usage",
      "--force-webrtc-ip-handling-policy=disable_non_proxied_udp",
      "--js-flags=--max-old-space-size=256",
    ],
  });
  const context = await browser.newContext({
    acceptDownloads: false,
    serviceWorkers: "block",
    viewport: { width: 1600, height: 1000 },
  });
  await context.routeWebSocket("**/*", (route) => route.close());
  await context.route("**/*", async (route) => {
    try {
      const request = route.request(),
        url = new URL(request.url());
      if (!request.url().startsWith(origin) || request.method() !== "GET")
        return route.abort();
      const file = await fs.realpath(
        path.resolve(root, decodeURIComponent(url.pathname).slice(1)),
      );
      if (!file.startsWith(root + path.sep)) return route.abort();
      const body = await fs.readFile(file);
      if (body.length > 32 * 1024 * 1024) return route.abort();
      await route.fulfill({
        body,
        headers: {
          "Content-Type":
            types[path.extname(file)] || "application/octet-stream",
          "Access-Control-Allow-Origin": "*",
          "Content-Security-Policy":
            "default-src 'none'; script-src https://editor.invalid/ 'unsafe-inline' 'unsafe-eval'; style-src https://editor.invalid/ 'unsafe-inline'; img-src https://editor.invalid/ data: blob:; font-src https://editor.invalid/ data:; connect-src https://editor.invalid/; frame-src https://editor.invalid/; worker-src https://editor.invalid/ blob:; base-uri 'none'; object-src 'none'; form-action 'none'",
        },
      });
    } catch {
      await route.abort().catch(() => {});
    }
  });
  const page = await context.newPage();
  page.on("popup", (popup) => popup.close());
  await page.goto(origin + job.entrypoint + "?background=1", {
    waitUntil: "load",
  });
  const result = await page.evaluate(
    ({ operation, args }) => window.SecretaryEditor.execute(operation, args),
    { operation: job.operation, args: job.arguments },
  );
  await finish(result);
}
main().catch(() => finish(null, "Editor operation failed"));
