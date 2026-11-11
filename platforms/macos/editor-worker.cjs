"use strict";
// Generic package renderer: no document-format code, no Node in the page.
const { app, BrowserWindow, session, protocol } = require("electron");
const fs = require("node:fs/promises");
const path = require("node:path");
const os = require("node:os");
const crypto = require("node:crypto");
app.disableHardwareAcceleration();
app.commandLine.appendSwitch(
  "force-webrtc-ip-handling-policy",
  "disable_non_proxied_udp",
);
app.commandLine.appendSwitch("js-flags", "--max-old-space-size=256");
protocol.registerSchemesAsPrivileged([
  {
    scheme: "secretary-editor",
    privileges: {
      standard: true,
      secure: true,
      supportFetchAPI: true,
      corsEnabled: true,
    },
  },
]);
const mime = {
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
let window,
  profile,
  managedProfile = false,
  finished = false;
const deadline = setTimeout(
  () => finish(null, "Editor operation timed out"),
  50000,
);
process.on("SIGINT", () => finish(null, "Editor operation cancelled"));
process.on("SIGTERM", () => finish(null, "Editor operation cancelled"));
async function finish(result, error) {
  if (finished) return;
  finished = true;
  clearTimeout(deadline);
  const value = JSON.stringify(error ? { error } : { result });
  // stdout is a pipe to the host. Exiting before its write callback drops
  // the tail of large PNG/JSON responses even when the operation succeeded.
  // Electron's GUI stdout encodes plain strings as latin1 and mangles
  // non-ASCII markers, so the frame always goes out as a UTF-8 buffer.
  const frame = Buffer.from("SECRETARY_EDITOR_RESULT:" + value + "\n", "utf8");
  let delivered = false;
  if (frame.length <= 24 * 1024 * 1024)
    delivered = await new Promise((resolve) => {
      process.stdout.once("error", () => resolve(false));
      process.stdout.write(frame, (error) => resolve(!error));
    });
  // Keep the last hidden window alive until stdout drains: Electron can
  // otherwise quit on window-all-closed before the write callback fires.
  try {
    window?.destroy();
  } catch {}
  if (profile && !managedProfile)
    await fs.rm(profile, { recursive: true, force: true }).catch(() => {});
  app.exit(error || !delivered ? 1 : 0);
}
async function main() {
  let input = "";
  for await (const chunk of process.stdin) {
    input += chunk;
    if (Buffer.byteLength(input) > 8 * 1024 * 1024) throw Error("Input limit");
  }
  const job = JSON.parse(input);
  if (
    !path.isAbsolute(job.root) ||
    !job.entrypoint ||
    job.entrypoint.includes("..") ||
    !job.operation
  )
    throw Error("Invalid job");
  const root = await fs.realpath(job.root);
  managedProfile = typeof job.profile_directory === "string";
  if (managedProfile) {
    profile = path.join(
      await fs.realpath(path.dirname(job.profile_directory)),
      path.basename(job.profile_directory),
    );
    if (path.dirname(profile) !== path.dirname(root) || profile === root)
      throw Error("Invalid profile directory");
    await fs.mkdir(profile, { recursive: false, mode: 0o700 });
  } else
    profile = await fs.mkdtemp(
      path.join(os.tmpdir(), "secretary-editor-profile-"),
    );
  app.setPath("userData", profile);
  await app.whenReady();
  app.dock?.hide();
  const partition = session.fromPartition("editor-" + crypto.randomUUID(), {
    cache: false,
  });
  partition.setPermissionRequestHandler((_, __, callback) => callback(false));
  partition.setPermissionCheckHandler(() => false);
  const base = "secretary-editor://package/";
  partition.webRequest.onBeforeRequest((details, callback) =>
    callback({
      cancel:
        !details.url.startsWith(base) &&
        !details.url.startsWith("data:") &&
        !details.url.startsWith("blob:"),
    }),
  );
  await partition.protocol.handle("secretary-editor", async (request) => {
    try {
      const url = new URL(request.url);
      if (url.host !== "package" || request.method !== "GET")
        return new Response("", { status: 403 });
      const relative = decodeURIComponent(url.pathname).replace(/^\//, "");
      const file = await fs.realpath(path.resolve(root, relative));
      if (!file.startsWith(root + path.sep))
        return new Response("", { status: 403 });
      const bytes = await fs.readFile(file);
      if (bytes.length > 32 * 1024 * 1024)
        return new Response("", { status: 413 });
      return new Response(bytes, {
        headers: {
          "Content-Type":
            mime[path.extname(file)] || "application/octet-stream",
          "Access-Control-Allow-Origin": "*",
          "Content-Security-Policy":
            "default-src 'none'; script-src secretary-editor: 'unsafe-inline' 'unsafe-eval'; style-src secretary-editor: 'unsafe-inline'; img-src secretary-editor: data: blob:; font-src secretary-editor: data:; connect-src secretary-editor:; frame-src secretary-editor:; worker-src secretary-editor: blob:; base-uri 'none'; form-action 'none'; object-src 'none'",
        },
      });
    } catch {
      return new Response("", { status: 404 });
    }
  });
  window = new BrowserWindow({
    show: false,
    width: 1600,
    height: 1000,
    webPreferences: {
      session: partition,
      nodeIntegration: false,
      contextIsolation: true,
      sandbox: true,
      webSecurity: true,
      backgroundThrottling: false,
    },
  });
  window.webContents.setWindowOpenHandler(() => ({ action: "deny" }));
  window.webContents.on("will-navigate", (event) => event.preventDefault());
  window.webContents.on("will-attach-webview", (event) =>
    event.preventDefault(),
  );
  await window.loadURL(base + job.entrypoint + "?background=1");
  const result = await window.webContents.executeJavaScript(
    `Promise.resolve(window.SecretaryEditor.execute(${JSON.stringify(job.operation)},${JSON.stringify(job.arguments)}))`,
  );
  await finish(result);
}
main().catch(() => finish(null, "Editor operation failed"));
