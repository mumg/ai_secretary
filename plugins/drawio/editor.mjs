import * as engine from "./engine.mjs";

const frame = document.getElementById("diagram"),
  status = document.getElementById("status");
let layoutWorker, cancelLayout;
let hostedToolbar = false;
const nav = document.querySelector("nav");
const toolbarIDs = ["download", "png", "layout", "algorithm", "pages", "cancel"];
function publishToolbar() {
  if (!hostedToolbar) return;
  notify("toolbar", {
    controls: toolbarIDs.map(id => {
      const el = document.getElementById(id);
      return {
        id, type: el.tagName === "SELECT" ? "select" : "button",
        label: el.getAttribute("aria-label") || el.textContent.trim(),
        disabled: el.disabled, hidden: el.hidden, value: el.value,
        ...(el.tagName === "SELECT"
          ? { options: [...el.options].map(o => ({ value: o.value, label: o.textContent })) }
          : { paths: [...el.querySelectorAll("svg path")].map(p => p.getAttribute("d")) }),
      };
    }),
    status: status.textContent,
  });
}
new MutationObserver(publishToolbar).observe(nav, {subtree:true, childList:true, characterData:true, attributes:true, attributeFilter:["disabled", "hidden"]});
document.getElementById("pages").addEventListener("change", publishToolbar);
const pending = new Map();
let session = null,
  downloadFilename = "diagram.drawio",
  revision = 0,
  currentXML = "",
  savingXML = "",
  busy = false;
let readyResolve;
const ready = new Promise((resolve) => {
  readyResolve = resolve;
});
const encode = (text) => {
  const bytes = new TextEncoder().encode(text);
  let raw = "";
  for (const b of bytes) raw += String.fromCharCode(b);
  return btoa(raw);
};
const decode = (value) =>
  new TextDecoder("utf-8", { fatal: true }).decode(
    Uint8Array.from(atob(value), (c) => c.charCodeAt(0)),
  );
