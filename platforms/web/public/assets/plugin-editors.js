(function (root) {
  "use strict";
  const tr = (s) => root.SecretaryI18n?.t(s) || s;
  const api = async (path, body) => {
    const r = await fetch("/api/v1" + path, {
      ...(body
        ? {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify(body),
          }
        : {}),
      credentials: "same-origin",
      cache: "no-store",
    });
    const value = await r.json();
    if (!r.ok) {
      const e = Error(value.detail || "Editor request failed");
      e.status = r.status;
      throw e;
    }
    return value;
  };
  const idPattern = /^[a-f0-9-]{36}$/i;
  const formats = fetch("/api/v1/files/formats")
    .then((r) => (r.ok ? r.json() : {}))
    .then((data) => Object.keys(data.extensions || {}))
    .catch(() => []);
  root.SecretaryPluginEditors = { formats, open };
  let active = null;
  async function open(id) {
    if (!idPattern.test(id) || active) return;
    const dialog = document.createElement("dialog");
    dialog.className = "plugin-editor-dialog";
    active = dialog;
    dialog.innerHTML =
      '<header><button type="button" data-close class="plugin-editor-icon"></button><button type="button" data-save class="plugin-editor-icon"></button><span data-toolbar></span><button data-copy hidden></button><button data-reload hidden></button><span role="status" data-status></span><span role="status" data-plugin-status></span></header><iframe sandbox="allow-scripts" title="Editor"></iframe>';
    dialog.setAttribute("aria-label", tr("Редактор"));
    const status = dialog.querySelector("[data-status]"),
      frame = dialog.querySelector("iframe");
    const save = dialog.querySelector("[data-save]"),
      copy = dialog.querySelector("[data-copy]"),
      reload = dialog.querySelector("[data-reload]");
    const iconButton = (button, label, paths) => {
      button.title = tr(label);
      button.setAttribute("aria-label", tr(label));
      button.innerHTML = `<svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false">${paths}</svg>`;
    };
    iconButton(save, "Сохранить", '<path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h12l4 4v12a2 2 0 0 1-2 2Z"/><path d="M7 3v6h10V3M7 21v-8h10v8"/>');
    iconButton(dialog.querySelector("[data-close]"), "Назад", '<path d="m12 5-7 7 7 7M5 12h15"/>');
    copy.textContent = tr("Сохранить копию");
    reload.textContent = tr("Загрузить актуальную версию");
    let context,
      token,
      dirty = false,
      changeSerial = 0,
      saving = false,
      closeAfterSave = false,
      draft = null,
      loaded = false;
    const send = (type, body = {}) =>
      frame.contentWindow?.postMessage(
        {
          channel: "secretary-editor",
          version: 1,
          session: token,
          type,
          ...body,
        },
        "*",
      );
    const beforeUnload = (e) => {
      if (dirty) {
        e.preventDefault();
        e.returnValue = "";
      }
    };
    const toolbar = dialog.querySelector("[data-toolbar]");
    let toolbarShape = "";
    function updateToolbar(message) {
      if (!Array.isArray(message.controls) || message.controls.length > 12) return;
      const controls = message.controls;
      const ids = new Set();
      for (const c of controls) {
        if (!c || typeof c.id !== "string" || !/^[a-zA-Z0-9_-]{1,64}$/.test(c.id) || ids.has(c.id) ||
            !["button", "select"].includes(c.type) || typeof c.label !== "string" || c.label.length > 200) return;
        ids.add(c.id);
        if (c.type === "select" && (!Array.isArray(c.options) || c.options.length > 20 ||
            c.options.some(o => !o || typeof o.value !== "string" || o.value.length > 100 || typeof o.label !== "string" || o.label.length > 200))) return;
        if (c.type === "select" && (typeof c.value !== "string" || !c.options.some(o => o.value === c.value))) return;
        if (c.paths !== undefined && (!Array.isArray(c.paths) || c.paths.length > 8 ||
            c.paths.some(p => typeof p !== "string" || p.length > 1000))) return;
      }
      const shape = JSON.stringify(controls.map(c => ({id:c.id, type:c.type, label:c.label,
        options:c.type === "select" ? c.options.map(o => ({value:o.value,label:o.label})) : undefined, paths:c.paths})));
      if (shape !== toolbarShape) {
        toolbarShape = shape;
        toolbar.replaceChildren();
        for (const c of controls) {
          const el = document.createElement(c.type);
          el.dataset.control = c.id;
          el.title = c.label;
          el.setAttribute("aria-label", c.label);
          if (c.type === "select") {
            for (const option of c.options) el.add(new Option(option.label, option.value));
            el.onchange = () => send("toolbar-action", { id: c.id, value: el.value });
          } else {
            el.type = "button";
            if (c.paths?.length) {
              el.className = "plugin-editor-icon";
              const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
              for (const [key, value] of Object.entries({width:"22",height:"22",viewBox:"0 0 24 24",fill:"none",stroke:"currentColor","stroke-width":"1.8","stroke-linecap":"round","stroke-linejoin":"round","aria-hidden":"true",focusable:"false"})) svg.setAttribute(key, value);
              for (const d of c.paths) {
                const path = document.createElementNS(svg.namespaceURI, "path");
                path.setAttribute("d", d);
                svg.append(path);
              }
              el.append(svg);
            } else el.textContent = c.label;
            el.onclick = () => send("toolbar-action", { id: c.id });
          }
          toolbar.append(el);
        }
      }
      controls.forEach((c, i) => {
        const el = toolbar.children[i];
        el.disabled = !loaded || c.disabled === true;
        el.hidden = c.hidden === true;
        if (c.type === "select") el.value = c.value;
      });
      dialog.querySelector("[data-plugin-status]").textContent = typeof message.status === "string" ? message.status.slice(0, 1000) : "";
    }
    async function load() {
      loaded = false;
      toolbar.replaceChildren();
      toolbarShape = "";
      dialog.querySelector("[data-plugin-status]").textContent = "";
      save.disabled = true;
      context = await api("/files/" + id + "/editor");
      id = context.file.id;
      token = crypto.randomUUID();
      dirty = false;
      draft = null;
      frame.src = context.entry_url;
      copy.hidden = reload.hidden = true;
      status.textContent = tr("Загрузка редактора…");
    }
    frame.onload = () => {
      if (context)
        send("load", {
          data_base64: context.data_base64,
          revision: context.revision,
          filename: context.file.filename,
          features: { toolbar: true },
        });
    };
    async function persist(data, saveCopy = false) {
      if (saving) return;
      saving = true;
      const savedSerial = changeSerial;
      save.disabled = true;
      draft = data;
      status.textContent = tr("Сохранение…");
      try {
        const file = await api("/files/" + id + "/editor", {
          revision: context.revision,
          package_digest: context.package_digest,
          data_base64: data,
          save_copy: saveCopy,
        });
        id = file.id;
        context.file = file;
        context.revision = file.editor.revision;
        context.data_base64 = data;
        dirty = changeSerial !== savedSerial;
        copy.hidden = reload.hidden = true;
        send("saved", { revision: context.revision, dirty });
        status.textContent = tr("Обновление предпросмотра…");
        root.dispatchEvent(
          new CustomEvent("secretary-editor-saved", { detail: { file } }),
        );
        try {
          await api("/files/" + id + "/editor-preview", {});
          status.textContent = dirty
            ? tr("Есть несохранённые изменения.")
            : "";
          root.dispatchEvent(
            new CustomEvent("secretary-editor-preview", { detail: { file } }),
          );
        } catch (error) {
          status.textContent =
            tr("Исходник сохранён, предпросмотр не обновлён: ") + error.message;
          root.dispatchEvent(
            new CustomEvent("secretary-editor-preview", {
              detail: { file, error: error.message },
            }),
          );
        }
        if (closeAfterSave && !dirty) dialog.close();
        else if (closeAfterSave) {
          closeAfterSave = false;
          requestClose();
        }
      } catch (error) {
        status.textContent = error.message;
        send("error", { message: error.message });
        if (error.status === 409) {
          copy.hidden = false;
          reload.hidden = false;
        }
        closeAfterSave = false;
      } finally {
        saving = false;
        save.disabled = false;
      }
    }
    const listener = (event) => {
      const m = event.data;
      if (
        event.source !== frame.contentWindow ||
        event.origin !== "null" ||
        m?.channel !== "secretary-editor" ||
        m.version !== 1 ||
        m.session !== token
      )
        return;
      if (m.type === "ready") {
        loaded = true;
        save.disabled = false;
        status.textContent = "";
      }
      if (m.type === "toolbar") updateToolbar(m);
      if (m.type === "changed" && typeof m.dirty === "boolean") {
        dirty = m.dirty;
        if (dirty) changeSerial++;
      }
      if (m.type === "error")
        status.textContent = String(m.message || "Editor error").slice(0, 1000);
      if (
        m.type === "save" &&
        m.revision === context.revision &&
        typeof m.data_base64 === "string" &&
        m.data_base64.length <= 3 * 1024 * 1024
      )
        void persist(m.data_base64);
      if (
        m.type === "download" &&
        typeof m.filename === "string" &&
        /^[^\\/:\x00-\x1f<>"|?*]{1,200}$/.test(m.filename) &&
        typeof m.data_base64 === "string" &&
        m.data_base64.length <= 6 * 1024 * 1024
      ) {
        try {
          const bytes = Uint8Array.from(atob(m.data_base64), (c) =>
            c.charCodeAt(0),
          );
          const url = URL.createObjectURL(
            new Blob([bytes], { type: "application/octet-stream" }),
          );
          const a = document.createElement("a");
          a.href = url;
          a.download = m.filename;
          a.click();
          setTimeout(() => URL.revokeObjectURL(url), 1000);
        } catch {
          status.textContent = tr("Некорректный файл экспорта");
        }
      }
    };
    function requestClose() {
      if (saving) return;
      if (!dirty) {
        dialog.close();
        return;
      }
      if (dialog.querySelector("[data-unsaved]")) return;
      const box = document.createElement("div");
      box.dataset.unsaved = "";
      box.className = "plugin-editor-unsaved";
      box.setAttribute("role", "alertdialog");
      const text = document.createElement("p");
      text.textContent = tr("Есть несохранённые изменения.");
      box.append(text);
      for (const [label, action] of [
        [
          tr("Сохранить"),
          () => {
            closeAfterSave = true;
            send("save-request");
          },
        ],
        [tr("Не сохранять"), () => dialog.close()],
        [tr("Продолжить редактирование"), () => {}],
      ]) {
        const b = document.createElement("button");
        b.textContent = label;
        b.onclick = () => {
          box.remove();
          action();
        };
        box.append(b);
      }
      dialog.append(box);
      box.querySelector("button").focus();
    }
    save.onclick = () => {
      if (loaded && !saving) send("save-request");
    };
    copy.onclick = () => draft && persist(draft, true);
    reload.onclick = () => {
      if (
        confirm(
          tr("Отбросить несохранённые правки и загрузить актуальную версию?"),
        )
      )
        load().catch((e) => (status.textContent = e.message));
    };
    dialog.querySelector("[data-close]").onclick = requestClose;
    dialog.addEventListener("cancel", (e) => {
      e.preventDefault();
      requestClose();
    });
    dialog.addEventListener("close", () => {
      root.removeEventListener("message", listener);
      root.removeEventListener("beforeunload", beforeUnload);
      frame.onload = null;
      frame.src = "about:blank";
      dialog.remove();
      active = null;
    });
    root.addEventListener("message", listener);
    root.addEventListener("beforeunload", beforeUnload);
    document.body.append(dialog);
    dialog.showModal();
    try {
      await load();
    } catch (error) {
      status.textContent = error.message;
    }
  }
  const cache = new Map(),
    artifacts = new Set();
  const previewRequests = new WeakMap();
  async function preview(box, id, generate = false) {
    const serial = (previewRequests.get(box) || 0) + 1;
    previewRequests.set(box, serial);
    try {
      const value = await api(
        "/files/" + id + "/editor-preview",
        generate ? {} : undefined,
      );
      if (!box.isConnected || previewRequests.get(box) !== serial) return;
      box.replaceChildren();
      if (!value.pages?.length) {
        const b = document.createElement("button");
        b.textContent = tr("Показать предпросмотр");
        b.onclick = () => {
          b.disabled = true;
          preview(box, value.file_id, true);
        };
        box.append(b);
        return;
      }
      const select = document.createElement("select"),
        img = document.createElement("img"),
        download = document.createElement("a");
      for (const [i, page] of value.pages.entries()) {
        const o = document.createElement("option");
        o.value = i;
        o.textContent = page.title || String(i + 1);
        select.append(o);
      }
      const show = () => {
        const p = value.pages[Number(select.value)];
        img.src = p.download_url;
        img.alt = p.title;
        download.href = p.download_url;
        download.download = p.filename;
      };
      select.onchange = show;
      download.textContent = tr("Скачать PNG");
      if (value.pages.length > 1) box.append(select);
      box.append(img, download);
      show();
    } catch (error) {
      if (!box.isConnected || previewRequests.get(box) !== serial) return;
      box.textContent = tr("Предпросмотр не обновлён: ") + error.message;
    }
  }
  function decorate() {
    // A queued observer callback can outlive the document during window close.
    if (!root.document?.body) return;
    for (const link of document.querySelectorAll('a[href*="/api/v1/files/"]')) {
      if (link.closest('.chat-preview')) continue;
      const match = link
        .getAttribute("href")
        ?.match(/^\/api\/v1\/files\/([a-f0-9-]{36})\/download$/i);
      if (!match || link.dataset.editorChecked) continue;
      link.dataset.editorChecked = "1";
      const id = match[1];
      if (!cache.has(id))
        cache.set(
          id,
          api("/files/" + id).catch(() => null),
        );
      cache.get(id).then((file) => {
        if (!file?.editor || !link.isConnected) return;
        link.removeAttribute("data-generated-file");
        const button = document.createElement("button");
        button.type = "button";
        button.textContent = tr("Редактировать");
        button.onclick = () => open(id);
        link.after(button);
        const box = document.createElement("span");
        box.className = "plugin-editor-preview";
        button.after(box);
        artifacts.add({ box, id, link, documentId: file.editor.document_id });
        preview(box, id);
      });
    }
  }
  let scheduled = false;
  const observer = new MutationObserver(() => {
    if (!scheduled) {
      scheduled = true;
      queueMicrotask(() => {
        scheduled = false;
        decorate();
      });
    }
  });
  observer.observe(document.body, { childList: true, subtree: true });
  decorate();
  root.addEventListener("secretary-editor-saved", (event) => {
    for (const item of artifacts) {
      if (!item.box.isConnected) artifacts.delete(item);
      else if (item.documentId === event.detail.file.editor.document_id) {
        previewRequests.set(item.box, (previewRequests.get(item.box) || 0) + 1);
        item.link.href = event.detail.file.download_url;
        item.id = event.detail.file.id;
        item.box.textContent = tr(
          "Исходник изменён, предпросмотр обновляется…",
        );
      }
    }
  });
  root.addEventListener("secretary-editor-preview", (event) => {
    for (const item of artifacts)
      if (
        item.box.isConnected &&
        item.documentId === event.detail.file.editor.document_id
      )
        preview(item.box, item.id);
  });
})(globalThis);
