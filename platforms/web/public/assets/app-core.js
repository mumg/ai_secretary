var tr = globalThis.SecretaryI18n?.t || ((s, ...a) => s.replace(/\{(\d+)\}/g, (m, i) => i < a.length ? String(a[i]) : m));
/* Pure formatting helpers shared by the live UI and its contract tests. */
(() => {
  "use strict";
  const escape = (value) =>
    String(value ?? "").replace(
      /[&<>"']/g,
      (c) =>
        ({
          "&": "&amp;",
          "<": "&lt;",
          ">": "&gt;",
          '"': "&quot;",
          "'": "&#39;",
        })[c],
    );
  function actionIcon(name) {
    const paths = {copy:'<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V4H4v12h4"/>',download:'<path d="M12 3v12m-5-5 5 5 5-5M4 16v5h16v-5"/>',check:'<path d="m5 12 4 4L19 6"/>'};
    return `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false">${paths[name]||paths.copy}</svg>`;
  }
  const fileDownloadPath = String.raw`/api/v1/files/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/download`;
  const fileDownloadPattern = new RegExp(`^${fileDownloadPath}$`, "i");
  const bareFileDownload = new RegExp(
    String.raw`(^|[\s(\[{"'«])(${fileDownloadPath})(?=$|[\s)\]}"'»]|[.,;:!?]+(?=$|[\s)\]}"'»]))`,
    "gi",
  );
  function fileDownloadURL(value) {
    return typeof value === "string" && fileDownloadPattern.test(value);
  }
  function safeURL(value) {
    if (!value || /[\u0000-\u0020\u007f]/.test(value)) return "";
    if (fileDownloadURL(value)) return value;
    try {
      const u = new URL(value);
      return ["https:", "http:", "mailto:"].includes(u.protocol) ? u.href : "";
    } catch {
      return "";
    }
  }
  const md = window.markdownit({ html: false, breaks: true, linkify: false });
  md.linkify.set({ fuzzyLink: true });
  md.validateLink = (value) => !!safeURL(value);
  md.renderer.rules.image = (tokens, idx, options, env) => {
    const src=tokens[idx].attrGet('src'), title=tokens[idx].content || tr('Изображение');
    if (env.chat && fileDownloadURL(src)) return `<span class="chat-inline-image"><a class="image-save-icon" href="${escape(src)}" download title="${escape(tr('Сохранить изображение'))}" aria-label="${escape(tr('Сохранить изображение'))}">${actionIcon("download")}</a><img src="${escape(src)}" alt="${escape(title)}" loading="lazy"></span>`;
    return escape(title);
  };
  const linkOpen =
    md.renderer.rules.link_open ||
    ((tokens, idx, options, env, self) =>
      self.renderToken(tokens, idx, options));
  md.renderer.rules.link_open = (tokens, idx, options, env, self) => {
    if (fileDownloadURL(tokens[idx].attrGet("href"))) {
      tokens[idx].attrSet("download", "");
      tokens[idx].attrSet("data-generated-file", tokens[idx].attrGet("href").split("/")[4]);
      return linkOpen(tokens, idx, options, env, self);
    }
    tokens[idx].attrSet("target", "_blank");
    tokens[idx].attrSet("rel", "noopener noreferrer");
    return linkOpen(tokens, idx, options, env, self);
  };
  function markdown(value) {
    return md.render(String(value || ""));
  }
  function chatDownloadLinks(children) {
    let insideLink = false;
    return children.flatMap(child => {
      if (child.type === "link_open") insideLink = true;
      if (child.type === "link_close") insideLink = false;
      if (insideLink || (child.type !== "text" &&
          !(child.type === "code_inline" && fileDownloadURL(child.content)))) return [child];
      const result = [];
      const addText = content => {
        if (!content) return;
        const text = new child.constructor("text", "", 0);
        text.content = content;
        result.push(text);
      };
      let end = 0;
      for (const match of child.content.matchAll(bareFileDownload)) {
        const [, prefix, url] = match;
        const start = match.index + prefix.length;
        addText(child.content.slice(end, start));
        const link = new child.constructor("link_open", "a", 1);
        link.attrSet("href", url);
        result.push(link);
        addText(url);
        result.push(new child.constructor("link_close", "a", -1));
        end = start + url.length;
      }
      if (!end) return [child];
      addText(child.content.slice(end));
      return result;
    });
  }
  document.addEventListener('click', async event => {
    const button=event.target.closest?.('[data-chat-copy]');
    if (!button) return;
    try {await navigator.clipboard.writeText(button.closest('pre').querySelector('code').textContent);button.innerHTML=actionIcon('check');button.title=tr('Код скопирован');button.setAttribute('aria-label',button.title);}
    catch {button.title=tr('Не удалось скопировать. Выделите текст вручную.');button.setAttribute('aria-label',button.title);}
  });
  function chatMarkdown(value) {
    const env = {chat:true}, tokens = md.parse(String(value || ""), env);
    for (const token of tokens) {
      if (token.type !== "inline" || !token.children) continue;
      token.children = chatDownloadLinks(token.children);
      const index = token.children.findIndex(child => child.type === "link_open" && fileDownloadURL(child.attrGet("href")));
      if (index < 1) continue;
      const prefix = token.children.slice(0, index);
      if (!prefix.every(child => ["text", "strong_open", "strong_close", "em_open", "em_close"].includes(child.type))) continue;
      if (/^(?:Ссылка\s+для\s+скачивания|Download\s+link)\s*:\s*$/iu.test(prefix.map(child => child.content).join(""))) token.children.splice(0, index);
    }
    const host=document.createElement('div');
    host.innerHTML=md.renderer.render(tokens, md.options, env);
    for (const pre of host.querySelectorAll('pre')) {
      const button=document.createElement('button');button.type='button';button.className='copy-code';button.dataset.chatCopy='';button.innerHTML=actionIcon('copy');button.title=tr('Копировать');button.setAttribute('aria-label',button.title);pre.prepend(button);
    }
    return host.innerHTML;
  }
  // Link existing read-only text without interpreting it as HTML or nesting
  // anchors. The Markdown parser already provides URL/punctuation matching.
  function linkifyText(container) {
    const walk = document.createTreeWalker(container, NodeFilter.SHOW_TEXT);
    const nodes = [];
    while (walk.nextNode()) {
      const node = walk.currentNode;
      if (node.parentElement && !node.parentElement.closest("a,button,form,input,textarea,select,script,style,[contenteditable]")) nodes.push(node);
    }
    for (const node of nodes) {
      const text = node.textContent;
      // Bound matcher input without losing URLs near the end of long fields.
      const matches = [];
      for (const token of text.matchAll(/\S+/g)) {
        if (token[0].length > 10000 || !/[.:@]/.test(token[0])) continue;
        for (const match of md.linkify.match(token[0]) || []) {
          matches.push({ ...match, index: match.index + token.index, lastIndex: match.lastIndex + token.index });
        }
      }
      if (!matches.length) continue;
      const fragment = document.createDocumentFragment();
      let at = 0;
      for (const match of matches) {
        const url = safeURL(match.url);
        if (!url) continue;
        fragment.append(text.slice(at, match.index));
        const a = document.createElement("a");
        a.href = url;
        a.textContent = text.slice(match.index, match.lastIndex);
        a.target = "_blank";
        a.rel = "noopener noreferrer";
        fragment.append(a);
        at = match.lastIndex;
      }
      if (at) {
        fragment.append(text.slice(at));
        node.replaceWith(fragment);
      }
    }
  }
  function plainText(value) {
    const node = document.createElement("div");
    node.innerHTML = markdown(String(value || "").slice(0, 2000));
    return node.textContent.replace(/\s+/g, " ").trim();
  }
  function healthClass(value, overall = false) {
    if (value === "ERROR") return "error";
    if (["DEGRADED", "STALE", "UNKNOWN"].includes(value)) return "warning";
    return value === "BUSY" && !overall ? "busy" : "ok";
  }
  function zonedISO(value, timeZone) {
    if (!value) return null;
    if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(value))
      throw new Error(tr("Укажите дату и время."));
    const [y, mo, d, h, mi] = value.split(/\D/).map(Number);
    const target = Date.UTC(y, mo - 1, d, h, mi);
    const parts = (date) =>
      Object.fromEntries(
        new Intl.DateTimeFormat("en-CA", {
          timeZone,
          year: "numeric",
          month: "2-digit",
          day: "2-digit",
          hour: "2-digit",
          minute: "2-digit",
          hourCycle: "h23",
        })
          .formatToParts(date)
          .map((p) => [p.type, p.value]),
      );
    let guess = target;
    for (let i = 0; i < 4; i++) {
      const p = parts(new Date(guess));
      const delta =
        target - Date.UTC(+p.year, +p.month - 1, +p.day, +p.hour, +p.minute);
      if (!delta) return new Date(guess).toISOString();
      guess += delta;
    }
    throw new Error(
      tr("Это время отсутствует в выбранном часовом поясе. Укажите другое время."),
    );
  }
  window.SecretaryCore = {
    escape,
    actionIcon,
    safeURL,
    markdown,
    chatMarkdown,
    plainText,
    linkifyText,
    healthClass,
    zonedISO,
  };
})();