const notify = (type, body = {}) => {
  if (session)
    parent.postMessage(
      { channel: "secretary-editor", version: 1, session, type, ...body },
      "*",
    );
};
function drawio(action, extra = {}) {
  frame.contentWindow.postMessage(JSON.stringify({ action, ...extra }), "*");
}
function hook(action, extra = {}) {
  return new Promise((resolve, reject) => {
    const id = crypto.randomUUID();
    const timer = setTimeout(() => {
      pending.delete(id);
      reject(Error("Редактор не ответил"));
    }, 15000);
    pending.set(id, {
      resolve: (v) => {
        clearTimeout(timer);
        resolve(v);
      },
      reject: (e) => {
        clearTimeout(timer);
        reject(e);
      },
    });
    frame.contentWindow.postMessage(
      { channel: "secretary-drawio-inner", id, action, ...extra },
      "*",
    );
  });
}
function eventWait(type, action, timeout = 30000) {
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => {
      pending.delete(type);
      reject(Error("Время операции редактора истекло"));
    }, timeout);
    pending.set(type, {
      resolve: (v) => {
        clearTimeout(timer);
        resolve(v);
      },
      reject,
    });
    action();
  });
}
async function autoLayout(xml, options) {
  const source = await fetch("layout-worker.js").then((r) => {
    if (!r.ok) throw Error("Layout engine unavailable");
    return r.text();
  });
  const url = URL.createObjectURL(
    new Blob([source], { type: "text/javascript" }),
  );
  try {
    return await new Promise((resolve, reject) => {
      layoutWorker = new Worker(url);
      const done = (error, value) => {
        clearTimeout(timer);
        layoutWorker.terminate();
        layoutWorker = null;
        cancelLayout = null;
        document.getElementById("cancel").hidden = true;
        error ? reject(Error(error)) : resolve(value);
      };
      const timer = setTimeout(
        () => done("Раскладка превысила лимит времени"),
        40000,
      );
      cancelLayout = () => done("Раскладка отменена");
      document.getElementById("cancel").hidden = false;
      document.getElementById("cancel").disabled = false;
      layoutWorker.onmessage = (e) => done(e.data.error, e.data.result);
      layoutWorker.onerror = () => done("Ошибка движка раскладки");
      layoutWorker.postMessage({ xml, options });
    });
  } finally {
    URL.revokeObjectURL(url);
  }
}
window.addEventListener("pagehide", () => layoutWorker?.terminate());
document.getElementById("cancel").onclick = () => cancelLayout?.();
async function load(xml) {
  await ready;
  currentXML = engine.normalize(xml);
  await eventWait("load", () =>
    drawio("load", {
      xml: currentXML,
      autosave: 1,
      modified: "Изменено",
      saveAndExit: 0,
      noExitBtn: 1,
    }),
  );
}
async function png(xml, index, args = {}) {
  const page = engine.pageSource(xml, index);
  await load(page.xml);
  const width = args.width ?? 1600,
    border = args.border ?? 16;
  if (
    !Number.isInteger(width) ||
    width < 320 ||
    width > 2048 ||
    !Number.isInteger(border) ||
    border < 0 ||
    border > 100
  )
    throw Error("Ширина PNG: 320–2048, поля: 0–100");
  const doc = await hook("read");
  const w = Math.max(1, doc.bounds.width + border * 2 + 2),
    h = Math.max(1, doc.bounds.height + border * 2 + 2);
  const scale = Math.min(width / w, 4090 / h, Math.sqrt(8200000 / (w * h)));
  const event = await eventWait("export", () =>
    drawio("export", {
      format: "png",
      scale,
      border,
      transparent: !!args.transparent,
      background: args.transparent ? "none" : "#ffffff",
    }),
  );
  if (
    typeof event.data !== "string" ||
    !event.data.startsWith("data:image/png;base64,")
  )
    throw Error("PNG не создан");
  const base64 = event.data.slice("data:image/png;base64,".length);
  if (base64.length > (4 * 1024 * 1024 * 4) / 3)
    throw Error("PNG превышает 4 МиБ; уменьшите ширину");
  return {
    key: "page-" + index,
    position: index,
    title: page.title,
    notes: "",
    media_type: "image/png",
    data_base64: base64,
  };
}
window.addEventListener("message", async (event) => {
  if (event.source === frame.contentWindow) {
    let data = event.data;
    try {
      if (typeof data === "string") data = JSON.parse(data);
    } catch {
      return;
    }
    if (data?.channel === "secretary-drawio-inner") {
      const request = pending.get(data.id);
      if (request) {
        pending.delete(data.id);
        data.error ? request.reject(Error(data.error)) : request.resolve(data);
      }
      return;
    }
    if (data?.event === "init") {
      readyResolve();
    }
    if (pending.has(data?.event)) {
      const item = pending.get(data.event);
      pending.delete(data.event);
      item.resolve(data);
    }
    if (data?.event === "autosave") {
      currentXML = data.xml;
      notify("changed", { dirty: true });
    }
    if (data?.event === "save") {
      try {
        currentXML = engine.normalize(data.xml);
        savingXML = currentXML;
        notify("save", { data_base64: encode(currentXML), revision });
        status.textContent = "Сохранение…";
      } catch (error) {
        status.textContent = error.message;
      }
    }
    return;
  }
  const m = event.data;
  if (
    event.source !== parent ||
    m?.channel !== "secretary-editor" ||
    m.version !== 1 ||
    typeof m.session !== "string"
  )
    return;
  if (m.type === "load" && !session) {
    session = m.session;
    revision = m.revision;
    if (typeof m.filename === "string" && /^[^\\/:\x00-\x1f<>"|?*]{1,193}\.drawio$/i.test(m.filename)) {
      downloadFilename = m.filename;
    }
    try {
      await load(decode(m.data_base64));
      notify("ready");
      hostedToolbar = m.features?.toolbar === true;
      nav.hidden = hostedToolbar;
      publishToolbar();
    } catch (error) {
      notify("error", { message: error.message });
    }
  }
  if (m.session !== session) return;
  if (m.type === "toolbar-action" && hostedToolbar && toolbarIDs.includes(m.id)) {
    const el = document.getElementById(m.id);
    if (el.disabled || el.hidden) return;
    if (el.tagName === "SELECT") {
      if (![...el.options].some(o => o.value === m.value)) return;
      el.value = m.value;
      el.dispatchEvent(new Event("change"));
    } else el.click();
  }
  if (m.type === "saved") {
    revision = m.revision;
    const dirty = Boolean(m.dirty) || currentXML !== savingXML;
    status.textContent = dirty
      ? "Версия сохранена; новые изменения ещё не сохранены"
      : "";
    drawio("status", { message: status.textContent, modified: dirty });
    notify("changed", { dirty });
  }
  if (m.type === "save-request") {
    try {
      const doc = await hook("read");
      currentXML = engine.normalize(doc.xml);
      savingXML = currentXML;
      notify("save", { data_base64: encode(currentXML), revision });
    } catch (error) {
      notify("error", { message: error.message });
    }
  }
  if (m.type === "error") status.textContent = m.message || "Ошибка сохранения";
});
frame.src =
  "drawio/index.html?embed=1&proto=json&spin=1&offline=1&local=1&sync=manual&noExitBtn=1&noFileMenu=1&saveAndExit=0&libraries=1&ui=kennedy&lang=ru";

async function action(fn) {
  if (busy) return;
  busy = true;
  document.querySelectorAll("nav button").forEach((b) => (b.disabled = true));
  status.textContent = "Обработка…";
  try {
    await fn();
  } catch (error) {
    status.textContent = error.message;
  } finally {
    busy = false;
    document
      .querySelectorAll("nav button")
      .forEach((b) => (b.disabled = false));
  }
}
document.getElementById("layout").onclick = () =>
  action(async () => {
    const doc = await hook("read");
    const result = await autoLayout(doc.xml, {
      page: document.getElementById("pages").value === "all" ? "all" : doc.page,
      layout_options: { algorithm: document.getElementById("algorithm").value },
    });
    await hook("apply", { xml: result.xml });
    currentXML = result.xml;
    status.textContent =
      result.reports.flatMap((r) => r.warnings).join(" ") ||
      "Раскладка применена. Можно отменить через Undo или сохранить.";
    notify("changed", { dirty: true });
  });
document.getElementById("download").onclick = () =>
  action(async () => {
    const doc = await hook("read");
    engine.validate(doc.xml);
    notify("download", {
      filename: downloadFilename,
      media_type: "application/vnd.jgraph.mxfile",
      data_base64: encode(doc.xml),
    });
    status.textContent = "";
  });
document.getElementById("png").onclick = () =>
  action(async () => {
    const doc = await hook("read");
    // Export directly in the current editor; never load a page over an unsaved document.
    engine.validate(doc.xml);
    const w = Math.max(1, doc.bounds.width + 34),
      h = Math.max(1, doc.bounds.height + 34);
    const scale = Math.min(1600 / w, 4090 / h, Math.sqrt(8200000 / (w * h)));
    const event = await eventWait("export", () =>
      drawio("export", { format: "png", currentPage: true, scale, border: 16 }),
    );
    if (!event.data?.startsWith("data:image/png;base64,"))
      throw Error("PNG не создан");
    notify("download", {
      filename: "diagram-page-" + (doc.page + 1) + ".png",
      media_type: "image/png",
      data_base64: event.data.split(",")[1],
    });
    status.textContent = "PNG подготовлен";
  });
window.SecretaryEditor = {
  async execute(operation, args = {}) {
    try {
      const xml = args.data_base64 ? decode(args.data_base64) : args.xml;
      if (operation === "validate")
        return { data_base64: encode(engine.normalize(xml)) };
      if (operation === "inspect") return engine.inspect(xml, args);
      if (["create", "edit", "layout"].includes(operation)) {
        const result =
          operation === "create"
            ? args.xml
              ? args.auto_layout
                ? await autoLayout(args.xml, {
                    layout_options: args.layout_options,
                  })
                : { xml: engine.normalize(args.xml), reports: [] }
              : engine.create(args)
            : operation === "edit"
              ? await engine.editAndLayout(xml, args, autoLayout)
              : await autoLayout(xml, args);
        return { data_base64: encode(result.xml), reports: result.reports };
      }
      if (operation === "export" || operation === "preview") {
        const parsed = engine.validate(xml);
        const pages =
          args.page === "all"
            ? parsed.diagrams.map((_, i) => i)
            : [args.page ?? 0];
        if (operation === "export" && pages.length !== 1)
          throw Error("Экспортируйте каждую страницу в отдельный PNG");
        const outputs = [];
        let total = 0;
        for (const i of pages) {
          const out = await png(xml, i, args);
          total += out.data_base64.length;
          if (total > (16 * 1024 * 1024 * 4) / 3)
            throw Error("Суммарный PNG превышает лимит предпросмотра");
          outputs.push(out);
        }
        return operation === "preview"
          ? { pages: outputs }
          : { data_base64: outputs[0].data_base64, page: pages[0] };
      }
      throw Error("Неизвестная операция редактора");
    } catch (error) {
      return { error: String(error.message).slice(0, 500) };
    }
  },
};
