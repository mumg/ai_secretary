// Local-only review server for README captures; serves the real UI with synthetic API data.
const http = require("node:http"),
  crypto = require("node:crypto"),
  fs = require("node:fs"),
  path = require("node:path");
const { createAPI } = require("./tests/fixtures.cjs");
const locale = ["ru", "en", "zh"].includes(process.env.PREVIEW_LOCALE) ? process.env.PREVIEW_LOCALE : "ru";
const { localizeScreenshotFixtures } = require("./screenshot-fixtures.cjs");
const api = createAPI(localizeScreenshotFixtures(locale));
const root = path.resolve(__dirname, "../backend/web");
http
  .createServer(async (req, res) => {
    try {
      if (req.url.startsWith("/api/v1/")) {
        let body = "";
        for await (const chunk of req) body += chunk;
        const r = await api.handle(req.url, { method: req.method, body });
        res.writeHead(r.status, { "Content-Type": "application/json" });
        res.end(JSON.stringify(await r.json()));
        return;
      }
      const pathname = new URL(req.url, "http://localhost").pathname;
      if (pathname === "/app/assets/preview-language.js") {
        res.writeHead(200, { "Content-Type": "text/javascript" });
        res.end(`localStorage.setItem("secretary.language", ${JSON.stringify(locale)});`);
        return;
      }
      const file = pathname.startsWith("/app/assets/")
        ? path.join(root, "assets", path.basename(pathname))
        : path.join(root, "app.html");
      if (!fs.existsSync(file)) {
        res.writeHead(404);
        res.end();
        return;
      }
      res.writeHead(200, {
        "Content-Type": file.endsWith(".css")
          ? "text/css"
          : file.endsWith(".js")
            ? "text/javascript"
            : file.endsWith(".svg") ? "image/svg+xml" : "text/html",
        "Content-Security-Policy":
          "default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self' data:; frame-ancestors 'none'",
      });
      const content = fs.readFileSync(file);
      res.end(file.endsWith("app.html") ? content.toString().replace(
        "<script src=\"/app/assets/i18n.js\" defer></script>",
        "<script src=\"/app/assets/preview-language.js\" defer></script><script src=\"/app/assets/i18n.js\" defer></script>",
      ) : content);
    } catch {
      res.writeHead(500);
      res.end("Preview error");
    }
  })
  .on("upgrade", (req, socket) => {
    socket.on("error", () => socket.destroy());
    if (!req.url.startsWith("/api/v1/realtime?") || !req.headers["sec-websocket-key"]) return socket.destroy();
    const accept = crypto.createHash("sha1").update(req.headers["sec-websocket-key"] + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11").digest("base64");
    socket.write(`HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: ${accept}\r\n\r\n`);
    const payload = Buffer.from(JSON.stringify({ type: "status", data: api.data.system }));
    const frame = Buffer.alloc(4 + payload.length);
    frame[0] = 0x81; frame[1] = 126; frame.writeUInt16BE(payload.length, 2); payload.copy(frame, 4);
    socket.write(frame);
  })
  .listen(8766, "127.0.0.1", () =>
    console.log("Synthetic WEB preview: http://127.0.0.1:8766/app/"),
  );
