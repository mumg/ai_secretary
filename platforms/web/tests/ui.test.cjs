const { test } = require("node:test"),
  assert = require("node:assert/strict"),
  fs = require("node:fs"),
  path = require("node:path");
const { JSDOM } = require("jsdom"),
  { createAPI } = require("./fixtures.cjs");
const root = path.resolve(__dirname, "../public");
const wait = () => new Promise((resolve) => setTimeout(resolve, 15));
async function settle() {
  for (let i = 0; i < 4; i++) await wait();
}
function setup(t, api = createAPI(), hash = "", language = "ru", options = {}) {
  const dom = new JSDOM(fs.readFileSync(path.join(root, "app.html"), "utf8"), {
    url: `http://localhost/app/${hash}`,
    runScripts: "outside-only",
    pretendToBeVisual: true,
  });
  const w = dom.window;
  w.localStorage.setItem("secretary.language", language);
  w.fetch = api.handle;
  w.AbortController = AbortController;
  w.structuredClone = structuredClone;
  if (options.desktopFiles) w.SecretaryDesktopFiles = options.desktopFiles;
  if(options.desktopNotifications){w.SecretaryDesktopNotifications={native:true};w.document.hasFocus=()=>false;}
  w.setInterval = () => 0;
  const statusTimers = new Map();
  const setTimeout = w.setTimeout.bind(w), clearTimeout = w.clearTimeout.bind(w);
  w.setTimeout = (callback, delay, ...args) => {
    if (delay !== 15000) return setTimeout(callback, delay, ...args);
    const id = Symbol("status timeout");
    statusTimers.set(id, () => { statusTimers.delete(id); callback(...args); });
    return id;
  };
  w.clearTimeout = (id) => { if (!statusTimers.delete(id)) clearTimeout(id); };
  // jsdom implements animation frames using intervals, which this fixture
  // disables to suppress background polling. Visibility tests need real frames.
  if(options.animationFrames){w.requestAnimationFrame=fn=>w.setTimeout(fn,0);w.cancelAnimationFrame=id=>w.clearTimeout(id);}
  const sockets = [];
  const chatStreams = [];
  if (options.chatStreams) w.EventSource = class {
    constructor(url) { this.url = String(url); this.closed = false; chatStreams.push(this); }
    message(value) { this.onmessage?.({ data: JSON.stringify(value) }); }
    close() { this.closed = true; }
  };
  w.WebSocket = class {
    constructor(url) {
      this.url = String(url);
      this.readyState = 0;
      sockets.push(this);
      queueMicrotask(() => {
        this.open();
        if (options.autoStatus !== false) this.message({ type: "status", data: api.data.system });
      });
    }
    open() {
      this.readyState = 1;
      this.onopen?.();
    }
    message(data) {
      this.onmessage?.({ data: JSON.stringify(data) });
    }
    send(value) {
      this.sent = value;
    }
    close() {
      this.readyState = 3;
      this.onclose?.();
    }
  };
  w.HTMLElement.prototype.scrollIntoView = () => {};
  w.HTMLDialogElement.prototype.showModal = function () {
    this.open = true;
  };
  w.HTMLDialogElement.prototype.close = function () {
    this.open = false;
  };
  for (const file of [
    "translations.js",
    "i18n.js",
    "markdown-it.min.js",
    "app-core.js",
    "realtime.js",
    "object-chat.js",
    "chat-files.js",
    "chat-skills.js",
    "chat-unread.js",
    "app.js",
  ])
    w.eval(fs.readFileSync(path.join(root, "assets", file), "utf8"));
  t.after(() => dom.window.close());
  return { w, d: w.document, api, sockets, chatStreams, statusTimers };
}
function click(d, selector) {
  assert.ok(d.querySelector(selector), selector);
  d.querySelector(selector).click();
}
test("Important tab shows mixed records and opens the original email", async (t) => {
  const api = createAPI();
  api.data.importantEnabled = true;
  const original = api.handle;
  const requests = [];
  api.handle = async (address, options) => {
    const url = new URL(address, "http://localhost");
    if (url.pathname !== "/api/v1/important") return original(address, options);
    requests.push(url.searchParams);
    return { ok: true, status: 200, json: async () => ({ items: [
      {kind: "task", id: "task1", title: "Учебная задача", occurred_at: "2026-03-02T10:00:00Z", preview: "Проверить результат"},
      {kind: "event", id: "event1", title: "Учебное письмо", occurred_at: "2026-03-02T09:00:00Z", preview: "Проверка готовности"},
    ], has_more: false }) };
  };
  const { d, w } = setup(t, api);
  await settle();
  click(d, '[data-tab="important"]');
  await settle();
  assert.equal(d.querySelector("#page-title").textContent, "Важное");
  assert.match(d.querySelector("#list").textContent, /Учебная задача.*Учебное письмо/);
  assert.ok(requests.length);
  click(d, '[data-open-kind="event"][data-open-id="event1"]');
  await settle();
  assert.match(w.location.hash, /tab=important.*kind=event.*id=event1/);
  assert.ok(api.calls.some((call) => call.path === "/events/event1"));
  assert.match(d.querySelector("#detail").textContent, /Исходное сообщение/);
});
test("Important tab follows the flag and redirects an unavailable link", async (t) => {
  const api = createAPI();
  const original = api.handle;
  let importantLoads = 0;
  api.handle = async (url, options) => {
    if (url.startsWith("/api/v1/important?")) {
      importantLoads++;
      return {ok: true, status: 200, json: async () => ({items: [], has_more: false})};
    }
    return original(url, options);
  };
  const { d, w, sockets } = setup(t, api, "#tab=important&q=old&kind=event&id=event1");
  const tab = d.querySelector('[data-tab="important"]');
  await settle();
  assert.equal(tab.hidden, true);
  assert.match(w.location.hash, /^#tab=tasks(?:&|$)/);
  assert.equal(importantLoads, 0);
  async function settleFlag() {
    await new Promise((resolve) => setTimeout(resolve, 300));
    await settle();
  }
  api.data.importantEnabled = true;
  w.dispatchEvent(new w.StorageEvent("storage", {key: "secretary.important.changed", newValue: "1"}));
  await settleFlag();
  assert.equal(tab.hidden, false);
  tab.click();
  await settle();
  assert.match(w.location.hash, /^#tab=important(?:&|$)/);
  assert.equal(importantLoads, 1);
  api.data.importantEnabled = false;
  sockets.at(-1).message({type: "changed", topics: ["all"]});
  await settleFlag();
  assert.equal(tab.hidden, true);
  assert.match(w.location.hash, /^#tab=tasks(?:&|$)/);
  assert.equal(importantLoads, 1);
});
test("initial plan, task action, same reading pane and API-confirmed completion", async (t) => {
  const { d, api } = setup(t);
  await settle();
  assert.equal(d.querySelector(".view-menu, #refresh"), null);
  click(d, '[data-open-id="task1"]');
  await settle();
  assert.match(d.querySelector("#detail").textContent, /Основание назначения/);
  assert.match(d.querySelector("#detail").textContent, /anna@example\.test/);
  assert.equal(d.querySelector(".list-pane").hidden, false);
  click(d, '[data-action="complete"]');
  await settle();
  assert.equal(api.data.tasks[0].status, "COMPLETED");
  assert.match(d.querySelector("#detail").textContent, /Завершена/);
  assert.ok(!d.querySelector('#list [data-open-id="task1"]'));
});
test("task source renders linked document conclusions as safe Markdown", async (t) => {
  const api = createAPI();
  api.data.source.context_summary = "**Каталог проверен**";
  api.data.source.external_context = [{
    title: "Вымышленный каталог", relation: "references", state: "READY",
    content: "Описание каталога", url: "https://wiki.example.test/pages/42", version: "2",
    analysis: "**Первичный вывод**\n\n- Сверить поля каталога\n- Уточнить формат ответа\n\n<script>alert(1)</script>\n\n![tracker](https://example.test/pixel)",
  }];
  const { d } = setup(t, api);
  await settle();
  click(d, '[data-open-id="task1"]');
  await settle();
  // Linked conclusions render in the source message view; the task itself
  // lists compact source cards.
  click(d, 'button[data-open-id="event1"]');
  await settle();
  const detail = d.querySelector("#detail");
  assert.equal(detail.querySelectorAll(".source .markdown strong").length, 2);
  assert.match(detail.querySelector(".source .markdown li").textContent, /Сверить поля каталога/);
  assert.equal(detail.querySelector(".source script, .source img"), null);
  assert.doesNotMatch(detail.textContent, /\*\*Первичный вывод\*\*/);
});

test("plugin task card offers repeat analysis and shows no new changes", async (t) => {
  const api = createAPI();
  api.data.source.analysis_action_available = true;
  api.data.source.manual_analysis_result = "no_changes";
  const { d } = setup(t, api);
  await settle();
  click(d, '[data-open-id="task1"]');
  await settle();
  assert.ok(d.querySelector('#detail [data-action="repeat-source-analysis"]'));
  assert.match(d.querySelector('#detail').textContent, /Новых изменений нет/);
});
test("new task is highlighted; double click acknowledges without opening details", async (t) => {
  const api = createAPI();
  api.data.tasks[0].viewed_at = null;
  const { d, w } = setup(t, api);
  await settle();
  const item = d.querySelector('#list [data-open-id="task1"]');
  assert.ok(item.classList.contains("is-new"));
  item.dispatchEvent(new w.MouseEvent("click", { bubbles: true, detail: 1 }));
  item.dispatchEvent(new w.MouseEvent("click", { bubbles: true, detail: 2 }));
  item.dispatchEvent(new w.MouseEvent("dblclick", { bubbles: true, detail: 2 }));
  await settle();
  assert.ok(api.calls.some((call) => call.path === "/tasks/task1/viewed" && call.method === "PUT"));
  assert.equal(d.querySelector("#detail [data-action=complete]"), null);
  assert.equal(d.querySelector('#list [data-open-id="task1"]').classList.contains("is-new"), false);
});
test("opening a new task also synchronizes its viewed state", async (t) => {
  const api = createAPI();
  api.data.tasks[0].viewed_at = null;
  const { d } = setup(t, api);
  await settle();
  click(d, '#list [data-open-id="task1"]');
  await settle();
  assert.ok(d.querySelector("#detail [data-action=complete]"));
  assert.ok(api.calls.some((call) => call.path === "/tasks/task1/viewed" && call.method === "PUT"));
  assert.equal(d.querySelector('#list [data-open-id="task1"]').classList.contains("is-new"), false);
});
test("completed task moves from active list into archive", async (t) => {
  const { d, api } = setup(t);
  await settle();
  assert.equal(d.querySelector('#archive-tabs').hidden, false);
  assert.equal(d.querySelector('#active-toggle').textContent, 'План на сегодня');
  assert.equal(d.querySelector('#active-toggle').getAttribute('aria-pressed'), 'true');
  click(d, '[data-open-id="task1"]');
  await settle();
  click(d, '[data-action="complete"]');
  await settle();
  assert.ok(!d.querySelector('#list [data-open-id="task1"]'));
  click(d, '#archive-toggle');
  await settle();
  assert.ok(d.querySelector('#list [data-open-id="task1"]'));
  assert.ok(api.calls.some((call) => call.path === "/tasks" && call.query.includes("archive=true")));
  assert.equal(d.querySelector('#archive-toggle').getAttribute('aria-pressed'), 'true');
  click(d, '#active-toggle');
  await settle();
  assert.equal(d.querySelector('#active-toggle').getAttribute('aria-pressed'), 'true');
  assert.ok(!d.querySelector('#list [data-open-id="task1"]'));
});
test("confirmed task can be rejected and disappears from active plan", async (t) => {
  const { d, api } = setup(t);
  await settle();
  click(d, '[data-open-id="task1"]');
  await settle();
  assert.equal(d.querySelector('[data-action="reject"]').getAttribute("aria-label"), "Отказаться от задачи");
  click(d, '[data-action="reject"]');
  await settle();
  assert.equal(api.data.tasks[0].status, "CANCELLED");
  assert.ok(api.calls.some((c) => c.method === "POST" && c.path === "/tasks/task1/reject"));
  assert.ok(!d.querySelector('#list [data-open-id="task1"]'));
  assert.ok(!d.querySelector('[data-action="reject"]'));
});
test("failed rejection leaves task active and shows an error", async (t) => {
  const api = createAPI(), original = api.handle;
  api.handle = async (url, options) => url.endsWith("/reject")
    ? { ok: false, status: 503, json: async () => ({ detail: "Попробуйте позже" }) }
    : original(url, options);
  const { d } = setup(t, api);
  await settle();
  click(d, '[data-open-id="task1"]');
  await settle();
  click(d, '[data-action="reject"]');
  await settle();
  assert.equal(api.data.tasks[0].status, "NEW");
  assert.ok(d.querySelector('#list [data-open-id="task1"]'));
  assert.match(d.querySelector("#toast").textContent, /Попробуйте позже/);
});
test("future meeting GET never requests generation; explicit button queues it", async (t) => {
  const { d, api } = setup(t);
  await settle();
  click(d, '[data-tab="meetings"]');
  await settle();
  click(d, '[data-open-id="future"]');
  await settle();
  assert.equal(api.calls.filter((x) => x.method === "POST").length, 0);
  assert.match(d.querySelector("#detail").textContent, /Создать контекст/);
  click(d, '[data-action="context"]');
  await settle();
  assert.equal(
    api.calls.filter((x) => x.path === "/meetings/future/context/refresh")
      .length,
    1,
  );
  assert.equal(d.querySelector(".list-pane").hidden, false);
});
test("calendar meeting opens its linked result", async (t) => {
  const api = createAPI();
  const legacyAddress = "/O=EXAMPLE/OU=EXCHANGE ADMINISTRATIVE GROUP (FYDIBOHF23SPDLT)/CN=RECIPIENTS/CN=SAMPLE12345";
  api.data.meetings[0].attendees.push({name: "Тестовый участник", address: legacyAddress});
  const { d } = setup(t, api);
  await settle();
  click(d, '[data-tab="meetings"]');
  await settle();
  click(d, '[data-open-id="meeting1"]');
  await settle();
  assert.doesNotMatch(d.querySelector("#detail").textContent, /SAMPLE12345|Тестовый участник/);
  assert.ok(d.querySelector('#detail [data-open-kind="result"][data-open-id="result1"]'));
});
test("participant can send a linked meeting summary without an unsent warning", async (t) => {
  const api = createAPI();
  Object.assign(api.data.contexts.meeting1, {
    meeting_result_has_summary: true,
    meeting_result_send_status: "NOT_SENT",
    needs_summary_send: false,
  });
  const {d} = setup(t, api);
  await settle();
  click(d, '[data-tab="meetings"]');
  await settle();
  click(d, '[data-open-id="meeting1"]');
  await settle();
  assert.doesNotMatch(d.querySelector("#detail").textContent, /Резюме не отправлено/);
  click(d, '[data-workflow-action="send_summary"]');
  await settle();
  assert.equal(api.data.results[0].send_status, "PENDING");
  assert.ok(api.calls.some((c) => c.path === "/workflow-actions/builtin.result_mail/send_summary" && c.method === "POST" && c.body.object_id === "result1"));
});
test("meeting result can be edited and queued for sending", async (t) => {
  const api = createAPI();
  Object.assign(api.data.results[0], { is_organizer: true, needs_summary_send: true, send_status: "NOT_SENT", last_edited_at: null, sent_at: null });
  const { d, w, sockets } = setup(t, api);
  await settle();
  click(d, '[data-tab="results"]');
  await settle();
  assert.ok(d.querySelector('#list .needs-summary-send[data-open-id="result1"]'));
  click(d, '[data-open-id="result1"]');
  await settle();
  const resultTitle = d.querySelector("#detail h2");
  const topActions = resultTitle.nextElementSibling;
  assert.equal(topActions.className, "actions");
  assert.ok(topActions.querySelector('[data-action="edit-result"]'));
  assert.ok(topActions.querySelector('[data-workflow-action="send_summary"]'));
  assert.equal(topActions.querySelector('[data-open-kind="event"]'), null);
  assert.ok(d.querySelector('#detail [data-open-kind="event"][data-open-id="event1"]'));
  click(d, '[data-action="edit-result"]');
  assert.equal(d.querySelector("#result-edit-dialog"), null);
  assert.ok(d.querySelector("#detail.result-editing #result-edit-form"));
  assert.equal(d.querySelector("#result-edit-form").dataset.resultId, "result1");
  assert.equal(d.querySelector("#result-edit-summary").value, api.data.results[0].summary);
  d.querySelector("#result-edit-summary").value = "Corrected meeting summary";
  sockets[0].message({type: "changed", topics: ["results"]});
  await new Promise((resolve) => setTimeout(resolve, 350));
  await settle();
  assert.equal(d.querySelector("#result-edit-summary").value, "Corrected meeting summary");
  d.querySelector("#result-edit-form").dispatchEvent(new w.Event("submit", {bubbles: true, cancelable: true}));
  await settle();
  assert.equal(api.data.results[0].summary, "Corrected meeting summary");
  assert.match(d.querySelector("#detail").textContent, /Последнее редактирование/);
  click(d, '[data-workflow-action="send_summary"]');
  await settle();
  assert.equal(api.data.results[0].send_status, "PENDING");
  assert.ok(api.calls.some((c) => c.path === "/workflow-actions/builtin.result_mail/send_summary" && c.method === "POST" && c.body.object_id === "result1"));
  click(d, '[data-action="edit-result"]');
  d.querySelector("#result-edit-summary").value = "Discard this draft";
  click(d, '[data-action="cancel-result-edit"]');
  await settle();
  assert.equal(d.querySelector("#result-edit-form"), null);
  assert.match(d.querySelector("#detail").textContent, /Corrected meeting summary/);
});
test("meeting result editor saves and queues sending with one action", async (t) => {
  const api = createAPI();
  Object.assign(api.data.results[0], {is_organizer: false, needs_summary_send: false, send_status: "NOT_SENT"});
  const {d, w} = setup(t, api);
  await settle();
  click(d, '[data-tab="results"]');
  await settle();
  assert.equal(d.querySelector('#list .needs-summary-send[data-open-id="result1"]'), null);
  click(d, '[data-open-id="result1"]');
  await settle();
  assert.equal(d.querySelector('[data-workflow-action="send_summary"]').disabled, false);
  assert.doesNotMatch(d.querySelector("#detail").textContent, /Резюме не отправлено/);
  click(d, '[data-action="edit-result"]');
  d.querySelector("#result-edit-summary").value = "Updated summary";
  const submitter = d.querySelector("#result-edit-form [data-save-send]");
  assert.equal(submitter.disabled, false);
  assert.ok(submitter.closest(".result-editor-actions").compareDocumentPosition(d.querySelector("#result-edit-summary")) & w.Node.DOCUMENT_POSITION_FOLLOWING);
  d.querySelector("#result-edit-form").dispatchEvent(new w.SubmitEvent("submit", {bubbles: true, cancelable: true, submitter}));
  await settle();
  assert.equal(api.data.results[0].summary, "Updated summary");
  assert.equal(api.data.results[0].send_status, "PENDING");
  const writes = api.calls.filter((call) => call.path.startsWith("/meeting-results/result1") && ["PATCH", "POST"].includes(call.method));
  assert.deepEqual(writes.map((call) => [call.method, call.path]), [["PATCH", "/meeting-results/result1"], ["POST", "/meeting-results/result1/send"]]);
  assert.equal(d.querySelector("#result-edit-form"), null);
});
test("unlinked meeting result keeps send visible and offers calendar linking", async (t) => {
  const api = createAPI();
  api.data.results[0].calendar_meeting_id = null;
  api.data.results[0].send_status = "NOT_SENT";
  const {d} = setup(t, api);
  await settle();
  click(d, '[data-tab="results"]');
  await settle();
  click(d, '[data-open-id="result1"]');
  await settle();
  assert.equal(d.querySelector('[data-workflow-action="send_summary"]').disabled, true);
  assert.ok(d.querySelector('[data-workflow-action="send_summary"]').classList.contains("primary"));
  const sendCount=api.calls.filter(c=>c.path==="/workflow-actions/builtin.result_mail/send_summary").length;
  click(d, '[data-workflow-action="send_summary"]');
  await settle();
  assert.equal(api.calls.filter(c=>c.path==="/workflow-actions/builtin.result_mail/send_summary").length,sendCount);
  assert.ok(d.querySelector('[data-action="link-meeting"]'));
  click(d, '[data-action="edit-result"]');
  assert.equal(d.querySelector("#result-edit-form [data-save-send]").disabled, true);
  click(d, '[data-action="cancel-result-edit"]');
  await settle();
  assert.equal(d.querySelector("#result-edit-form"), null);
});
test("email result can be linked to a historical calendar meeting and unlinked", async (t) => {
  const api = createAPI();
  api.data.results.push({
    ...api.data.results[0], id: "result2", origin_type: "email_followup",
    title: "Синхронизация по проекту «Орион»", calendar_meeting_id: null,
    participant_summaries: [],
  });
  const { d, w } = setup(t, api);
  await settle();
  click(d, '[data-tab="results"]');
  await settle();
  click(d, '[data-open-id="result2"]');
  await settle();
  click(d, '[data-action="link-meeting"]');
  await settle();
  assert.equal(d.querySelector("#meeting-link-dialog").open, true);
  assert.equal(d.querySelector("#meeting-link-search").value, "");
  assert.ok(api.calls.some((call) => call.path === "/meetings" && call.query.includes("scope=all") && call.query.includes("q=")));
  d.querySelector("#meeting-link-search").value = "интеграц архитект";
  d.querySelector("#meeting-link-search").dispatchEvent(new w.Event("input"));
  await new Promise((resolve) => setTimeout(resolve, 300));
  await settle();
  assert.ok([...d.querySelectorAll("#meeting-link-select option")].some((option) => option.value === "meeting2"));
  d.querySelector("#meeting-link-search").value = "";
  d.querySelector("#meeting-link-search").dispatchEvent(new w.Event("input"));
  await new Promise((resolve) => setTimeout(resolve, 300));
  await settle();
  d.querySelector("#meeting-link-select").value = "meeting1";
  d.querySelector("#meeting-link-form").dispatchEvent(new w.Event("submit", { cancelable: true }));
  await settle();
  assert.equal(api.data.results[1].calendar_meeting_id, "meeting1");
  click(d, '[data-action="link-meeting"]');
  await settle();
  click(d, "#meeting-link-remove");
  await settle();
  assert.equal(api.data.results[1].calendar_meeting_id, null);
});
test("stale detail response cannot replace the selected record", async (t) => {
  const api = createAPI(),
    original = api.handle;
  let resolve;
  api.handle = async (url, opts) => {
    if (url === "/api/v1/tasks/task1") return new Promise((r) => (resolve = r));
    return original(url, opts);
  };
  const { d } = setup(t, api);
  await settle();
  click(d, '[data-open-id="task1"]');
  await wait();
  click(d, '[data-open-id="task2"]');
  await settle();
  resolve(await original("/api/v1/tasks/task1"));
  await settle();
  assert.match(d.querySelector("#detail h2").textContent, /оценку сроков/);
});
test("search suppresses old response and searches server archive", async (t) => {
  const api = createAPI(),
    original = api.handle;
  let resolve;
  api.handle = async (url, opts) =>
    url.includes("q=old")
      ? new Promise((r) => (resolve = r))
      : original(url, opts);
  const { w, d } = setup(t, api);
  await settle();
  const input = d.querySelector("#search");
  input.value = "old";
  input.dispatchEvent(new w.Event("input"));
  await new Promise((r) => setTimeout(r, 330));
  input.value = "состав";
  input.dispatchEvent(new w.Event("input"));
  await new Promise((r) => setTimeout(r, 350));
  resolve({ ok: true, status: 200, json: async () => [] });
  await settle();
  assert.match(d.querySelector("#list").textContent, /Согласовать состав/);
  assert.match(w.location.hash, /q=/);
});
test("failed refresh retains current list and provides a retry", async (t) => {
  const api = createAPI(),
    original = api.handle;
  let fail = false;
  api.handle = async (url, opts) => {
    if (fail && url.startsWith("/api/v1/tasks?"))
      throw new TypeError("network");
    return original(url, opts);
  };
  const { d } = setup(t, api);
  await settle();
  fail = true;
  d.defaultView.dispatchEvent(new d.defaultView.Event("online"));
  await settle();
  assert.match(d.querySelector("#list").textContent, /Согласовать состав/);
  assert.equal(d.querySelector("#list-error").hidden, false);
  fail = false;
  click(d, '[data-retry="list"]');
  await settle();
  assert.equal(d.querySelector("#list-error").hidden, true);
});
test("AI chat is a full navigation section and preserves drafts across tabs and browser history", async (t) => {
  const { w, d, api } = setup(t);
  await settle();
  assert.equal(d.querySelector("#chat-toggle"), null);
  assert.equal(d.querySelector("#chat-close"), null);
  click(d, '[data-tab="chat"]');
  await settle();
  assert.equal(d.querySelector('[data-tab="chat"]').getAttribute("aria-current"), "page");
  assert.equal(d.querySelector('[data-tab="tasks"]').getAttribute("aria-current"), "false");
  assert.equal(d.querySelector(".layout").classList.contains("chat-section"), true);
  assert.equal(d.querySelector(".list-body").hidden, true);
  assert.equal(d.querySelector("#chat-pane").hidden, false);
  assert.match(w.location.hash, /^#tab=chat/);
  assert.doesNotMatch(d.querySelector("#chat-pane").textContent, /Архив переписок|Что найти в архиве|Спросите о решении, поручении или договорённости/);
  d.querySelector("#message").value = "Synthetic unsent text";
  d.querySelector("#chat-scroll").scrollTop = 95;
  const chatHash = w.location.hash;
  click(d, '[data-tab="tasks"]');
  await settle();
  assert.equal(d.querySelector(".list-body").hidden, false);
  assert.equal(d.querySelector(".layout").classList.contains("chat-section"), false);
  w.history.back();
  await settle(); await settle();
  assert.equal(w.location.hash, chatHash);
  assert.equal(d.querySelector("#message").value, "Synthetic unsent text");
  assert.equal(d.querySelector("#chat-scroll").scrollTop, 95);
  click(d, '[data-tab="threads"]');
  await settle();
  const callsBeforeChat = api.calls.length;
  click(d, '[data-tab="chat"]');
  await settle();
  assert.equal(d.querySelector("#message").value, "Synthetic unsent text");
  assert.equal(api.calls.slice(callsBeforeChat).some(call => ["/tasks", "/threads", "/meetings"].includes(call.path)), false);
});

test("new and legacy chat links open the dedicated section without loading other lists", async (t) => {
  for (const hash of ["#tab=chat", "#tab=tasks&chat=1&chat_id=session1"]) {
    await t.test(hash, async (t) => {
      const { w, d, api } = setup(t, createAPI(), hash);
      await settle();
      assert.equal(d.querySelector('[data-tab="chat"]').getAttribute("aria-current"), "page");
      assert.equal(d.querySelector(".list-body").hidden, true);
      assert.equal(d.querySelector("#chat-pane").hidden, false);
      assert.ok(d.querySelector("#chat-messages strong"));
      assert.equal(api.calls.some(call => ["/tasks", "/threads", "/meetings"].includes(call.path)), false);
      assert.match(w.location.hash, /^#tab=chat/);
    });
  }
});

test("empty AI chat has a composer and conversation controls without archive introduction", async (t) => {
  const api = createAPI();
  api.data.chat = [];
  api.data.chatSessions = [];
  const { d } = setup(t, api, "#tab=chat");
  await settle();
  assert.equal(d.querySelector("#chat-messages").textContent, "");
  assert.equal(d.querySelector("#chat-pane .empty"), null);
  assert.equal(d.querySelector("#message").disabled, false);
  assert.ok(d.querySelector("#chat-new"));
  assert.ok(d.querySelector("#chat-project"));
});

test("chat Markdown, references and queue survive switching sections", async (t) => {
  const { w, d, api } = setup(t);
  await settle();
  click(d, '[data-tab="chat"]');
  await settle();
  assert.ok(d.querySelector("#chat-messages strong"));
  assert.ok(d.querySelector("#chat-messages table"));
  assert.equal(d.querySelector("#chat-messages .references, #chat-messages .source"), null);
  assert.ok(d.querySelector('#chat-messages .reference-link[data-open-id="event1"]'));
  d.querySelector("#message").value = "Какие сроки?";
  d.querySelector("#chat-form").dispatchEvent(
    new w.Event("submit", { cancelable: true }),
  );
  await settle();
  assert.equal(api.data.chat.at(-1).query, "Какие сроки?");
  assert.match(d.querySelector("#chat-messages").textContent, /В очереди/);
  click(d, '[data-tab="threads"]');
  await settle();
  click(d, '[data-tab="chat"]');
  await settle();
  assert.match(d.querySelector("#chat-messages").textContent, /Какие сроки/);
  click(d, '#chat-messages [data-open-id="event1"]');
  await settle();
  assert.equal(d.querySelector("#chat-pane").hidden, true);
  assert.match(d.querySelector("#detail").textContent, /maxim@example.test/);
});
test("chat shows live search sources and streamed draft, then replaces it on retry", async (t) => {
  const { w, d, api, chatStreams } = setup(t, createAPI(), "", "ru", { chatStreams: true });
  await settle();
  click(d, '[data-tab="chat"]');
  await settle();
  d.querySelector("#message").value = "Нейтральный вопрос";
  d.querySelector("#chat-form").dispatchEvent(new w.Event("submit", { cancelable: true }));
  await settle();
  const row = api.data.chat.at(-1), stream = chatStreams.at(-1);
  assert.ok(stream.url.endsWith(`/chat/requests/${row.id}/live`));
  stream.message({ type: "chat_update", id: row.id, status: "PROCESSING", stage: "selected",
    message: "Отобрано материалов: 1", steps: [{stage:"archive",message:"Проверяю архив"},{stage:"selected",message:"Отобрано материалов: 1"}],
    sources: [{ key: "E1", source_label: "База знаний", title: "Пример документа" }], partial_answer: "" });
  assert.match(d.querySelector("#chat-status").textContent, /Пример документа/);
  assert.match(d.querySelector("#chat-status").textContent, /Проверяю архив/);
  const compactProgress = d.querySelector("#chat-status");
  assert.equal(compactProgress.querySelector('details').open, false);
  assert.doesNotMatch(compactProgress.querySelector('[role="status"]').textContent, /Проверяю архив|Пример документа/);
  compactProgress.querySelector('details').open = true; await settle();
  stream.message({ type: "chat_update", id: row.id, status: "PROCESSING", stage: "selected", message: "Отобрано материалов: 2", steps: [{message: "Проверяю архив"}] });
  assert.equal(d.querySelector("#chat-status details").open, true);
  stream.message({ type: "chat_update", id: row.id, status: "PROCESSING", stage: "answer",
    message: "Модель формирует ответ", sources: [], partial_answer: "**Часть ответа**" });
  assert.match(d.querySelector(`[data-request-id="${row.id}"] .answer strong`).textContent, /Часть ответа/);
  stream.message({ type: "chat_update", id: row.id, status: "PENDING", stage: "retrying",
    message: "Повторю запрос после ошибки модели", sources: [], partial_answer: "" });
  assert.doesNotMatch(d.querySelector(`[data-request-id="${row.id}"] .answer`).textContent, /Часть ответа/);
  stream.message({ type: "chat_update", id: row.id, status: "COMPLETED", stage: "complete",
    message: "Ответ готов", sources: [], partial_answer: "", answer: "Готовый ответ", references: [] });
  assert.ok(stream.closed);
  assert.match(d.querySelector(`[data-request-id="${row.id}"] .answer`).textContent, /Готовый ответ/);
  await settle();
});
test("chat work indicator keeps elapsed time across live state changes", async t => {
  const {w,d,api,chatStreams}=setup(t,createAPI(),"","ru",{chatStreams:true});
  await settle();click(d,'[data-tab="chat"]');await settle();
  d.querySelector('#message').value='Synthetic elapsed request';d.querySelector('#chat-form').dispatchEvent(new w.Event('submit',{cancelable:true}));await settle();
  const row=api.data.chat.at(-1),stream=chatStreams.at(-1),start=Date.parse('2026-11-05T09:00:00Z');let now=start+125000;w.Date.now=()=>now;
  const update={type:'chat_update',id:row.id,status:'PROCESSING',control_state:'RUNNING',work_state:'working',created_at:'2026-11-05T09:00:00Z',stage:'tool_execution',message:'Synthetic current action',sources:[]};
  stream.message(update);const progress=()=>d.querySelector("#chat-status");
  assert.match(progress().querySelector('.chat-work-state').textContent,/Работаю/);assert.equal(progress().querySelector('time').textContent,'02:05');assert.equal(progress().querySelector('.chat-progress-title').textContent,'Synthetic current action');
  now+=1000;w.SecretaryObjectChat.tickElapsed();assert.equal(progress().querySelector('time').textContent,'02:06');
  stream.message({...update,control_state:'PAUSED',work_state:'paused',updated_at:'2026-11-05T09:02:06Z'});assert.match(progress().querySelector('.chat-work-state').textContent,/Приостановлено/);assert.equal(progress().querySelector('time').textContent,'02:06');
  now+=60000;w.SecretaryObjectChat.tickElapsed();assert.equal(progress().querySelector('time').textContent,'02:06');
  stream.message({...update,work_state:'waiting_user',stage:'tool_wait'});assert.match(progress().querySelector('.chat-work-state').textContent,/Ожидание ответа/);assert.doesNotMatch(progress().querySelector('.chat-work-state').textContent,/Работаю/);
  row.status='COMPLETED';row.answer='Synthetic result';stream.message({...update,status:'COMPLETED',work_state:'complete',answer:row.answer,references:[]});assert.match(progress().textContent,/Завершено/);await settle();assert.match(progress().textContent,/Завершено/);
});
test("chat and status debug buttons immediately open and reuse one live debugger window", async (t) => {
  const testAPI=createAPI();testAPI.data.system.llm_recent=[];
  const { w, d, api } = setup(t, testAPI);
  const opened = []; let focused = 0;
  const popup = { closed: false, focus() { focused++; } };
  w.open = (...args) => { opened.push(args); return popup; };
  await settle(); click(d, '[data-tab="chat"]'); await settle();
  click(d, "#chat-debug"); click(d, "#chat-debug");
  assert.equal(opened.length, 1); assert.equal(focused, 2);
  assert.equal(opened[0][0], "/app/chat-debug");
  assert.equal(opened[0][1], "secretary-llm-debug");
  assert.match(opened[0][2], /popup/);
  for (const text of ["First synthetic question", "Second synthetic question"]) {
    d.querySelector("#message").value = text;
    d.querySelector("#chat-form").dispatchEvent(new w.Event("submit", { cancelable: true })); await settle();
  }
  assert.equal(d.querySelectorAll("[data-chat-debug-id]").length, 0);
  assert.ok(api.data.chat.slice(-2).every(row => row.debug === false));
  click(d, '[data-tab="status"]');await settle();
  const statusDebug=d.querySelector('[data-llm-debug]');
  assert.equal(statusDebug.textContent,'Отладка LLM');
  assert.equal(statusDebug.previousElementSibling.textContent,'Ошибки LLM');
  click(d,'[data-llm-debug]');assert.equal(opened.length,1);assert.equal(focused,3);
  popup.closed = true; click(d, '[data-llm-debug]'); assert.equal(opened.length, 2);
  assert.equal(opened[1][0],'/app/chat-debug');
});
test("manual creation submits priority and due time in the server zone", async (t) => {
  const { w, d, api } = setup(t);
  await settle();
  click(d, "#create-task");
  d.querySelector("#task-title").value = "Новая задача";
  d.querySelector("#task-priority").value = "HIGH";
  d.querySelector("#task-due").value = "2030-09-15T13:00";
  d.querySelector("#task-form").dispatchEvent(
    new w.Event("submit", { cancelable: true }),
  );
  await settle();
  const create = api.calls.find(
    (x) => x.path === "/tasks" && x.method === "POST",
  );
  assert.equal(create.body.due_at, "2030-09-15T10:00:00.000Z");
  assert.equal(create.body.priority, "HIGH");
  assert.equal(d.querySelector("#task-dialog").open, false);
  assert.match(d.querySelector("#detail h2").textContent, /Новая задача/);
});
test("task details are edited in the reading pane and survive refresh", async (t) => {
  const { w, d, api, sockets } = setup(t);
  await settle();
  click(d, '[data-open-id="task1"]');
  await settle();
  click(d, '[data-action="edit-task"]');
  assert.equal(d.querySelector("#edit-task-dialog"), null);
  assert.ok(d.querySelector("#detail.task-editing #task-edit-form"));
  assert.equal(d.querySelector("#task-edit-title").value, api.data.tasks[0].title);
  assert.equal(d.querySelector("#task-edit-description").value, api.data.tasks[0].description);
  d.querySelector("#task-edit-title").value = "Уточнить состав сервисов";
  d.querySelector("#task-edit-description").value = "Новый план\n\n- Шаг один";
  d.querySelector("#task-edit-priority").value = "CRITICAL";
  d.querySelector("#task-edit-due").value = "2030-09-15T13:00";
  sockets[0].message({type: "changed", topics: ["tasks"]});
  await new Promise((resolve) => setTimeout(resolve, 350));
  await settle();
  assert.equal(d.querySelector("#task-edit-title").value, "Уточнить состав сервисов");
  d.querySelector("#task-edit-form").dispatchEvent(new w.Event("submit", { bubbles: true, cancelable: true }));
  await settle();
  let update = api.calls.filter((call) => call.path === "/tasks/task1" && call.method === "PATCH").at(-1);
  assert.deepEqual(update.body, {title: "Уточнить состав сервисов", description: "Новый план\n\n- Шаг один", priority: "CRITICAL", due_at: "2030-09-15T10:00:00.000Z"});
  assert.equal(api.data.tasks[0].priority, "CRITICAL");
  assert.match(d.querySelector("#detail").textContent, /Последнее редактирование/);
  assert.match(d.querySelector("#detail h2").textContent, /Уточнить состав сервисов/);
  click(d, '[data-action="edit-task"]');
  assert.equal(d.querySelector("#task-edit-due").value, "2030-09-15T13:00");
  d.querySelector("#task-edit-due").value = "";
  d.querySelector("#task-edit-form").dispatchEvent(new w.Event("submit", { bubbles: true, cancelable: true }));
  await settle();
  update = api.calls.filter((call) => call.path === "/tasks/task1" && call.method === "PATCH").at(-1);
  assert.equal(update.body.due_at, null);
  assert.equal(api.data.tasks[0].due_at, null);
  click(d, '[data-action="edit-task"]');
  d.querySelector("#task-edit-title").value = "Не сохранять";
  click(d, '[data-action="cancel-task-edit"]');
  assert.equal(d.querySelector("#task-edit-form"), null);
  assert.match(d.querySelector("#detail h2").textContent, /Уточнить состав сервисов/);
});
test("busy global indicator stays green; missing connection is a problem", async (t) => {
  const { w, d } = setup(t);
  await settle();
  assert.match(d.querySelector("#health").className, /ok/);
  w.dispatchEvent(new w.Event("offline"));
  assert.match(d.querySelector("#health").className, /warning/);
  assert.equal(d.querySelector("#connection").hidden, false);
});
test("fresh status after returning to an offline window clears the connection banner", async (t) => {
  const { w, d, api, sockets } = setup(t, createAPI(), "#tab=status", "ru", { autoStatus: false });
  await settle();
  sockets[0].message({ type: "status", data: api.data.system });
  Object.defineProperty(d, "hidden", { value: true, configurable: true });
  d.dispatchEvent(new w.Event("visibilitychange"));
  w.dispatchEvent(new w.Event("offline"));
  assert.equal(d.querySelector("#connection").hidden, false);
  Object.defineProperty(d, "hidden", { value: false, configurable: true });
  d.dispatchEvent(new w.Event("visibilitychange"));
  await settle();
  // Successful unrelated REST requests and obsolete socket frames cannot
  // substitute for confirmation from the new status connection.
  sockets[0].message({ type: "status", data: api.data.system });
  assert.equal(d.querySelector("#connection").hidden, false);
  assert.equal(d.querySelector("#health-label").textContent, "Нет связи с сервером");
  api.data.system.components.find(component => component.id === "processing").metrics.pending = 17;
  sockets.at(-1).message({ type: "status", data: api.data.system });
  assert.equal(d.querySelector("#connection").hidden, true);
  assert.equal(d.querySelector("#health-label").textContent, "Система в норме");
  assert.match(d.querySelector("#detail").textContent, /pending: 17/);
});
test("initial page checks status; missing snapshots time out and a new snapshot restores health", async (t) => {
  const { d, api, sockets, statusTimers } = setup(t, createAPI(), "", "ru", { autoStatus: false });
  await settle();
  assert.equal(d.querySelector("#health-label").textContent, "Проверка состояния");
  assert.match(d.querySelector("#health").className, /unknown/);
  assert.equal(statusTimers.size, 1);
  [...statusTimers.values()][0]();
  assert.equal(d.querySelector("#health-label").textContent, "Нет связи с сервером");
  assert.equal(d.querySelector("#connection").hidden, false);
  click(d, '[data-tab="status"]');
  await settle();
  assert.equal(d.querySelector("#health-label").textContent, "Нет связи с сервером");
  sockets[0].message({ type: "status", data: api.data.system });
  assert.equal(d.querySelector("#health-label").textContent, "Система в норме");
  assert.equal(d.querySelector("#connection").hidden, true);
  assert.equal(statusTimers.size, 0);
});
test("brief reconnects preserve confirmed health across tabs without extending the failure deadline", async (t) => {
  const { w, d, api, sockets, statusTimers } = setup(t, createAPI(), "", "ru", { autoStatus: false });
  await settle();
  sockets[0].message({ type: "status", data: api.data.system });
  sockets[0].close();
  const deadline = [...statusTimers.keys()][0];
  assert.equal(d.querySelector("#health-label").textContent, "Система в норме");
  click(d, '[data-tab="status"]');
  await settle();
  w.dispatchEvent(new w.Event("online"));
  assert.equal(statusTimers.size, 1);
  assert.equal([...statusTimers.keys()][0], deadline);
  assert.equal(d.querySelector("#health-label").textContent, "Система в норме");
  sockets.at(-1).message({ type: "status", data: api.data.system });
  assert.equal(statusTimers.size, 0);
  await settle();
  assert.equal(d.querySelector("#health-label").textContent, "Система в норме");
  sockets.at(-1).close();
  [...statusTimers.values()][0]();
  assert.equal(d.querySelector("#health-label").textContent, "Нет связи с сервером");
  click(d, '[data-tab="tasks"]');
  await settle();
  assert.equal(d.querySelector("#health-label").textContent, "Нет связи с сервером");
});
test("suspending a hidden page does not signal failure; return waits for fresh status with a deadline", async (t) => {
  const { w, d, api, sockets, statusTimers } = setup(t, createAPI(), "", "ru", { autoStatus: false });
  await settle();
  sockets[0].message({ type: "status", data: api.data.system });
  Object.defineProperty(d, "hidden", { value: true, configurable: true });
  d.dispatchEvent(new w.Event("visibilitychange"));
  assert.equal(sockets[0].readyState, 3);
  assert.equal(statusTimers.size, 0);
  assert.equal(d.querySelector("#health-label").textContent, "Система в норме");
  Object.defineProperty(d, "hidden", { value: false, configurable: true });
  d.dispatchEvent(new w.Event("visibilitychange"));
  assert.equal(statusTimers.size, 1);
  assert.equal(d.querySelector("#health-label").textContent, "Система в норме");
  sockets.at(-1).message({ type: "status", data: api.data.system });
  assert.equal(statusTimers.size, 0);
  await new Promise((resolve) => setTimeout(resolve, 350));
  await settle();
});
test("Markdown and source URLs cannot execute HTML or load tracking images", async (t) => {
  const { w } = setup(t);
  await settle();
  const C = w.SecretaryCore;
  const html = C.markdown(
    "<script>alert(1)</script>\n\n![tracker](https://evil.example/pixel)\n\n[x](javascript:alert(1))\n\n**bold**\n\n```js\nalert(1)\n```",
  );
  const div = w.document.createElement("div");
  div.innerHTML = html;
  assert.equal(div.querySelector("script,img"), null);
  assert.ok(div.querySelector("strong"));
  assert.ok(div.querySelector("pre code"));
  assert.equal(C.safeURL("javascript:alert(1)"), "");
  assert.equal(C.safeURL("data:text/html,x"), "");
  assert.equal(C.safeURL("file:///tmp/test"), "");
  assert.equal(C.healthClass("BUSY", true), "ok");
  assert.throws(() => C.zonedISO("2030-03-31T02:30", "Europe/Berlin"));
});
test("direct record URL restores list and selected task", async (t) => {
  const { d } = setup(t, createAPI(), "#tab=tasks&kind=task&id=task2");
  await settle();
  assert.match(d.querySelector("#detail h2").textContent, /оценку сроков/);
  assert.equal(
    d
      .querySelector('#list [data-open-id="task2"]')
      .getAttribute("aria-pressed"),
    "true",
  );
});

test("websocket invalidation updates list and reading pane, preserving draft and scroll", async (t) => {
  const { w, d, api, sockets } = setup(t);
  await settle();
  assert.match(sockets[0].url, /^ws:\/\/localhost\/api\/v1\/realtime\?status=1$/);
  const socket = sockets[0];
  socket.open();
  click(d, '[data-open-id="task1"]');
  await settle();
  d.querySelector("#list-scroll").scrollTop = 140;
  api.data.tasks[0].title = "Название обновлено другим клиентом";
  socket.message({ type: "changed", topics: ["tasks"] });
  socket.message({ type: "ping" });
  assert.equal(socket.sent, "pong");
  await new Promise((r) => setTimeout(r, 350));
  await settle();
  assert.match(
    d.querySelector("#detail").textContent,
    /Название обновлено другим клиентом/,
  );
  assert.match(
    d.querySelector("#list").textContent,
    /Название обновлено другим клиентом/,
  );
  assert.equal(d.querySelector("#list-scroll").scrollTop, 140);
  click(d, '[data-tab="chat"]');
  await settle();
  const input = d.querySelector("#message");
  input.value = "Неотправленный вопрос";
  api.data.chat[0].answer = "**Новый ответ**";
  socket.message({ type: "changed", topics: ["chat"] });
  await new Promise((r) => setTimeout(r, 350));
  await settle();
  assert.equal(input.value, "Неотправленный вопрос");
  assert.match(d.querySelector("#chat-pane").textContent, /Новый ответ/);
});

test("websocket closes in hidden tab; return reconnects and resyncs missed data", async (t) => {
  const { w, d, api, sockets } = setup(t);
  await settle();
  sockets[0].open();
  Object.defineProperty(d, "hidden", { value: true, configurable: true });
  d.dispatchEvent(new w.Event("visibilitychange"));
  assert.equal(sockets[0].readyState, 3);
  api.data.tasks[0].title = "Изменено пока вкладка скрыта";
  Object.defineProperty(d, "hidden", { value: false, configurable: true });
  d.dispatchEvent(new w.Event("visibilitychange"));
  assert.equal(sockets.length, 2);
  sockets[1].open();
  sockets[1].message({ type: "changed", topics: ["all"] });
  await new Promise((r) => setTimeout(r, 350));
  await settle();
  assert.match(
    d.querySelector("#list").textContent,
    /Изменено пока вкладка скрыта/,
  );
  // A late message from the obsolete connection has no effect.
  api.data.tasks[0].title = "Не должно появиться";
  sockets[0].message({ type: "changed", topics: ["all"] });
  await new Promise((r) => setTimeout(r, 350));
  assert.doesNotMatch(
    d.querySelector("#list").textContent,
    /Не должно появиться/,
  );
});

 test("queue snapshots render rate and progress over WebSocket without status HTTP requests", async (t) => {
  const {d, api, sockets} = setup(t);
  await settle();
  click(d, '[data-tab="status"]');
  await settle();
  const socket=sockets[0];
  const snapshot=structuredClone(api.data.system);
  const processing=snapshot.components.find(c=>c.id==="processing");
  processing.metrics={events_total:100,events_pending:78,events_processing:1,events_completed:20,events_excluded:1,events_failed:0,events_retry_waiting:2,events_completed_last_15m:15,events_rate_per_minute:1};
  socket.message({type:"status",data:snapshot});
  assert.equal(d.querySelector(".queue-waiting strong").textContent,"78");
  assert.equal(d.querySelector(".queue-rate strong").textContent,"1");
  assert.equal(d.querySelector(".queue-progress").value,21);
  assert.match(d.querySelector(".queue-panel").textContent,/В реальном времени/);
  d.querySelector("#detail").scrollTop=90;
  processing.metrics.events_pending=77;
  processing.metrics.events_completed=21;
  socket.message({type:"status",data:snapshot});
  assert.equal(d.querySelector(".queue-waiting strong").textContent,"77");
  assert.equal(d.querySelector("#detail").scrollTop,90);
  socket.close();
  assert.match(d.querySelector(".queue-panel").textContent,/данные устарели/);
  assert.equal(d.querySelector(".queue-waiting strong").textContent,"77");
  assert.ok(!api.calls.some(c=>c.path==="/system/status"));
 });
 test("empty queue and zero rate never show invalid progress", async(t)=>{
  const {d, api, sockets}=setup(t);
  await settle(); click(d,'[data-tab="status"]'); await settle();
  const snapshot=structuredClone(api.data.system);
  snapshot.components.find(c=>c.id==="processing").metrics={events_total:0,events_rate_per_minute:0,topics_pending:4,topics_processing:1,llm_waiting:2,llm_running:1,llm_active:3};
  sockets[0].message({type:"status",data:snapshot});
  assert.match(d.querySelector(".queue-panel").textContent,/Очередь писем пуста/);
  assert.match(d.querySelector(".queue-panel").textContent,/Темы переписок · ожидают4/);
  assert.match(d.querySelector(".queue-panel").textContent,/Ожидают слота LLM2/);
  assert.match(d.querySelector(".queue-panel").textContent,/Выполняются в LLM1/);
  assert.match(d.querySelector(".queue-panel").textContent,/завершений не было/);
  assert.equal(d.querySelector(".queue-progress").value,0);
  assert.doesNotMatch(d.querySelector(".queue-panel").textContent,/NaN|Infinity/);
 });

test("a source with no data is neutral in monitoring", async (t) => {
  const api = createAPI();
  api.data.system.overall_status = "OK";
  api.data.system.components.push({
    id: "source-empty-source", label: "Empty source", component_type: "event_loader",
    metric_definitions: [{key:"source_events",label:"Записей",format:"integer",summary:true}],
    status: "UNKNOWN", message: null, metrics: { source_events: 0, source_tasks: 0 }, observed_at: null, expires_at: null,
  });
  const { d } = setup(t, api);
  await settle();
  click(d, '[data-tab="status"]');
  await settle();
  assert.match(d.querySelector("#detail h2").textContent, /Система работает штатно/);
  const row = [...d.querySelectorAll("#detail tbody tr")]
    .find((item) => item.textContent.includes("Empty source"));
  assert.ok(row);
  assert.match(row.textContent, /Нет данных/);
  assert.ok(row.querySelector(".no-data"));
  assert.equal(row.querySelector(".warning"), null);
  assert.match(row.textContent, /Записей: 0/);
});

test("failed event displays analysis failure reason as text", async (t) => {
  const api = createAPI();
  api.data.source.analysis_state = "FAILED";
  api.data.source.analysis_error = "Анализ не будет выполнен: лимит токенов <script>unsafe()</script>";
  const { d } = setup(t, api, "#tab=threads&kind=event&id=event1");
  await settle();
  const error = d.querySelector("#detail .inline-error");
  assert.ok(error);
  assert.equal(error.textContent, api.data.source.analysis_error);
  assert.equal(error.querySelector("script"), null);
});

test("failed analysis details stay on the message while monitoring shows error counts", async (t) => {
  const api = createAPI();
  const reason = "Анализ не будет выполнен: лимит токенов <script>unsafe()</script>";
  api.data.threads[0].events[0].analysis_error = reason;
  const processing = api.data.system.components.find(c => c.id === "processing");
  processing.status = "OK";
  processing.message = null;
  processing.metrics = { events_total: 10, events_completed: 9, events_failed: 1, chat_failed: 2, contexts_failed: 3 };
  const { d } = setup(t, api, "#tab=threads&kind=thread&id=thread1");
  await settle();
  const error = d.querySelector("#detail .inline-error");
  assert.equal(error?.textContent, reason);
  assert.equal(error.querySelector("script"), null);
  assert.equal(d.querySelectorAll("#detail .inline-error").length, 1);
  click(d, '[data-tab="status"]');
  await settle();
  assert.doesNotMatch(d.querySelector("#detail").textContent, /events_failed|chat_failed|contexts_failed|Ошибки:|Анализ не будет выполнен/);
  assert.equal(d.querySelector(".queue-errors strong").textContent,"1");
  click(d, '#detail [data-open-id="processing"]');
  await settle();
  assert.doesNotMatch(d.querySelector("#detail").textContent, /events_failed|chat_failed|contexts_failed|Ошибки:/);
});

test("thread topics keep independent states and open their source messages", async (t) => {
  const api = createAPI();
  const thread = api.data.threads[0];
  thread.summary = "Обсуждаются формат и срок интеграции.";
  thread.topic_summary_status = "READY";
  thread.topic_summary_version = "0.7.101";
  thread.topics = [
    { title: "Формат", current_state: "Формат согласован", decisions: [{ text: "Использовать JSON", event_id: "event1" }], open_questions: [], next_steps: [] },
    { title: "Срок", current_state: "Дата ещё не согласована", decisions: [], open_questions: [{ text: "Когда будет готово?", event_id: "event1" }], next_steps: [] },
  ];
  thread.topic_changes = [{ topic: "Формат", text: "Формат согласован", event_id: "event1", occurred_at: new Date().toISOString() }];
  const { d } = setup(t, api, "#tab=threads&kind=thread&id=thread1");
  await settle();
  assert.equal(d.querySelectorAll(".thread-topic").length, 2);
  assert.match(d.querySelectorAll(".thread-topic")[0].textContent, /Формат согласован|Использовать JSON/);
  assert.match(d.querySelectorAll(".thread-topic")[1].textContent, /Дата ещё не согласована/);
  click(d, '.thread-topic [data-open-id="event1"]');
  await settle();
  assert.match(d.querySelector("#detail").textContent, /Согласование сервисов для пилота/);
});

test("delegations filter, search, manual acceptance, history and source links", async (t) => {
  const api = createAPI(), original = api.handle;
  const record = {id:"delegation1",title:"Подготовить отчёт",description:"Поставки",expected_result:"Таблица",assignee_name:"Иван",assignee_email:"ivan@example.test",status:"IN_REVIEW",due_at:null,source_event_id:"event1",evidence:"Иван, подготовь отчёт",history:[{id:"h1",new_status:"IN_REVIEW",actor:"AI",explanation:"Отчёт готов",source_event_id:"event1",created_at:new Date().toISOString()}]};
  const calls=[];
  api.handle=async (url,options={})=>{
    const u=new URL(url,"http://localhost"), p=u.pathname;
    if(!p.includes('/delegations')) return original(url,options);
    calls.push({url:u,options});
    if(options.method==='PATCH') { record.status=JSON.parse(options.body).status;record.history.push({id:"h2",new_status:record.status,actor:"USER",explanation:"Статус изменён пользователем",created_at:new Date().toISOString()}); }
    const archived = ["COMPLETED", "CANCELLED"].includes(record.status);
    const visible = u.searchParams.get("archive") === "true" ? archived : !archived;
    return {ok:true,status:200,json:async()=>structuredClone(p.endsWith('/delegations') ? {items:visible ? [record] : [],has_more:false,recipients:[{assignee_name:"Иван",assignee_email:"ivan@example.test"}]} : record)};
  };
  const {d,w}=setup(t,api);
  await settle();click(d,'[data-tab="delegations"]');await settle();
  assert.equal(d.querySelector('#active-toggle').textContent, 'Поручения');
  assert.match(d.querySelector('#detail').textContent,/Ожидаемый результат/);
  const assignee=d.querySelector('#delegation-assignee'); assignee.value='ivan@example.test';assignee.dispatchEvent(new w.Event('change'));await settle();
  assert.equal(calls.at(-2).url.searchParams.get('assignee'),'ivan@example.test');
  const search=d.querySelector('#search');search.value='поставки';search.dispatchEvent(new w.Event('input'));await new Promise(r=>setTimeout(r,500));await settle();
  assert.ok(calls.some(c=>c.url.searchParams.get('q')==='поставки' && c.url.searchParams.get('assignee')==='ivan@example.test'));
  click(d,'[data-delegation-status="COMPLETED"]');await settle();
  assert.equal(record.status,'COMPLETED');assert.match(d.querySelector('#detail').textContent,/Пользователь/);
  assert.ok(!d.querySelector('#list [data-open-id="delegation1"]'));
  click(d, '#archive-toggle'); await settle();
  assert.ok(d.querySelector('#list [data-open-id="delegation1"]'));
  assert.ok(calls.some(c => c.url.searchParams.get('archive') === 'true'));
  click(d,'#detail [data-open-kind="event"]');await settle();
  assert.ok(api.calls.some(c=>c.path==='/events/event1'));
});

for (const [language, tasks, delegations] of [['en', 'Tasks', 'Delegations'], ['zh', '任务', '委派任务']]) {
  test(`localized application renders ${language} without translating archive text`, async t => {
    const api = createAPI();
    api.data.tasks[0].title = 'Настройки';
    const { w } = setup(t, api, '', language);
    await settle();
    assert.equal(w.document.documentElement.lang, language === 'zh' ? 'zh-CN' : 'en');
    assert.ok(w.document.getElementById('tabs').textContent.includes(delegations));
    assert.ok(w.document.getElementById('list').textContent.includes('Настройки'));
    assert.ok(!w.document.getElementById('tabs').textContent.includes('Поручения'));
    assert.equal(w.document.querySelector('[data-language-settings] select'), null, 'language settings are managed in the admin panel');
  });
}

test("status shows aggregated LLM success, latency and errors", async (t) => {
  const api = createAPI();
  const since = new Date(); since.setUTCMinutes(0, 0, 0); since.setUTCHours(since.getUTCHours() - 23);
  api.data.system.llm_metrics = {since: since.toISOString(), hours: 24, rows: [
    {hour: new Date(since.getTime()+23*3600000).toISOString(), provider:"ollama", model:"test-model", request_type:"AnalysisResult", outcome:"success", attempts:3, duration_ms:4500, wait_ms:300, input_bytes:3072, output_bytes:1024, http_requests:3},
    {hour: new Date(since.getTime()+23*3600000).toISOString(), provider:"ollama", model:"test-model", request_type:"AnalysisResult", outcome:"timeout", attempts:1, duration_ms:3000, wait_ms:100, input_bytes:1024, output_bytes:0, http_requests:1},
  ]};
  api.data.system.llm_recent = [
    {started_at: new Date().toISOString(), request_type: "message_analysis", subject: "Project Orion <draft>", outcome: "pending", duration_ms: 2150, wait_ms: 4200, input_bytes: 2048, output_bytes: 0},
    {started_at: new Date().toISOString(), request_type: "embedding_index", model: "google/embeddinggemma-2", subject: "Synthetic manual", outcome: "success", duration_ms: 150, wait_ms: 0, input_bytes: 120, output_bytes: 240},
    {started_at: new Date().toISOString(), request_type: "tool_catalog_index", model: "google/embeddinggemma-2", outcome: "success", duration_ms: 5300, wait_ms: 0},
    {started_at: new Date().toISOString(), request_type: "tool_catalog_search", model: "google/embeddinggemma-2", outcome: "success", duration_ms: 150, wait_ms: 0},
  ];
  const { d } = setup(t, api);
  await settle(); click(d, '[data-tab="status"]'); await settle();
  const chart=d.querySelectorAll("#detail .llm-metrics")[1];
  assert.ok(chart);
  assert.match(chart.textContent, /75\.0%/);
  assert.match(chart.textContent, /Таймауты: 1/);
  assert.ok(chart.querySelector(".llm-chart .llm-success"));
  assert.ok(chart.querySelector(".llm-chart .llm-error"));
  assert.match(chart.textContent, /test-model/);
  const recent = d.querySelectorAll("#detail .llm-metrics")[0];
  assert.match(recent.textContent, /Выполняется/);
  assert.match(recent.textContent, /Project Orion <draft>/);
  assert.equal(recent.querySelector("td:last-child script"), null);
  assert.match(recent.textContent, /2\.1 с/);
  assert.match(recent.querySelector('tbody tr').children[3].textContent, /4\.2 с/);
  assert.match(recent.textContent, /google\/embeddinggemma-2 · Индексация базы знаний/);
  assert.match(recent.textContent, /google\/embeddinggemma-2 · Индексация каталога инструментов/);
  assert.match(recent.textContent, /google\/embeddinggemma-2 · Поиск по каталогу инструментов/);
});

test("status keeps queues and LLM retry without analysis diagrams", async (t) => {
  const api = createAPI();
  api.data.system.components.find(component => component.id === "processing").metrics.events_total = 1;
  api.data.system.document_analyses = Array.from({ length: 5 }, (_, index) => ({
    title: `Sample document ${index + 1}`, status: "completed", current_stage: "result",
    total_notes: 1, notes_completed: 1, merges_completed: 0, result_completed: 1,
  }));
  api.data.system.analysis_runs = Array.from({ length: 5 }, (_, index) => ({
    purpose: "message_analysis", subject: `Sample message ${index + 1}`,
    current_stage: "result", status: "completed", completed_steps: 2,
  }));
  api.data.system.llm_recent = [{ id: 42, started_at: new Date().toISOString(),
    request_type: "message_analysis", subject: "Sample message", outcome: "timeout",
    retryable: true, duration_ms: 60000, input_bytes: 100, output_bytes: 0 }];
  const { d } = setup(t, api);
  await settle(); click(d, '[data-tab="status"]'); await settle();
  assert.equal(d.querySelector("#detail .document-funnels"), null);
  assert.ok(d.querySelector("#detail .queue-panel"));
  assert.doesNotMatch(d.querySelector("#detail").textContent, /Этапы анализа документов|Другие виды анализа/);
  click(d, '[data-llm-retry="42"]'); await settle();
  assert.ok(api.calls.some(call => call.path === "/system/llm-requests/42/retry" && call.method === "POST"));
  click(d, '[data-open-id="processing"]'); await settle();
  assert.equal(d.querySelector("#detail .document-funnels"), null);
  assert.ok(d.querySelector("#detail .queue-panel"));
});

test('LLM error badges open the saved exchange directly and keep retry as a separate action',async t=>{
  const api=createAPI();
  api.data.system.llm_recent=[
    {id:41,outcome:'invalid_response',has_error_exchange:true},
    {id:42,outcome:'timeout',retryable:true,has_error_exchange:true},
    {id:43,outcome:'http_error',has_error_exchange:false},
    {id:44,outcome:'success',has_error_exchange:false},
  ].map(row=>({started_at:'2026-01-01T00:00:00Z',request_type:'message_analysis',model:'synthetic-model',...row}));
  const {d,w}=setup(t,api),opened=[];
  w.open=(...args)=>opened.push(args);
  await settle();click(d,'[data-tab="status"]');await settle();
  const recent=d.querySelector('#detail .llm-metrics');
  assert.equal(recent.querySelector('[data-llm-debug]').previousElementSibling.textContent,'Ошибки LLM');
  assert.doesNotMatch(recent.textContent,/Сохранённый обмен/);
  assert.equal(recent.querySelectorAll('tbody button.tag.error[data-llm-errors]').length,2);
  const formatError=recent.querySelector('[data-llm-errors="41"]');
  assert.equal(formatError.textContent,'Ошибка формата');assert.equal(formatError.title,'Открыть запрос и ответ');
  formatError.click();
  assert.equal(opened[0][0],'/app/chat-debug?errors=1&request_id=41');
  assert.equal(opened[0][1],'secretary-llm-errors');
  click(d,'[data-llm-errors="42"]');
  assert.equal(opened[1][0],'/app/chat-debug?errors=1&request_id=42');
  assert.ok(!api.calls.some(call=>call.path.endsWith('/retry')),'opening an error must not retry analysis');
  click(d,'[data-llm-retry="42"]');await settle();
  assert.ok(api.calls.some(call=>call.path==='/system/llm-requests/42/retry'&&call.method==='POST'));
  assert.equal(recent.querySelectorAll('tbody tr')[2].querySelector('button'),null,'old errors without saved data must not offer an empty viewer');
  assert.equal(recent.querySelectorAll('tbody tr')[3].querySelector('button'),null);
});

test("status force button prevents duplicate requests across live refresh and recovers after errors", async t => {
  const api = createAPI();
  const original = api.handle;
  let release, calls = 0;
  api.handle = async (url, options) => {
    if (String(url).endsWith('/system/processing/force')) {
      calls++;
      return new Promise(resolve => { release = resolve; });
    }
    return original(url, options);
  };
  const {d, sockets} = setup(t, api);
  await settle(); click(d, '[data-tab="status"]'); await settle();
  click(d, '[data-force-llm]'); await settle();
  assert.equal(calls, 1);
  assert.equal(d.querySelector('[data-force-llm]').disabled, true);
  sockets[0].message({type:'status', data:api.data.system});
  click(d, '[data-force-llm]');
  assert.equal(calls, 1);
  release({ok:false,status:503,json:async()=>({detail:'Sample temporary failure'})});
  await settle();
  assert.equal(d.querySelector('[data-force-llm]').disabled, false);
  click(d, '[data-open-id="processing"]'); await settle();
  click(d, '[data-force-llm]'); await settle();
  assert.equal(calls, 2);
  release({ok:true,json:async()=>({released:3})});
  await settle();
  assert.equal(d.querySelector('[data-force-llm]').disabled, false);
  assert.match(d.getElementById('toast').textContent, /Снято задержек: 3/);
});

test('memory tab scopes project records and drops previous detail on switch', async t => {
  const base=createAPI(), original=base.handle;
  const entries={common:{id:'mem-common',title:'Common preference',content:'Concise answers',kind:'preference',status:'ACTIVE',updated_at:new Date().toISOString(),revision:1},project:{id:'mem-project',title:'Project decision',content:'Use sample component',kind:'decision',status:'ACTIVE',project_id:'project-sample',project_name:'Sample project',updated_at:new Date().toISOString(),revision:1}};
  const requests=[];
  base.handle=async (url, options={})=>{
    const u=new URL(url,'http://localhost');
    const reply=body=>Promise.resolve({ok:true,status:200,json:async()=>body});
    if(u.pathname==='/api/v1/admin/tags')return reply([{id:'project-sample',name:'Sample project'}]);
    if(u.pathname==='/api/v1/memory'){requests.push(u.search);return reply({items:[u.searchParams.get('project_id')?entries.project:entries.common],has_more:false,counts:[{status:'ACTIVE',count:1}]});}
    if(u.pathname.startsWith('/api/v1/memory/'))return reply({...Object.values(entries).find(x=>u.pathname.endsWith(x.id)),history:[]});
    return original(url, options);
  };
  const {d,w}=setup(t,base);await settle();
  const tabs=[...d.querySelectorAll('#tabs button')].map(x=>x.dataset.tab);assert.equal(tabs[tabs.indexOf('threads')+1],'memory');
  d.querySelector('[data-tab="memory"]').click();await settle();
  assert.match(d.getElementById('detail').textContent,/Common preference/);
  const select=d.getElementById('memory-project');select.value='project-sample';select.dispatchEvent(new w.Event('change'));await settle();
  assert.match(d.getElementById('detail').textContent,/Project decision/);
  assert.doesNotMatch(d.getElementById('detail').textContent,/Common preference/);
  assert.ok(requests.some(x=>x.includes('project_id=project-sample')));
});

test('project scope is selected explicitly and chat omits invalidated context', async t => {
  const base=createAPI(), original=base.handle;let submitted;
  base.handle=async (url,options={})=>{
    const u=new URL(url,'http://localhost');const reply=body=>({ok:true,status:200,json:async()=>body});
    if(u.pathname==='/api/v1/admin/tags') return reply([{id:'sample-project',name:'Sample project'}]);
    if(u.pathname==='/api/v1/rag/projects/suggest')return reply({items:[{project_id:'sample-project',name:'Sample project',evidence:[{title:'Example guide',content:'Example protocol'}]}]});
    if(u.pathname==='/api/v1/chat/requests' && options.method==='POST') {submitted=JSON.parse(options.body);return reply({id:'new',...submitted,status:'PENDING',created_at:new Date().toISOString()});}
    if(u.pathname==='/api/v1/chat/requests')return reply(u.searchParams.get('scope')==='sample-project'?[{id:'old',query:'Old project question',answer:'Obsolete decision',tag_ids:['sample-project'],context_valid:false,status:'COMPLETED',created_at:'2025-01-01T00:00:00Z'}]:[]);
    return original(url,options);
  };
  const {d,w}=setup(t,base);await settle();click(d,'[data-tab="chat"]');await settle();
  assert.equal(d.getElementById('suggest-project'),null);
  const project=d.getElementById('chat-project');project.value='sample-project';project.dispatchEvent(new w.Event('change'));await settle();
  d.getElementById('message').value='How does the sample protocol work?';
  d.getElementById('chat-form').dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));await settle();
  assert.deepEqual(submitted.tag_ids,['sample-project']);assert.deepEqual(submitted.history,[]);
});

test('space selection keeps the complete chat list and the open conversation',async t=>{
  const api=createAPI(),base=api.handle;
  api.data.chatSessions=[
    {id:'common-chat',title:'Учебный общий чат',tag_ids:[],all_projects:false},
    {id:'project-chat',title:'Учебный чат проекта',tag_ids:['sample-space'],all_projects:false},
    {id:'all-chat',title:'Учебный общий поиск',tag_ids:[],all_projects:true},
  ];
  api.data.chat=[
    {id:'common-row',session_id:'common-chat',query:'Общий разговор',answer:'Общий ответ',status:'COMPLETED',tag_ids:[],all_projects:false,created_at:'2025-01-01T00:00:00Z'},
    {id:'project-row',session_id:'project-chat',query:'Разговор проекта',answer:'Ответ проекта',status:'COMPLETED',tag_ids:['sample-space'],all_projects:false,created_at:'2025-01-02T00:00:00Z'},
  ];
  api.handle=(url,options)=>new URL(url,'http://localhost').pathname==='/api/v1/admin/tags'
    ? Promise.resolve({ok:true,status:200,json:async()=>[{id:'sample-space',name:'Учебное пространство'}]})
    : base(url,options);
  const {d,w}=setup(t,api,'#tab=chat&chat=1&chat_id=common-chat');await settle();
  const chats=d.getElementById('chat-session'),space=d.getElementById('chat-project');
  assert.equal(chats.options.length,3);
  d.getElementById('message').value='Черновик общего разговора';
  for(const value of ['sample-space','*','']){
    space.value=value;space.dispatchEvent(new w.Event('change'));await settle();
    assert.equal(chats.options.length,3);
    assert.equal(chats.value,'common-chat');
    assert.match(d.getElementById('chat-scroll').textContent,/Общий разговор/);
    assert.equal(d.getElementById('message').value,'Черновик общего разговора');
  }
  chats.value='project-chat';chats.dispatchEvent(new w.Event('change'));await settle();
  assert.match(d.getElementById('chat-scroll').textContent,/Разговор проекта/);
  assert.doesNotMatch(d.getElementById('chat-scroll').textContent,/Общий разговор/);
  assert.ok(api.calls.filter(call=>['/chat/sessions','/chat/requests'].includes(call.path)).every(call=>!new URLSearchParams(call.query).has('scope')));
});

test('read-only URL linking preserves punctuation, existing links and editing controls',async t=>{
  const {w,d}=setup(t);await settle();
  const root=d.createElement('section');
  root.innerHTML='<h2></h2><p></p><a href="https://example.test/existing">https://example.test/existing</a><pre><code>https://example.test/code</code></pre><form><textarea>https://example.test/draft</textarea></form><button>https://example.test/action</button>';
  root.querySelector('h2').textContent='Синтетический текст '.repeat(1000)+'https://example.test/title';
  root.querySelector('p').textContent='(https://example.test/a_(b)). www.example.org/path и synthetic@example.org; javascript:alert(1), file:///tmp/example, <img onerror="alert(1)">\nСсылка на эпик: TEAM-10 — https://jira.example.test/jira/browse/TEAM-10';
  const before=root.textContent;w.SecretaryCore.linkifyText(root);w.SecretaryCore.linkifyText(root);
  assert.equal(root.textContent,before);
  assert.ok(root.querySelector('h2 a'));
  assert.equal(root.querySelector('p a').href,'https://example.test/a_(b)');
  assert.ok(root.querySelector('a[href="https://jira.example.test/jira/browse/TEAM-10"]'));
  assert.ok(root.querySelector('a[href="http://www.example.org/path"]'));
  assert.ok(root.querySelector('a[href="mailto:synthetic@example.org"]'));
  assert.equal(root.querySelectorAll('a[href="https://example.test/existing"]').length,1);
  assert.ok(root.querySelector('code a'));
  assert.equal(root.querySelector('textarea a,button a,form a,img,script,a a'),null);
  for(const a of root.querySelectorAll('a'))assert.ok(['http:','https:','mailto:'].includes(new URL(a.href).protocol));
  for(const a of root.querySelectorAll('h2 a,p a,code a')){assert.equal(a.target,'_blank');assert.equal(a.rel,'noopener noreferrer');}
});

test('all textual task detail fields expose their URLs as links',async t=>{
  const api=createAPI(),task=api.data.tasks[0];
  task.title='Синтетическая задача https://example.test/title';
  task.description='Описание https://example.test/description\n\n[Готовая ссылка](https://example.test/markdown)';
  task.evidence='Основание https://example.test/evidence?q=one&next=two.';
  task.ranking_reasons=['План https://example.test/reason'];
  Object.assign(api.data.source,{subject:'Синтетический источник https://example.test/subject',author:'Синтетический автор',participants:[],body:'Документ https://example.test/body'});
  const {d}=setup(t,api);await settle();click(d,'[data-open-id="task1"]');await settle();
  const detail=d.querySelector('#detail');
  for(const suffix of ['title','description','markdown','reason','subject','body'])assert.ok(detail.querySelector(`a[href="https://example.test/${suffix}"]`),suffix);
  assert.ok(detail.querySelector('a[href="https://example.test/evidence?q=one&next=two"]'));
  assert.equal(detail.querySelectorAll('a[href="https://example.test/markdown"]').length,1);
  assert.equal(detail.querySelector('a a'),null);
  click(d,'[data-action="edit-task"]');await settle();
  assert.equal(d.querySelector('#task-edit-form textarea').value,task.description);
  assert.equal(d.querySelector('#task-edit-form a'),null);
});

test('delegation title, recipient, expected result, evidence and history URLs are clickable',async t=>{
  const api=createAPI(),original=api.handle;
  const record={id:'synthetic-delegation',title:'Поручение https://example.test/delegation',description:'Описание https://example.test/delegation-description',expected_result:'Результат https://example.test/result',assignee_name:'Синтетический исполнитель https://example.test/recipient',assignee_email:'synthetic@example.org',status:'ASSIGNED',due_at:null,source_event_id:'event1',evidence:'Основание https://example.test/delegation-evidence',history:[{id:'synthetic-history',new_status:'ASSIGNED',actor:'AI',explanation:'История https://example.test/history',created_at:new Date().toISOString()}]};
  api.handle=async(url,options={})=>{
    const pathname=new URL(url,'http://localhost').pathname;
    if(!pathname.includes('/delegations'))return original(url,options);
    return {ok:true,status:200,json:async()=>structuredClone(pathname.endsWith('/delegations')?{items:[record],has_more:false,recipients:[]}:record)};
  };
  const {d}=setup(t,api);await settle();click(d,'[data-tab="delegations"]');await settle();
  const detail=d.querySelector('#detail');
  for(const suffix of ['delegation','delegation-description','result','recipient','delegation-evidence','history'])assert.ok(detail.querySelector(`a[href="https://example.test/${suffix}"]`),suffix);
  assert.ok(detail.querySelector('a[href="mailto:synthetic@example.org"]'));
});


test("folder monitoring shows document counters instead of empty mail counters", async (t) => {
  const api = createAPI();
  api.data.system.components.push({
    id: "source-folder-sample", label: "Sample folder", component_type: "event_loader",
    status: "BUSY", message: "Документы ожидают индексации", observed_at: "2026-01-01T10:00:00Z", expires_at: null,
    metric_definitions: [{"key": "source_documents", "label": "Документов", "format": "integer", "summary": true}, {"key": "source_documents_indexed", "label": "Проиндексировано", "format": "integer", "summary": true}, {"key": "source_documents_pending", "label": "Ожидают индексации", "format": "integer", "summary": true}, {"key": "source_documents_failed", "label": "Ошибок индексации", "format": "integer", "summary": true}],
    metrics: { source_documents: 12, source_documents_indexed: 8, source_documents_pending: 3, source_documents_failed: 1, source_events: 0 },
  });
  const { d } = setup(t, api);
  await settle();click(d,'[data-tab="status"]');await settle();
  const row = [...d.querySelectorAll("#detail tbody tr")].find(item => item.textContent.includes("Sample folder"));
  assert.ok(row);
  for(const text of ["Документов: 12", "Проиндексировано: 8", "Ожидают индексации: 3", "Ошибок индексации: 1"]) assert.ok(row.textContent.includes(text));
  assert.doesNotMatch(row.textContent, /Нет данных|Записей: 0/);
});


test("source declarations control arbitrary metric labels, order, summary and format safely", async (t) => {
 const api=createAPI();api.data.system.components.push({id:"source-custom",label:"Custom source",component_type:"external_loader",status:"OK",metrics:{custom_rate:75.25,custom_count:8.6,detail_only:42,hidden_value:900},metric_definitions:[
  {key:"custom_count",label:"Custom <b>count</b>",format:"integer",unit:"items",summary:true},
  {key:"custom_rate",label:"Custom rate",format:"percent",summary:true},
  {key:"detail_only",label:"Details only",summary:false},
 ],observed_at:null,expires_at:null});
 const {d}=setup(t,api);await settle();click(d,'[data-tab="status"]');await settle();
 const row=[...d.querySelectorAll("#detail tbody tr")].find(x=>x.textContent.includes("Custom source"));
 assert.ok(row.textContent.includes("Custom <b>count</b>: 9 items"));assert.ok(row.textContent.includes("Custom rate: 75,25%"));
 assert.ok(row.textContent.indexOf("Custom <b>count</b>")<row.textContent.indexOf("Custom rate"));
 assert.doesNotMatch(row.textContent,/Details only|hidden_value/);assert.equal(row.querySelector('b'),null);
 row.querySelector('button').click();await settle();
 assert.ok(d.querySelector('#detail').textContent.includes('Details only'));assert.doesNotMatch(d.querySelector('#detail').textContent,/hidden_value/);
});

test('chat conversations can be created, switched and deleted without mixing messages', async t => {
 const api=createAPI();api.data.chat=[{id:"initial-turn",query:"Initial synthetic question",answer:"Initial synthetic answer",status:"COMPLETED",created_at:"2026-01-01T00:00:00Z",references:[],tag_ids:[],context_valid:true}];const {d,w}=setup(t,api);w.confirm=()=>true;
 await settle();click(d,'[data-tab="chat"]');await settle();
 assert.match(d.getElementById('chat-messages').textContent,/Initial synthetic question/);
 d.getElementById('message').value='Draft for the remaining conversation';d.getElementById('message').dispatchEvent(new w.Event('input'));
 click(d,'#chat-new');await settle();const created=d.getElementById('chat-session').value;
 assert.notEqual(created,'session1');assert.equal(d.querySelectorAll('.chat-turn').length,0);
 d.getElementById('message').value='New conversation question';d.getElementById('chat-form').dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));await settle();
 assert.match(d.getElementById('chat-messages').textContent,/New conversation question/);assert.doesNotMatch(d.getElementById('chat-messages').textContent,/Initial synthetic question/);
 assert.equal(api.data.chat.at(-1).session_id,created);
 d.getElementById('chat-session').value='session1';d.getElementById('chat-session').dispatchEvent(new w.Event('change'));await settle();
 assert.match(d.getElementById('chat-messages').textContent,/Initial synthetic question/);assert.doesNotMatch(d.getElementById('chat-messages').textContent,/New conversation question/);
 d.getElementById('chat-session').value=created;d.getElementById('chat-session').dispatchEvent(new w.Event('change'));await settle();
 click(d,'#chat-delete');await settle();assert.ok(!api.data.chatSessions.some(s=>s.id===created));assert.ok(!api.data.chat.some(row=>row.session_id===created));
 assert.match(d.getElementById('chat-messages').textContent,/Initial synthetic question/);
 assert.equal(d.getElementById('message').value,'Draft for the remaining conversation');
});

test('new conversation locks the composer until creation succeeds or fails',async t=>{
 for(const fail of [false,true]){
  const api=createAPI(),original=api.handle;let finish;
  api.handle=async(url,options={})=>options.method==='POST'&&String(url).endsWith('/chat/sessions')?new Promise(resolve=>finish=()=>resolve(fail?{ok:false,status:503,json:async()=>({detail:'Synthetic creation failure'})}:original(url,options))):original(url,options);
  const {d,w}=setup(t,api);await settle();click(d,'[data-tab="chat"]');await settle();
  const input=d.getElementById('message'),send=d.getElementById('send');
  input.value='Предыдущий вымышленный черновик';input.dispatchEvent(new w.Event('input'));
  const previous=d.getElementById('chat-session').value;
  click(d,'#chat-new');
  assert.equal(input.readOnly,true,'new typing must wait for the destination conversation');
  assert.equal(send.disabled,true,'never send into the previous conversation during the switch');
  await settle();assert.equal(typeof finish,'function');finish();await settle();
  assert.equal(input.readOnly,false);assert.equal(send.disabled,false);
  if(fail){assert.equal(d.getElementById('chat-session').value,previous);assert.equal(input.value,'Предыдущий вымышленный черновик');}
  else{
   assert.notEqual(d.getElementById('chat-session').value,previous);assert.equal(input.value,'');
   input.value='Вопрос нового разговора';input.dispatchEvent(new w.Event('input'));
   d.getElementById('chat-form').dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));await settle();
   assert.equal(api.data.chat.at(-1).session_id,d.getElementById('chat-session').value);
   assert.equal(api.data.chat.at(-1).query,'Вопрос нового разговора');
  }
 }
});

test('failed chat deletion preserves conversation and history',async t=>{
 const api=createAPI();api.data.chat=[{id:"initial-turn",query:"Initial synthetic question",answer:"Initial synthetic answer",status:"COMPLETED",created_at:"2026-01-01T00:00:00Z",references:[],tag_ids:[],context_valid:true}];const original=api.handle;
 api.handle=async(url,options={})=>options.method==='DELETE'&&String(url).includes('/chat/sessions/')?{ok:false,status:503,json:async()=>({detail:'Temporary failure'})}:original(url,options);
 const {d,w}=setup(t,api);w.confirm=()=>true;await settle();click(d,'[data-tab="chat"]');await settle();
 const input=d.getElementById('message');input.value='Synthetic draft preserved after failure';input.dispatchEvent(new w.Event('input'));
 const id=d.getElementById('chat-session').value;click(d,'#chat-delete');await settle();
 assert.equal(d.getElementById('chat-session').value,id);assert.match(d.getElementById('chat-messages').textContent,/Initial synthetic question/);assert.match(d.getElementById('chat-error').textContent,/Temporary failure/);
 assert.equal(input.value,'Synthetic draft preserved after failure');
});

test('deleting the last chat leaves an empty composer instead of restoring its submitted prompt',async t=>{
 const api=createAPI();api.data.chatSessions=[];api.data.chat=[];
 const {d,w}=setup(t,api);w.confirm=()=>true;
 await settle();click(d,'[data-tab="chat"]');await settle();
 const input=d.getElementById('message');
 input.value='Подготовь документ по вымышленному плану';input.dispatchEvent(new w.Event('input'));
 d.getElementById('chat-form').dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));await settle();
 assert.ok(d.getElementById('chat-session').value,'sending creates a conversation');
 assert.equal(input.value,'','submitted prompt is cleared');
 click(d,'#chat-delete');await settle();await settle();
 assert.equal(api.data.chatSessions.length,0);
 assert.equal(input.value,'','deleted conversation must not restore its prompt in a new chat');
 click(d,'[data-tab="tasks"]');await settle();click(d,'[data-tab="chat"]');await settle();
 assert.equal(input.value,'','empty composer remains empty after returning to chat');
});

test('deleting the last chat clears the previous untitled draft after explicit conversation creation',async t=>{
 const api=createAPI();api.data.chatSessions=[];api.data.chat=[];
 const {d,w}=setup(t,api);w.confirm=()=>true;
 await settle();click(d,'[data-tab="chat"]');await settle();
 const input=d.getElementById('message');input.value='Неотправленный вымышленный план';input.dispatchEvent(new w.Event('input'));
 click(d,'#chat-new');await settle();assert.equal(input.value,'');
 click(d,'#chat-delete');await settle();await settle();assert.equal(input.value,'');
});

test('failed sending retains the new conversation draft without resurrecting it after deletion',async t=>{
 const api=createAPI();api.data.chatSessions=[];api.data.chat=[];const original=api.handle;
 api.handle=async(url,options={})=>options.method==='POST'&&String(url).endsWith('/chat/requests')?{ok:false,status:503,json:async()=>({detail:'Synthetic send failure'})}:original(url,options);
 const {d,w}=setup(t,api);w.confirm=()=>true;
 await settle();click(d,'[data-tab="chat"]');await settle();
 const input=d.getElementById('message');input.value='Вымышленный вопрос для повторной отправки';input.dispatchEvent(new w.Event('input'));
 d.getElementById('chat-form').dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));await settle();
 assert.equal(input.value,'Вымышленный вопрос для повторной отправки');assert.ok(d.getElementById('chat-session').value);
 click(d,'#chat-delete');await settle();await settle();assert.equal(input.value,'');
});

test('status renders each configured model as its own selectable component',async t=>{
 const api=createAPI();api.data.system.components.push(...[
  {id:'llm-sample-one',label:'LLM · Local · sample-one',model:'sample-one',connection_id:'sample-one',component_type:'llm',status:'OK',metrics:{latency_ms:5},metric_definitions:[{key:'latency_ms',label:'Задержка API',format:'integer',unit:'мс',summary:true}]},
  {id:'llm-sample-two',label:'LLM · Remote · sample-two',model:'sample-two',connection_id:'sample-two',component_type:'llm',status:'ERROR',message:'LLM недоступен',metrics:{consecutive_failures:3},metric_definitions:[{key:'consecutive_failures',label:'Ошибок подряд',format:'integer',summary:true}]},
 ]);
 const {d}=setup(t,api);await settle();click(d,'[data-tab="status"]');await settle();
 const rows=[...d.querySelectorAll('#detail tbody tr')];assert.ok(rows.some(r=>r.textContent.includes('sample-one')&&r.textContent.includes('5 мс')));assert.ok(rows.some(r=>r.textContent.includes('sample-two')&&r.textContent.includes('Ошибок подряд: 3')));
 const second=rows.find(r=>r.textContent.includes('sample-two'));second.querySelector('button').click();await settle();assert.match(d.querySelector('#detail h2').textContent,/sample-two/);assert.match(d.querySelector('#detail').textContent,/LLM недоступен/);
});

test('status updates provider generation speed live and marks missing or estimated measurements',async t=>{
 const api=createAPI(), definition={key:'avg_tokens_per_second',label:'Средняя скорость (24 ч)',format:'number',unit:'токенов/с',summary:true,show_unknown:true};
 api.data.system.components.push(
  {id:'llm-speed-a',label:'Synthetic speed A',component_type:'llm',status:'OK',metrics:{avg_tokens_per_second:40,avg_tokens_per_second_estimated:1},metric_definitions:[definition]},
  {id:'llm-speed-b',label:'Synthetic speed B',component_type:'llm',status:'OK',metrics:{},metric_definitions:[definition]});
 const {d,sockets}=setup(t,api);await settle();click(d,'[data-tab="status"]');await settle();
 const row=name=>[...d.querySelectorAll('#detail tbody tr')].find(r=>r.textContent.includes(name));
 assert.match(row('Synthetic speed A').textContent,/Средняя скорость \(24 ч\): ≈ 40 токенов\/с/);
 assert.match(row('Synthetic speed B').textContent,/— токенов\/с/);
 const next=structuredClone(api.data.system);next.components.find(c=>c.id==='llm-speed-a').metrics={avg_tokens_per_second:55.5,avg_tokens_per_second_estimated:0};
 sockets.at(-1).message({type:'status',data:next});await settle();
 assert.match(row('Synthetic speed A').textContent,/55,5 токенов\/с/);assert.doesNotMatch(row('Synthetic speed A').textContent,/≈/);
 assert.match(row('Synthetic speed B').textContent,/— токенов\/с/);
 row('Synthetic speed A').querySelector('button').click();await settle();assert.match(d.querySelector('#detail').textContent,/55,5 токенов\/с/);
});

test('chat URL restores selected conversation and conversation drafts stay separate',async t=>{
 const api=createAPI();api.data.chatSessions=[{id:'session1',title:'First synthetic chat',tag_ids:[]},{id:'session2',title:'Second synthetic chat',tag_ids:[]}];
 api.data.chat=[{id:'first',session_id:'session1',query:'First conversation question',answer:'First answer',status:'COMPLETED',created_at:'2026-01-01T00:00:00Z',references:[],tag_ids:[]},{id:'second',session_id:'session2',query:'Second conversation question',answer:'Second answer',status:'COMPLETED',created_at:'2026-01-02T00:00:00Z',references:[],tag_ids:[]}];
 const {d,w}=setup(t,api,'#chat=1&chat_id=session2');await settle();
 assert.equal(d.getElementById('chat-session').value,'session2');assert.match(d.getElementById('chat-messages').textContent,/Second conversation question/);assert.doesNotMatch(d.getElementById('chat-messages').textContent,/First conversation question/);
 const input=d.getElementById('message');input.value='Draft for second chat';input.dispatchEvent(new w.Event('input'));
 const select=d.getElementById('chat-session');select.value='session1';select.dispatchEvent(new w.Event('change'));await settle();assert.equal(input.value,'');input.value='Draft for first chat';input.dispatchEvent(new w.Event('input'));
 select.value='session2';select.dispatchEvent(new w.Event('change'));await settle();assert.equal(input.value,'Draft for second chat');
});

test('composer keeps the question box in the wide grid column',()=>{
 const css=fs.readFileSync(path.join(root,'assets','app.css'),'utf8');
 const blocks=css.match(/\.chat-quick-replies[^{]*\{[^}]*\}/g)||[];
 assert.ok(blocks.some(b=>/grid-column:\s*1\s*\/\s*-1/.test(b)),'answer choices span the full composer row');
 assert.ok(blocks.some(b=>/:empty/.test(b)&&/display:\s*none/.test(b)),'empty choices reserve no row');
 assert.ok(/#send\s*\{[^}]*justify-self:\s*end/.test(css),'send button stays compact at the right edge instead of stretching to the suggest-button column width');
});

test('failed first list load shows a failure placeholder, not an eternal loading state',async t=>{
 const api=createAPI();const original=api.handle;let fail=true;
 api.handle=async(url,options={})=>fail&&String(url).includes('/tasks?')?{ok:false,status:500,json:async()=>({detail:'db unavailable'})}:original(url,options);
 const {d}=setup(t,api);await settle();
 assert.match(d.getElementById('list').textContent,/Не удалось загрузить\./);
 assert.match(d.getElementById('list-error').textContent,/db unavailable/);
 assert.doesNotMatch(d.getElementById('list-error').textContent,/Ранее загруженные данные сохранены/);
 fail=false;d.querySelector('#list-error [data-retry="list"]').click();await settle();
 assert.doesNotMatch(d.getElementById('list').textContent,/Не удалось загрузить\./);
 assert.doesNotMatch(d.getElementById('list').textContent,/Загрузка…/);
 assert.ok(d.getElementById('list').textContent.trim().length>0);
});

test('adapter monitoring has authorization only and workflow has MR counters', async t => {
  const api=createAPI();
  api.data.system.components.push({id:'plugin-adapter',label:'Synthetic adapter',component_type:'adapter',status:'OK',message:'Авторизация действительна',metrics:{},metric_definitions:[],observed_at:null,expires_at:null},
    {id:'plugin-review',label:'Synthetic review',component_type:'workflow',status:'OK',message:'Ревью изменений кода',metrics:{workflow_changes:1,workflow_completed:0,workflow_failed:1},metric_definitions:[{key:'workflow_changes',label:'MR передано на анализ',format:'integer',summary:true},{key:'workflow_completed',label:'MR проанализировано',format:'integer',summary:true},{key:'workflow_failed',label:'Ошибок анализа',format:'integer',summary:true}],observed_at:null,expires_at:null});
  const {d}=setup(t,api);await settle();click(d,'[data-tab="status"]');await settle();
  assert.match(d.querySelector('#detail h2').textContent,/Система работает штатно/);
  const rows=[...d.querySelectorAll('#detail tbody tr')];
  const adapter=rows.find(r=>r.textContent.includes('Synthetic adapter'));
  assert.match(adapter.textContent,/Авторизация действительна/);
  assert.doesNotMatch(adapter.textContent,/Записей|Задач|Нет данных/);
  const review=rows.find(r=>r.textContent.includes('Synthetic review'));
  assert.match(review.textContent,/MR передано на анализ: 1/);
  assert.match(review.textContent,/MR проанализировано: 0/);
  assert.match(review.textContent,/Ошибок анализа: 1/);
  assert.doesNotMatch(review.textContent,/Записей|Задач|Нет данных/);
  adapter.querySelector('button').click();await settle();
  assert.match(d.querySelector('#detail').textContent,/Авторизация действительна/);
  assert.doesNotMatch(d.querySelector('#detail').textContent,/Показатели/);
});

test('failed source event can be retried once from its detail', async t => {
 const api=createAPI();api.data.source.analysis_state='FAILED';let retries=0;
 const original=api.handle;
 api.handle=async (url,options={})=>{
  if(String(url).endsWith('/events/event1/analyze') && options.method==='POST') {
   retries++;api.data.source.analysis_state='PENDING';return {ok:true,json:async()=>api.data.source};
  }
  return original(url,options);
 };
 const {d}=setup(t,api,'#tab=threads&kind=event&id=event1');await settle();
 click(d,'[data-action="reanalyze-event"]');await settle();
 assert.equal(retries,1);
 assert.equal(d.querySelector('[data-action="reanalyze-event"]'),null);
});

test("Review groups objects, escapes mail and submits an explicit decision", async (t) => {
  const api = createAPI(), base = api.handle;
  const item = {id:"review-1",kind:"review",category:"mail",title:"Synthetic mail",status:"PENDING",created_at:"2026-01-01T10:00:00Z",payload:{subject:"Synthetic subject",recipients:["recipient@example.test"],body:"<script>danger()</script>"}};
  const decisions=[];
  api.handle=async (url,options={})=>{
    const u=new URL(url,"http://localhost");
    let body;
    if(u.pathname==="/api/v1/review") body={items:item.status==="PENDING"?[item]:[],has_more:false};
    else if(u.pathname==="/api/v1/review/review-1/decision") { decisions.push(JSON.parse(options.body));item.status=decisions.at(-1).status;body=item; }
    else if(u.pathname==="/api/v1/review/review-1") body=item;
    else return base(url,options);
    return {ok:true,status:200,json:async()=>structuredClone(body)};
  };
  const {d}=setup(t,api,"#tab=review");await settle();
  assert.match(d.querySelector("#list").textContent,/Исходящие письма/);
  click(d,'[data-open-id="review-1"]');await settle();
  assert.match(d.querySelector("#detail").textContent,/recipient@example.test/);
  assert.equal(d.querySelector("#detail script"),null);
  assert.equal(decisions.length,0);
  click(d,'[data-review-decision="APPROVED"]');await settle();
  assert.deepEqual(decisions,[{status:"APPROVED"}]);
  assert.equal(d.querySelector('[data-review-decision]'),null);
});

test("token usage shows recent counts, period totals and independent breakdowns", async t => {
  const api=createAPI();
  const row=(input,output,overrides={})=>({requests:2,counted_requests:2,input_tokens:input,output_tokens:output,estimated_requests:0,input_estimated_requests:0,output_estimated_requests:0,...overrides});
  const period=(input,output)=>({since:new Date().toISOString(),total:row(input,output),by_request_type:[row(input,output,{request_type:'message_analysis'})],by_connection:[row(input,output,{connection_id:'sample',connection_label:'Synthetic <connection>'})]});
  api.data.system.llm_token_usage={request_types:{message_analysis:'Анализ сообщения'},periods:{day:period(100,20),week:period(700,140),month:period(3000,600)}};
  api.data.system.llm_recent=[{id:1,started_at:new Date().toISOString(),request_type:'message_analysis',model:'sample',subject:'Synthetic message',outcome:'success',input_tokens:100,output_tokens:20,input_tokens_estimated:false,output_tokens_estimated:true}];
  const {d}=setup(t,api);await settle();click(d,'[data-tab="status"]');await settle();
  let section=d.querySelector('.llm-token-usage');
  assert.match(section.textContent,/Потребление токенов/);
  assert.match(section.textContent,/Входные токены100/);
  assert.match(section.textContent,/Всего токенов120/);
  assert.match(section.textContent,/По виду запроса/);
  assert.match(section.textContent,/Анализ сообщения/);
  assert.match(section.textContent,/Synthetic <connection>/);
  assert.equal(section.querySelector('connection'),null);
  const recent=d.querySelector('.llm-metrics');
  assert.match(recent.textContent,/Передано токенов/);assert.match(recent.textContent,/Получено токенов/);
  assert.match(recent.textContent,/≈ 20/);
  assert.ok(![...recent.querySelectorAll("th")].some(h=>["Вход","Выход"].includes(h.textContent)));
  assert.ok(!d.querySelector("#detail").textContent.includes("Вход / выход, КиБ"));
  click(d,'[data-token-period="week"]');await settle();section=d.querySelector('.llm-token-usage');
  assert.match(section.textContent,/Входные токены700/);assert.match(section.textContent,/Всего токенов840/);
  assert.equal(section.querySelector('[data-token-period="week"]').getAttribute('aria-pressed'),'true');
  click(d,'[data-token-period="month"]');await settle();section=d.querySelector('.llm-token-usage');
  assert.match(section.textContent,/Выходные токены600/);
  assert.equal(section.querySelector('[data-token-period="month"]').getAttribute('aria-pressed'),'true');
});

test("token statistics distinguish unknown historical values from zero and estimates",async t=>{
 const api=createAPI();
 const unknown={requests:3,counted_requests:0,input_tokens:0,output_tokens:0,estimated_requests:0};
 api.data.system.llm_token_usage={periods:{day:{total:unknown,by_request_type:[{...unknown,request_type:'legacy'}],by_connection:[]}},request_types:{}};
 api.data.system.llm_recent=[{id:1,started_at:new Date().toISOString(),request_type:'legacy',outcome:'success',input_bytes:1200,output_bytes:300,input_tokens:null,output_tokens:null}];
 const {d}=setup(t,api);await settle();click(d,'[data-tab="status"]');await settle();
 const section=d.querySelector('.llm-token-usage');
 assert.match(section.textContent,/Входные токены—/);assert.match(section.textContent,/Без счётчиков3/);
 const headers=[...d.querySelectorAll('.llm-metrics thead th')].map(v=>v.textContent);
 const cells=d.querySelector('.llm-metrics tbody tr').children;
 assert.equal(cells[headers.indexOf('Передано токенов')].textContent,'—');
 assert.equal(cells[headers.indexOf('Получено токенов')].textContent,'—');
});

test("terminal progress reaches 100 percent while showing final errors separately",async t=>{
 const {d,api,sockets}=setup(t);await settle();click(d,'[data-tab="status"]');await settle();
 const snapshot=structuredClone(api.data.system);const processing=snapshot.components.find(c=>c.id==='processing');
 processing.metrics={events_total:61,events_completed:56,events_excluded:3,events_failed:2,events_finished:61,events_pending:0,events_processing:0};
 sockets[0].message({type:'status',data:snapshot});
 assert.match(d.querySelector('.queue-panel').textContent,/Завершено 61 из 61/);
 assert.match(d.querySelector('.queue-progress-label').textContent,/100%/);
 assert.equal(d.querySelector('.queue-progress').value,61);
 assert.equal(d.querySelector('.queue-errors strong').textContent,'2');
 assert.equal(d.querySelector('.queue-done strong').textContent,'56');
 processing.metrics.events_finished=60;processing.metrics.events_failed=1;processing.metrics.events_pending=1;
 sockets[0].message({type:'status',data:snapshot});
 assert.equal(d.querySelector('.queue-progress').value,60);
 assert.equal(d.querySelector('.queue-errors strong').textContent,'1');
 assert.match(d.querySelector('.queue-progress-label').textContent,/Завершено 60 из 61/);
});

test('live LLM counters and progress phases update from status snapshots',async t=>{
 const api=createAPI();
 api.data.system.llm_recent=[{id:99,started_at:new Date().toISOString(),request_type:'message_analysis',model:'synthetic-model',outcome:'pending',phase:'running',input_tokens:100,output_tokens:0,input_tokens_estimated:true,output_tokens_estimated:true}];
 const {d,sockets}=setup(t,api);await settle();click(d,'[data-tab="status"]');await settle();
 const recent=()=>d.querySelector('#detail .llm-metrics');
 assert.match(recent().textContent,/Передано токенов/);assert.match(recent().textContent,/Получено токенов/);
 assert.match(recent().textContent,/Ожидание ответа модели/);
 assert.equal(recent().querySelector('tbody tr').cells[4].textContent,'≈ 100');
 Object.assign(api.data.system.llm_recent[0],{output_tokens:25});
 sockets[0].message({type:'status',data:api.data.system});await settle();
 assert.match(recent().textContent,/Получение ответа/);assert.equal(recent().querySelector('tbody tr').cells[5].textContent,'≈ 25');
 Object.assign(api.data.system.llm_recent[0],{outcome:'success',input_tokens:110,output_tokens:27,input_tokens_estimated:false,output_tokens_estimated:false});
 sockets[0].message({type:'status',data:api.data.system});await settle();
 assert.equal(recent().querySelector('tbody tr').cells[4].textContent,'110');assert.equal(recent().querySelector('tbody tr').cells[5].textContent,'27');assert.doesNotMatch(recent().textContent,/Получение ответа/);
 api.data.system.llm_recent[0].outcome='context_limit';sockets[0].message({type:'status',data:api.data.system});await settle();assert.match(recent().textContent,/Лимит контекста/);
 api.data.system.llm_recent[0].outcome='provider_error';sockets[0].message({type:'status',data:api.data.system});await settle();assert.match(recent().textContent,/Ошибка движка модели/);
});

test("meeting result workflow action appears in the toolbar and refreshes after publication", async (t) => {
  const api = createAPI();
  const fallback = api.handle;
  let published = false;
  const action = {id: "synthetic-result-action", workflow_id: "synthetic-process", label: "Synthetic result action"};
  api.handle = async (url, options = {}) => {
    const u = new URL(url, "http://localhost");
    if (u.pathname === "/api/v1/workflow-actions") {
      assert.equal(u.searchParams.get("object_type"), "result");
      assert.equal(u.searchParams.get("object_id"), "result1");
      return {ok:true, status:200, json:async () => ({items:published ? [action] : [], revision:api.data.results[0].updated_at || null})};
    }
    if (u.pathname === "/api/v1/workflow-actions/synthetic-process/synthetic-result-action") {
      api.calls.push({path:u.pathname, method:options.method, body:JSON.parse(options.body)});
      return {ok:true,status:202,json:async () => ({id:"synthetic-run",state:"PENDING"})};
    }
    return fallback(url,options);
  };
  const {d,w,sockets} = setup(t,api);
  await settle();click(d,'[data-tab="results"]');await settle();click(d,'[data-open-id="result1"]');await settle();
  assert.equal(d.querySelector('[data-workflow-action]'),null);
  published = true;
  sockets[0].message({type:"changed",topics:["workflows"]});
  await new Promise(resolve => setTimeout(resolve,350));await settle();
  const buttonSelector='[data-workflow-action="synthetic-result-action"]';
  const assertToolbar = () => {
    const title=d.querySelector('#detail h2');
    assert.ok(title.nextElementSibling.querySelector(buttonSelector),"process action is missing beside native toolbar buttons");
    assert.equal(d.querySelectorAll(buttonSelector).length,1,"process action rendered twice");
  };
  assertToolbar();
  click(d,'[data-action="edit-result"]');
  assert.equal(d.querySelector(buttonSelector),null);
  click(d,'[data-action="cancel-result-edit"]');await settle();assertToolbar();
  click(d,'[data-action="edit-result"]');
  d.querySelector('#result-edit-summary').value="Synthetic amended result";
  d.querySelector('#result-edit-form').dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));
  await settle();assertToolbar();
  click(d,buttonSelector);await settle();
  const request=api.calls.find(call=>call.path==="/api/v1/workflow-actions/synthetic-process/synthetic-result-action");
  assert.equal(request.body.object_type,"result");assert.equal(request.body.object_id,"result1");
  published=false;
  sockets[0].message({type:"changed",topics:["workflows"]});
  await new Promise(resolve=>setTimeout(resolve,350));await settle();
  assert.equal(d.querySelector(buttonSelector),null,"disabled action stayed on the unchanged object");
});

test('automatic task without a message is not described as manually created', async t => {
  const api = createAPI();
  api.data.source = null;
  api.data.tasks[0].manually_created = false;
  const {d} = setup(t, api);
  await settle();
  click(d, '[data-open-id="task1"]');
  await settle();
  assert.match(d.querySelector('#detail').textContent, /Исходное сообщение отсутствует/);
  assert.doesNotMatch(d.querySelector('#detail').textContent, /Создана вручную/);
});

test('calendar approval shows local meeting details and invitation mode without editable system fields',async t=>{
 const api=createAPI(),base=api.handle,decisions=[];
 const item={id:'calendar-review',kind:'review',category:'other',title:'Подтвердите действие: Создать событие и календарные приглашения',status:'PENDING',revision:1,payload:{source_id:'private-source-id',calendar_id:'private-calendar-id'},fields:[
  {path:['proposed_calendar_event','subject'],label:'Тема',type:'text',value:'Вымышленное обсуждение',editable:false},
  {path:['proposed_calendar_event','start'],label:'Начало встречи',type:'datetime',value:'2026-11-05T12:30:00Z',editable:false},
  {path:['proposed_calendar_event','end'],label:'Окончание встречи',type:'datetime',value:'2026-11-05T13:00:00Z',editable:false},
  {path:['proposed_calendar_event','timezone'],label:'Часовой пояс',type:'text',value:'Europe/Moscow',editable:false},
  {path:['proposed_calendar_event','attendees'],label:'Участники',type:'recipients',value:['first@example.test','second@example.test'],editable:false},
  {path:['proposed_calendar_event','location'],label:'Место или ссылка',type:'text',value:'https://conference.example.test/meeting',editable:false},
  {path:['proposed_calendar_event','send_invitations'],label:'Отправить приглашения',type:'boolean',value:false,editable:false},
  {path:['proposed_calendar_event','draft_only'],label:'Сохранить встречу без отправки',type:'boolean',value:true,editable:false},
  {path:['proposed_calendar_event','allow_conflicts'],label:'Разрешён конфликт занятости',type:'boolean',value:true,editable:false}
 ]};
 api.handle=async(url,options={})=>{const u=new URL(url,'http://localhost');let body;
  if(u.pathname==='/api/v1/review')body={items:[item],has_more:false};
  else if(u.pathname==='/api/v1/review/calendar-review')body=item;
  else if(u.pathname==='/api/v1/review/calendar-review/decision'){decisions.push(JSON.parse(options.body));item.status='APPROVED';body=item;}
  else return base(url,options);
  return {ok:true,status:200,json:async()=>structuredClone(body)};
 };
 const {d}=setup(t,api,'#tab=review');await settle();click(d,'[data-open-id="calendar-review"]');await settle();
 const detail=d.querySelector('#detail'),section=label=>[...detail.querySelectorAll('.review-field')].find(node=>node.querySelector('h3').textContent===label);
 for(const text of ['Вымышленное обсуждение','15:30','16:00','Europe/Moscow','first@example.test','second@example.test','https://conference.example.test/meeting'])assert.ok(detail.textContent.includes(text),text);
 assert.equal(section('Отправить приглашения').querySelector('.review-value').textContent,'Нет');
 assert.equal(section('Сохранить встречу без отправки').querySelector('.review-value').textContent,'Да');
 assert.equal(section('Разрешён конфликт занятости').querySelector('.review-value').textContent,'Да');
 assert.equal(detail.querySelector('[data-review-field],.review-content pre'),null);assert.doesNotMatch(detail.textContent,/private-source-id|private-calendar-id|true|false/);
 click(d,'[data-review-decision="APPROVED"]');await settle();assert.deepEqual(decisions,[{status:'APPROVED',revision:1}]);
});

test('review displays semantic fields and autosaves a popup edit before approval',async t=>{
 const api=createAPI(),base=api.handle,writes=[],decisions=[];
 const item={source:{kind:'event',id:'event1',title:'Synthetic source message'},id:'semantic-review',kind:'review',category:'task',title:'Проверить вымышленный каталог',status:'PENDING',revision:1,workflow_run_id:'run1',created_at:"2026-01-01T10:00:00Z",payload:{task:{id:'secret-task-id',title:'Проверить вымышленный каталог',confidence:0.6,analysis_model:'technical-model',created_at:'2026-01-01',description:'**Сверить** записи.'}},fields:[
  {path:['task','title'],label:'Название',type:'text',value:'Проверить вымышленный каталог',editable:true},
  {path:['task','description'],label:'Описание',type:'multiline',value:'**Сверить** записи.',editable:true},
  {path:['task','evidence'],label:'Основание',type:'multiline',value:'Вымышленное поручение из письма.',editable:false}
 ]};
 api.handle=async(url,options={})=>{const u=new URL(url,'http://localhost');let body;
  if(u.pathname==='/api/v1/review')body={items:[item],has_more:false};
  else if(u.pathname==='/api/v1/review/semantic-review/field'){const b=JSON.parse(options.body);writes.push(b);item.revision++;item.fields[1].value=b.value;body=item;}
  else if(u.pathname==='/api/v1/review/semantic-review/decision'){decisions.push(JSON.parse(options.body));item.status='APPROVED';item.fields.forEach(f=>f.editable=false);body=item;}
  else if(u.pathname==='/api/v1/review/semantic-review')body=item;else return base(url,options);
  return {ok:true,status:200,json:async()=>structuredClone(body)};
 };
 const {w,d}=setup(t,api,'#tab=review');await settle();click(d,'[data-open-id="semantic-review"]');await settle();
 const detail=d.querySelector('#detail');
 assert.equal(detail.querySelector('.review-source [data-open-id="event1"]').textContent,'Synthetic source message');
 assert.equal(detail.querySelector('.review-content').querySelector('textarea, pre'),null);
 assert.equal(detail.querySelector('.object-chat details').open,false);
 assert.ok(detail.querySelector('.review-value strong'));
 assert.doesNotMatch(detail.textContent,/secret-task-id|confidence|technical-model|Сохранение контекста|Подтверждение разрешает/);
 assert.equal(detail.querySelector('[data-review-decision="APPROVED"]').textContent,'Подтвердить');
 assert.equal(detail.querySelector('[data-review-decision="REJECTED"]').textContent,'Отклонить');
 click(d,'[data-review-field="1"]');assert.equal(d.querySelector('#review-field-dialog').open,true);
 const input=d.querySelector('#review-field-input');input.value='Обновлённое содержимое';input.dispatchEvent(new w.Event('input',{bubbles:true}));
 await new Promise(resolve=>setTimeout(resolve,500));assert.equal(writes.length,1,'The edit must autosave without closing the popup');
 click(d,'#review-field-done');await settle();await settle();
 assert.equal(writes.length,1);assert.deepEqual(writes[0],{path:['task','description'],value:'Обновлённое содержимое',revision:1});
 assert.equal(d.querySelector('#review-field-dialog').open,false);assert.match(detail.textContent,/Обновлённое содержимое/);
 assert.equal(decisions.length,0);
 click(d,'[data-review-decision="APPROVED"]');await settle();assert.deepEqual(decisions,[{status:'APPROVED',revision:2}]);
 const reviewHash=w.location.hash;d.querySelector('#detail').scrollTop=185;d.querySelector('#list-scroll').scrollTop=70;
 click(d,'.review-source [data-open-id="event1"]');await settle();assert.match(w.location.hash,/event1/);
 assert.equal(d.querySelector('[data-detail-back]').textContent,'← Назад');
 click(d,'[data-detail-back]');await settle();await settle();assert.equal(w.location.hash,reviewHash);
 assert.equal(d.querySelector('#detail').scrollTop,185);assert.equal(d.querySelector('#list-scroll').scrollTop,70);
 assert.ok(d.querySelector('.review-source'));assert.equal(d.querySelector('[data-detail-back]'),null);
});

test('review popup preserves unsaved content after a conflict and does not approve',async t=>{
 const api=createAPI(),base=api.handle;let writes=0,decisions=0;
 const item={id:'conflict-review',kind:'review',category:'other',title:'Вымышленное содержимое',status:'PENDING',revision:3,created_at:"2026-01-01T10:00:00Z",fields:[{path:['summary'],label:'Резюме',type:'multiline',value:'Исходное резюме',editable:true}]};
 api.handle=async(url,options={})=>{const u=new URL(url,'http://localhost');let body;
  if(u.pathname==='/api/v1/review')body={items:[item],has_more:false};
  else if(u.pathname.endsWith('/field')){writes++;return {ok:false,status:409,json:async()=>({detail:'Содержимое изменилось в другом окне'})};}
  else if(u.pathname.endsWith('/decision')){decisions++;body=item;}
  else if(u.pathname==='/api/v1/review/conflict-review')body=item;else return base(url,options);
  return {ok:true,status:200,json:async()=>structuredClone(body)};
 };
 const {w,d}=setup(t,api,'#tab=review');await settle();click(d,'[data-open-id="conflict-review"]');await settle();
 click(d,'[data-review-field="0"]');const input=d.querySelector('#review-field-input');input.value='Несохранённая правка';input.dispatchEvent(new w.Event('input',{bubbles:true}));
 click(d,'#review-field-done');await settle();assert.equal(writes,1);assert.equal(decisions,0);
 assert.equal(d.querySelector('#review-field-dialog').open,true);assert.equal(input.value,'Несохранённая правка');assert.match(d.querySelector('#review-field-error').textContent,/другом окне/);
 assert.equal(d.querySelector('[data-review-decision="APPROVED"]').disabled,true);
 click(d,'#review-field-discard');await settle();assert.equal(d.querySelector('#review-field-dialog').open,false);
 assert.equal(d.querySelector('[data-review-decision="APPROVED"]').disabled,false);
});


test('review displays an optional external source link and hides absent sources',async t=>{
 const api=createAPI(),base=api.handle;
 const item={id:'source-review',kind:'review',category:'other',title:'Synthetic proposal',status:'PENDING',revision:1,fields:[],source:{url:'https://source.example.test/messages/42'}};
 api.handle=async(url,options={})=>{const u=new URL(url,'http://localhost');let body;
  if(u.pathname==='/api/v1/review')body={items:[item],has_more:false};
  else if(u.pathname==='/api/v1/review/source-review')body=item;else return base(url,options);
  return {ok:true,status:200,json:async()=>structuredClone(body)};
 };
 const {d}=setup(t,api,'#tab=review');await settle();click(d,'[data-open-id="source-review"]');await settle();
 const a=d.querySelector('.review-source a');assert.equal(a.href,item.source.url);assert.equal(a.target,'_blank');assert.match(a.rel,/noopener/);
 item.source=null;click(d,'[data-open-id="source-review"]');await settle();assert.equal(d.querySelector('.review-source'),null);
});


test('direct source message has no back button to an unrelated page',async t=>{
 const {d}=setup(t,createAPI(),'#tab=tasks&kind=event&id=event1');await settle();
 assert.equal(d.querySelector('[data-detail-back]'),null);
 assert.match(d.querySelector('#detail').textContent,/Исходное сообщение/);
});


test('status pauses and resumes processing with server-confirmed state', async t => {
  const api=createAPI(), {d,w,sockets}=setup(t,api);
  await settle(); click(d,'[data-tab="status"]'); await settle();
  assert.equal(d.querySelector('[data-processing-pause]').textContent,'Приостановить обработку');
  click(d,'[data-processing-pause]'); await settle();
  assert.equal(api.data.system.components.find(c=>c.id==='processing').metrics.paused,1);
  assert.equal(d.querySelector('[data-processing-pause]').textContent,'Возобновить обработку');
  assert.equal(d.querySelector('[data-force-llm]').disabled,true);
  sockets[0].message({type:'status',data:api.data.system});await settle();
  assert.match(d.getElementById('detail').textContent,/Новые фоновые запросы к LLM не запускаются/);
  click(d,'[data-processing-pause]');await settle();
  assert.equal(api.data.system.components.find(c=>c.id==='processing').metrics.paused,0);
  assert.equal(d.querySelector('[data-force-llm]').disabled,false);
});

test('chat conversation displays one summary without topic chains or change histories',async t=>{
 const api=createAPI(),thread=api.data.threads[0];
 thread.summary='Единое резюме вымышленной переписки.';
 thread.topic_summary_status='READY';thread.topic_summary_version='chat-summary-v1:synthetic-snapshot';
 thread.topics=[{title:'Legacy topic',current_state:'Legacy state',decisions:[],open_questions:[],next_steps:[]}];
 thread.topic_changes=[{topic:'Legacy topic',text:'Legacy change',event_id:'event1'}];
 const {d}=setup(t,api,'#tab=threads&kind=thread&id=thread1');await settle();
 const text=d.querySelector('#detail').textContent;
 assert.match(text,/Единое резюме вымышленной переписки/);
 assert.equal(d.querySelectorAll('.thread-topic').length,0);
 assert.doesNotMatch(text,/Темы переписки|История изменений|Другие изменения|Legacy/);
 assert.match(text,/Сообщения/);
});

test('MTS chat summary renders Markdown topic headings and lists',async t=>{
 const api=createAPI(),thread=api.data.threads[0];
 thread.summary='Общий итог демо-чата.\n\n## Каталог\n\n- Убрать DEMO-42.\n- Срок не согласован.\n\n## Ошибки стенда\n\n- Ошибки 503; причина уточняется.';
 thread.topic_summary_status='READY';thread.topic_summary_version='chat-summary-v1:synthetic-format';
 const {d}=setup(t,api,'#tab=threads&kind=thread&id=thread1');await settle();
 assert.ok([...d.querySelectorAll('#detail h2')].some(h=>h.textContent==='Каталог'));
 assert.ok([...d.querySelectorAll('#detail h2')].some(h=>h.textContent==='Ошибки стенда'));
 assert.equal([...d.querySelectorAll('#detail li')].filter(li=>/DEMO-42|Срок не согласован|Ошибки 503/.test(li.textContent)).length,3);
 assert.doesNotMatch(d.querySelector('#detail').textContent,/## Каталог/);
});

test('chat action sources expose every cited message without rendering source HTML',async t=>{
 const api=createAPI();api.data.tasks[0].source_messages=[
  {event_id:'event1',message_id:'synthetic-m1',author:'Вымышленный отправитель',occurred_at:'2026-10-20T10:00:00Z',evidence:'Первая вымышленная цитата <img src=x onerror=alert(1)>'},
  {event_id:'event2',message_id:'synthetic-m2',author:'Вымышленный собеседник',occurred_at:'2026-10-20T10:01:00Z',evidence:'Вторая вымышленная цитата'}
 ];
 const {d}=setup(t,api,'#tab=tasks&kind=task&id=task1');await settle();
 const detail=d.querySelector('#detail');
 assert.match(detail.textContent,/Первоисточники/);assert.match(detail.textContent,/Первая вымышленная цитата/);assert.match(detail.textContent,/Вторая вымышленная цитата/);
 assert.equal(detail.querySelector('.source img'),null);
 const links=[...detail.querySelectorAll('button[data-open-id]')].filter(button=>button.textContent==='Открыть сообщение');
 assert.deepEqual(links.map(button=>button.dataset.openId),['event1','event2']);links[0].click();await settle();
 assert.ok(api.calls.some(call=>call.path==='/events/event1'&&call.method==='GET'));
});


test('watchdog status shows worker progress and updates recovery live',async t=>{
 const api=createAPI();api.data.system.components.push({id:'worker-watchdog',label:'Контроль обработчиков и очереди',component_type:'worker',status:'OK',message:'Контроль обработки работает',metrics:{recoveries:2},metric_definitions:[{key:'recoveries',label:'Восстановлено заданий и циклов',format:'integer',summary:true}],workers:[{name:'workflow-0',phase:'llm_running',progress_age_seconds:2},{name:'events-0',phase:'idle',progress_age_seconds:4}]});
 const {d,sockets}=setup(t,api);await settle();click(d,'[data-tab="status"]');await settle();
 const row=[...d.querySelectorAll('#detail tbody tr')].find(r=>r.textContent.includes('Контроль обработчиков и очереди'));
 assert.match(row.textContent,/Восстановлено заданий и циклов: 2/);row.querySelector('button').click();await settle();
 assert.match(d.querySelector('#detail').textContent,/workflow-0.*Ответ LLM.*2/);
 assert.match(d.querySelector('#detail').textContent,/events-0.*Свободен.*4/);
 const next=structuredClone(api.data.system),comp=next.components.find(c=>c.id==='worker-watchdog');
 comp.status='BUSY';comp.message='Watchdog восстанавливает обработку';comp.metrics.recoveries=3;comp.workers[0].phase='cancelling';
 sockets.at(-1).message({type:'status',data:next});await settle();
 assert.match(d.querySelector('#detail').textContent,/Watchdog восстанавливает обработку/);
 assert.match(d.querySelector('#detail').textContent,/workflow-0.*Восстановление/);
 assert.doesNotMatch(d.querySelector('#detail').innerHTML,/<script>/);
});

test('chat distinguishes waiting for a provider slot from intent classification in every UI language',async t=>{
 for(const [language,message] of [['ru','Ожидаю свободный слот LLM'],['en','Waiting for a free LLM slot'],['zh','正在等待可用的 LLM 槽位']]){
  await t.test(language,async t=>{
   const {w,d,api,chatStreams}=setup(t,createAPI(),'',language,{chatStreams:true});await settle();
   click(d,'[data-tab="chat"]');await settle();d.querySelector('#message').value='Synthetic question';
   d.querySelector('#chat-form').dispatchEvent(new w.Event('submit',{cancelable:true}));await settle();
   const row=api.data.chat.at(-1),stream=chatStreams.at(-1);
   stream.message({type:'chat_update',id:row.id,status:'PROCESSING',stage:'waiting_llm',message:'Ожидаю свободный слот LLM',sources:[],partial_answer:''});
   assert.equal(d.querySelector("#chat-status .chat-progress-title").textContent,message);
   stream.message({type:'chat_update',id:row.id,status:'PROCESSING',stage:'intent',message:'Synthetic intent classification',sources:[],partial_answer:''});
   assert.equal(d.querySelector("#chat-status .chat-progress-title").textContent,'Synthetic intent classification');
   stream.message({type:'chat_update',id:row.id,status:'COMPLETED',stage:'complete',answer:'Synthetic answer',sources:[],references:[]});
   assert.equal(d.querySelector(`[data-request-id="${row.id}"] .chat-progress`),null);
   await settle();
  });
 }
});

test('review offers choices, escapes labels and sends only selected IDs',async t=>{
 const api=createAPI(),base=api.handle,decisions=[];
 const item={id:'choice-review',kind:'review',category:'other',title:'Synthetic calendar choice',status:'PENDING',revision:1,fields:[],choice:{mode:'single',options:[{id:'a',label:'Synthetic A <img src=x>',value:{calendar_id:'a'}},{id:'b',label:'Synthetic B',description:'Another calendar',value:{calendar_id:'b'}}],allow_text:false}};
 api.handle=async(url,options={})=>{const u=new URL(url,'http://localhost');let body;
 if(u.pathname==='/api/v1/review')body={items:[item],has_more:false};
 else if(u.pathname==='/api/v1/review/choice-review/decision'){decisions.push(JSON.parse(options.body));item.status='APPROVED';item.answer={selected_ids:['b'],labels:['Synthetic B'],values:[{calendar_id:'b'}],text:''};body=item;}
 else if(u.pathname==='/api/v1/review/choice-review')body=item;else return base(url,options);
 return {ok:true,status:200,json:async()=>structuredClone(body)};
 };
 const {d}=setup(t,api,'#tab=review');await settle();click(d,'[data-open-id="choice-review"]');await settle();
 assert.equal(d.querySelectorAll('[name="review-choice"]').length,2);assert.equal(d.querySelector('.review-choice img'),null);
 click(d,'[name="review-choice"][value="b"]');click(d,'[data-review-decision="APPROVED"]');await settle();
 assert.deepEqual(decisions,[{status:'APPROVED',selected_ids:['b'],text:'',revision:1}]);assert.match(d.querySelector('.review-answer').textContent,/Synthetic B/);
});

test('review from AI chat opens the conversation without duplicating answer choices',async t=>{
 const api=createAPI(),base=api.handle;
 const item={id:'chat-choice-review',kind:'review',category:'other',title:'Synthetic participant choice',status:'PENDING',revision:1,fields:[],source:{kind:'chat',id:'session1',title:'Чат с AI'},choice:{mode:'single',options:[{id:'a',label:'Synthetic participant A'},{id:'b',label:'Synthetic participant B'}],allow_text:true}};
 api.data.chat=[{id:'request1',session_id:'session1',query:'Synthetic participant request',status:'PROCESSING',created_at:new Date().toISOString(),messages:[{role:'assistant',content:'Synthetic participant choice'}],suggestions:[{label:'Synthetic participant A',text:'Choose synthetic A'},{label:'Synthetic participant B',text:'Choose synthetic B'}]}];
 api.handle=async(url,options={})=>{const u=new URL(url,'http://localhost');
  if(u.pathname==='/api/v1/review')return {ok:true,status:200,json:async()=>({items:[item],has_more:false})};
  if(u.pathname==='/api/v1/review/chat-choice-review')return {ok:true,status:200,json:async()=>structuredClone(item)};
  return base(url,options);
 };
 const {d,w}=setup(t,api,'#tab=review');await settle();click(d,'[data-open-id="chat-choice-review"]');await settle();
 assert.equal(d.querySelector('.review-choice,[name="review-choice"],[data-review-answer-text],[data-review-decision]'),null);
 const link=d.querySelector('.review-source a');assert.equal(link.getAttribute('href'),'#tab=chat&chat_id=session1');
 link.click();await settle();await settle();
 assert.match(w.location.hash,/tab=chat/);assert.match(w.location.hash,/chat_id=session1/);
 assert.equal(d.querySelectorAll('#chat-pane [data-quick-reply]').length,2);
 assert.equal(api.calls.some(call=>call.path.includes('/decision')&&call.method==='POST'),false);
});

test('navigation badges show all unread objects and hide zero without moving selection',async t=>{
 const {d,sockets,api}=setup(t);await settle();
 sockets[0].message({type:'status',data:{...api.data.system,new_counts:{review:3,tasks:1200,delegations:0,results:8}}});await settle();
 assert.equal(d.querySelector('[data-new-count="results"]').textContent,'8');
 assert.equal(d.querySelector('[data-new-count="review"]').textContent,'3');
 assert.equal(d.querySelector('[data-new-count="tasks"]').textContent,'999+');
 assert.match(d.querySelector('[data-new-count="tasks"]').title,/1200/);
 assert.equal(d.querySelector('[data-new-count="delegations"]').hidden,true);
 sockets[0].message({type:'status',data:{...api.data.system,new_counts:{review:0,tasks:0,delegations:2}}});await settle();
 assert.equal(d.querySelector('[data-new-count="review"]').hidden,true);
 assert.equal(d.querySelector('[data-new-count="delegations"]').textContent,'2');
});

test('AI tab announces completed unread results and session options keep their own counts',async t=>{
 const api=createAPI();api.data.chatSessions=[{id:'session1',title:'Synthetic first chat',tag_ids:[],unread_count:2},{id:'session2',title:'Synthetic second chat',tag_ids:[],unread_count:1}];
 const {d,sockets}=setup(t,api);await settle();
 sockets[0].message({type:'status',data:{...api.data.system,new_counts:{chat:3}}});await settle();
 const badge=d.querySelector('[data-new-count="chat"]');assert.equal(badge.hidden,false);assert.equal(badge.textContent,'3');assert.match(badge.title,/Обработка завершена/);
 click(d,'[data-tab="chat"]');await settle();
 assert.match(d.querySelector('#chat-session option[value="session1"]').textContent,/Synthetic first chat.*2/);
 assert.match(d.querySelector('#chat-session option[value="session2"]').textContent,/Synthetic second chat.*1/);
 assert.equal(badge.textContent,'3','opening a conversation without seeing the result must not clear it');
 sockets[0].message({type:'status',data:{...api.data.system,new_counts:{chat:0}}});await settle();assert.equal(badge.hidden,true);
});

test('seeing a completed AI answer persists a receipt and clears its tab and session badges',async t=>{
 const api=createAPI(),base=api.handle,receipts=[];
 api.data.chatSessions=[{id:'session1',title:'Synthetic unread chat',tag_ids:[],unread_count:1}];
 api.data.chat=[{...api.data.chat[0],id:'synthetic-result',session_id:'session1',status:'COMPLETED',answer:'Synthetic completed answer',result_revision:1,read_revision:0}];
 api.data.system.new_counts={chat:1};
 api.handle=async(url,options={})=>{
  if(new URL(url,'http://localhost').pathname==='/api/v1/chat/requests/synthetic-result/viewed'){
   receipts.push(JSON.parse(options.body));return {ok:true,status:200,json:async()=>({request:{id:'synthetic-result',result_revision:1,read_revision:1},new_counts:{chat:0}})};
  }
  return base(url,options);
 };
 const {d,w}=setup(t,api,"","ru",{animationFrames:true});await settle();click(d,'[data-tab="chat"]');await settle();assert.equal(receipts.length,0);
 const rect={top:0,bottom:400,left:0,right:500,height:400,width:500};
 d.getElementById('chat-scroll').getBoundingClientRect=()=>rect;
 d.querySelector('#chat-messages .answer').getBoundingClientRect=()=>({...rect,top:100,bottom:200,height:100});
 d.getElementById('chat-scroll').dispatchEvent(new w.Event('scroll'));await settle();
 assert.deepEqual(receipts,[{result_revision:1}]);assert.equal(d.querySelector('[data-new-count="chat"]').hidden,true);
 assert.doesNotMatch(d.querySelector('#chat-session').textContent,/Непрочитанных/);
});

test('knowledge renders Markdown and returns through original to the same chat',async t=>{
 const api=createAPI(),base=api.handle;
 const content='# Synthetic platform plan\n\n**Pilot confirmed**.\n\n## Решения\n\n- Use the existing service.\n\n## Следующие шаги\n\n- Prepare a report.\n\n<script>globalThis.syntheticInjected=true</script>';
 const ref={key:'E1',kind:'knowledge',id:'synthetic-knowledge',title:'Synthetic knowledge',snippet:'Pilot confirmed'};api.data.chat[0].references=[ref];
 api.data.chat[0].answer='Pilot confirmed [E1]';
 const queries=[];api.handle=async(url,options={})=>{const u=new URL(url,'http://localhost');if(u.pathname==='/api/v1/rag/documents/synthetic-knowledge'){queries.push(u);return {ok:true,status:200,json:async()=>({id:ref.id,title:ref.title,kind:'thread',content:u.searchParams.get('offset')?'\n\n## Extra\n\n- Tail fact.':content,metadata:{kind:'analysis',source_kind:'thread',source_record_id:'thread1'},has_more:!u.searchParams.get('offset'),next_offset:u.searchParams.get('offset')?content.length+30:content.length,updated_at:'2026-01-01T10:00:00Z'})};}return base(url,options);};
 const {w,d}=setup(t,api);await settle();click(d,'[data-tab="chat"]');await settle();d.querySelector('#message').value='Synthetic unsent draft';
 assert.equal(d.querySelector('#chat-messages .references, #chat-messages .source'),null);
 assert.doesNotMatch(d.querySelector('#chat-messages').textContent,/Synthetic knowledge/);
 const chatHash=w.location.hash;click(d,'#chat-messages [data-open-id="synthetic-knowledge"]');await settle();
 assert.equal(queries[0].searchParams.get('format'),'markdown');const detail=d.querySelector('#detail');
 assert.match(detail.textContent,/Результаты анализа/);assert.ok(detail.querySelector('.markdown strong'));assert.equal(detail.querySelectorAll('.markdown li').length,2);
 assert.equal(detail.querySelector('script'),null);assert.equal(w.syntheticInjected,undefined);assert.equal(detail.querySelector('[data-detail-back]').textContent,'← Назад');
 click(d,'[data-knowledge-more]');await settle();assert.equal(detail.querySelectorAll('.markdown li').length,3);
 const knowledgeHash=w.location.hash;detail.scrollTop=155;d.querySelector('#list-scroll').scrollTop=70;
 click(d,'#detail [data-open-id="thread1"]');await settle();assert.ok(d.querySelector('[data-detail-back]'));
 click(d,'[data-detail-back]');await settle();await settle();assert.equal(w.location.hash,knowledgeHash);assert.equal(d.querySelectorAll('#detail .markdown li').length,3);assert.equal(d.querySelector('#detail').scrollTop,155);assert.equal(d.querySelector('#list-scroll').scrollTop,70);
 click(d,'[data-detail-back]');await settle();await settle();assert.equal(w.location.hash,chatHash);assert.equal(d.querySelector('#chat-pane').hidden,false);assert.equal(d.querySelector('#message').value,'Synthetic unsent draft');assert.ok(d.querySelector('#chat-messages [data-open-id="synthetic-knowledge"]'));
});

test('knowledge pagination appends Markdown and direct links have no unrelated back target',async t=>{
 const api=createAPI(),base=api.handle,queries=[];
 api.handle=async(url,options={})=>{const u=new URL(url,'http://localhost');if(u.pathname==='/api/v1/rag/documents/synthetic-page'){queries.push(u);const offset=Number(u.searchParams.get('offset')||0);return {ok:true,status:200,json:async()=>({id:'synthetic-page',title:'Synthetic knowledge page',kind:'document',metadata:{kind:'document'},content:offset?'\n- Second fact.':'## Facts\n\n- First fact.',has_more:!offset,next_offset:23,updated_at:'2026-01-01T10:00:00Z'})};}return base(url,options);};
 const {d}=setup(t,api,'#tab=tasks&kind=knowledge&id=synthetic-page');await settle();assert.equal(d.querySelector('[data-detail-back]'),null);click(d,'[data-knowledge-more]');await settle();assert.equal(queries[1].searchParams.get('format'),'markdown');assert.equal(queries[1].searchParams.get('offset'),'23');assert.equal(d.querySelectorAll('#detail .markdown li').length,2);assert.equal(d.querySelector('[data-knowledge-more]'),null);
});


test('knowledge direct project scope survives loading before project options',async t=>{
 const api=createAPI(),base=api.handle;let scope;
 api.handle=async(url,options={})=>{const u=new URL(url,'http://localhost');if(u.pathname==='/api/v1/rag/documents/scoped-knowledge'){scope=u.searchParams.get('project_ids');return {ok:true,status:200,json:async()=>({id:'scoped-knowledge',title:'Synthetic scoped knowledge',kind:'document',content:'Scoped material',metadata:{kind:'document'},has_more:false})};}return base(url,options);};
 const {d}=setup(t,api,'#tab=tasks&kind=knowledge&id=scoped-knowledge&chat_scope=synthetic-project');await settle();assert.equal(scope,'synthetic-project');assert.match(d.querySelector('#detail').textContent,/Scoped material/);
});

for (const [tab,kind,id] of [['tasks','task','task1'],['results','result','result1'],['delegations','delegation','synthetic-delegation'],['threads','thread','thread1']]) {
 test(`floating AI button opens a fresh contextual session from ${kind}`,async t=>{
  const api=createAPI(),original=api.handle;const created=[];
  api.handle=async(url,options={})=>{
   const p=new URL(url,'http://localhost').pathname;
   if(p==='/api/v1/chat/sessions'&&options.method==='POST')created.push(JSON.parse(options.body));
   if(p.includes('/delegations')){
    const record={id,title:'Вымышленное поручение',description:'Описание',expected_result:'Результат',status:'ASSIGNED',history:[]};
    return {ok:true,status:200,json:async()=>p.endsWith('/delegations')?{items:[record],has_more:false,recipients:[]}:record};
   }
   return original(url,options);
  };
  const {d,w}=setup(t,api,`#tab=${tab}&kind=${kind}&id=${id}`);await settle();
  assert.equal(d.querySelector('#detail .object-chat'),null);
  assert.equal(d.querySelector('#detail textarea'),null);
  const button=d.querySelector('[data-object-chat-launch]');assert.ok(button);assert.match(button.textContent,/Чат с AI/);
  assert.equal(created.length,0,'Opening a detail must not create a session');
  button.click();button.click();await settle();await settle();
  assert.equal(created.length,1);assert.equal(created[0].context_type,kind);assert.equal(created[0].context_id,id);
  assert.equal(d.querySelector('[data-tab="chat"]').getAttribute('aria-current'),'page');
  assert.equal(d.querySelector('#chat-pane').hidden,false);
  const first=d.querySelector('#chat-session').value;assert.equal(api.data.chatSessions.find(s=>s.id===first).context_id,id);
  d.querySelector('#message').value='Вопрос по объекту';d.querySelector('#chat-form').dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));await settle();
  assert.equal(api.data.chat.at(-1).session_id,first);
  click(d,`[data-tab="${tab}"]`);await settle();click(d,`[data-open-id="${id}"]`);await settle();
  click(d,'[data-object-chat-launch]');await settle();await settle();
  assert.notEqual(d.querySelector('#chat-session').value,first);assert.equal(created.length,2);
  assert.ok(api.data.chatSessions.some(s=>s.id===first),'Previous conversation retained');
 });
}

for(const [tab,kind,id] of [['tasks','task','task1'],['delegations','delegation','synthetic-delegation']]) {
 test(`assignment explanation starts a contextual analysis for ${kind}`,async t=>{
  const api=createAPI(),base=api.handle,requests=[],mutations=[];
  api.handle=async(url,options={})=>{
   const p=new URL(url,'http://localhost').pathname;
   if(p==='/api/v1/chat/requests'&&options.method==='POST')requests.push(JSON.parse(options.body));
   if(options.method&&options.method!=='GET'&&/\/(tasks|delegations|diagnostic-reports)(\/|$)/.test(p))mutations.push(p);
   if(p.includes('/delegations')){
    const record={id,title:'Тестовое поручение',status:'ASSIGNED',history:[]};
    return {ok:true,status:200,json:async()=>p.endsWith('/delegations')?{items:[record],has_more:false,recipients:[]}:record};
   }
   return base(url,options);
  };
  const {d}=setup(t,api,`#tab=${tab}&kind=${kind}&id=${id}`);await settle();
  const button=d.querySelector('[data-assignment-explain]');assert.ok(button);
  button.click();button.click();await settle();await settle();await settle();
  assert.equal(requests.length,1);
  assert.match(requests[0].query,/core\.assignments\.explain/);
  assert.ok(requests[0].query.includes(`kind=${kind}`));assert.ok(requests[0].query.includes(`id=${id}`));
  const session=api.data.chatSessions.find(s=>s.id===requests[0].session_id);
  assert.equal(session.context_type,kind);assert.equal(session.context_id,id);
  assert.deepEqual(mutations,[],'Analysis must not update the object or submit a diagnostic report');
 });
}

test('failed contextual session creation keeps detail available for retry',async t=>{
 const api=createAPI(),original=api.handle;let fail=true;
 api.handle=async(url,options={})=>{
  if(new URL(url,'http://localhost').pathname==='/api/v1/chat/sessions'&&options.method==='POST'&&fail)return {ok:false,status:503,json:async()=>({detail:'Временная ошибка создания чата'})};
  return original(url,options);
 };
 const {d}=setup(t,api,'#tab=tasks&kind=task&id=task1');await settle();
 click(d,'[data-object-chat-launch]');await settle();
 assert.equal(d.querySelector('[data-tab="tasks"]').getAttribute('aria-current'),'page');
 assert.equal(d.querySelector('[data-object-chat-launch]').disabled,false);
 assert.match(d.body.textContent,/Временная ошибка создания чата/);
 fail=false;click(d,'[data-object-chat-launch]');await settle();await settle();
 assert.equal(d.querySelector('[data-tab="chat"]').getAttribute('aria-current'),'page');
});

test('generated file answer renders only the filename as an internal download link',async t=>{
 const api=createAPI(),url='/api/v1/files/11111111-2222-4333-8444-555555555555/download';
 api.data.chat=[{id:'synthetic-file-turn',query:'Создай презентацию',answer:`**Ссылка для скачивания:** [Обзор_решения.pptx](${url})\n\n> Примечание о шрифте.`,status:'COMPLETED',created_at:'2026-01-01T00:00:00Z',references:[],tag_ids:[],context_valid:true}];
 const {d,w}=setup(t,api,'#tab=chat&chat=1');await settle();
 const answer=d.querySelector('[data-request-id="synthetic-file-turn"] .answer'),link=answer.querySelector('a');
 assert.ok(link);assert.equal(link.textContent,'Обзор_решения.pptx');assert.equal(link.getAttribute('href'),url);
 assert.ok(link.hasAttribute('download'));assert.equal(link.hasAttribute('target'),false);
 assert.doesNotMatch(answer.textContent,/Ссылка для скачивания|api\/v1\/files/);assert.match(answer.textContent,/Примечание о шрифте/);
 const C=w.SecretaryCore;
 for(const unsafe of ['//evil.example/file','/admin','/api/v1/files/not-an-id/download',url+'/../admin',url+'?redirect=https://evil.example',url.replace('/download','/%64ownload')]){
  assert.equal(C.safeURL(unsafe),'');assert.doesNotMatch(C.markdown(`[x](${unsafe})`),/<a /);
 }
 const example=w.document.createElement('div');example.innerHTML=C.chatMarkdown('`Ссылка для скачивания:` [Обзор.pptx]('+url+')');assert.ok(example.querySelector('code'));
});

test('generated file desktop link opens in the associated app without browser navigation', async t => {
 const api=createAPI(),id='11111111-2222-4333-8444-555555555555',opened=[];
 api.data.chat=[{id:'synthetic-native-file',query:'Создай документ',answer:`Ссылка на файл: \`/api/v1/files/${id}/download\``,status:'COMPLETED',created_at:'2026-01-01T00:00:00Z',references:[],tag_ids:[],context_valid:true}];
 let ok=true;
 const {d,w}=setup(t,api,'#tab=chat&chat=1','ru',{desktopFiles:{async open(value){opened.push(value);return {ok};}}});
 await settle();
 const link=d.querySelector('[data-request-id="synthetic-native-file"] a');
 const event=new w.MouseEvent('click',{bubbles:true,cancelable:true});link.dispatchEvent(event);await settle();
 assert.equal(event.defaultPrevented,true);assert.deepEqual(opened,[id]);
 assert.equal(w.location.pathname,'/app/');
 ok=false;link.dispatchEvent(new w.MouseEvent('click',{bubbles:true,cancelable:true}));await settle();
 assert.match(d.body.textContent,/Не удалось открыть файл/);
});

test('chat links bare file addresses without linking fragments of other URLs or fenced code', async t => {
 const {d,w}=setup(t);await settle();
 const id='11111111-2222-4333-8444-555555555555',url=`/api/v1/files/${id}/download`;
 const host=d.createElement('div');
 host.innerHTML=w.SecretaryCore.chatMarkdown([
  `Скачай (${url}), потом открой ${url}.`,
  `[Файл](${url})`,
  `https://example.test${url} ${url}?x=1 ${url}/extra ${url}.html`,
  '```text\n'+url+'\n```',
 ].join('\n\n'));
 const links=[...host.querySelectorAll('a')];
 assert.deepEqual(links.map(link=>link.textContent),[url,url,'Файл']);
 assert.ok(links.every(link=>link.getAttribute('href')===url && link.hasAttribute('download') && link.dataset.generatedFile===id));
 assert.match(host.querySelector('p').textContent,/\), потом/);
 assert.equal(host.querySelector('pre code').textContent.trim(),url);
});

test('chat drop attaches files only when sending and renders their filenames',async t=>{
 const api=createAPI(),original=api.handle,id='11111111-2222-4333-8444-555555555555';api.data.chat=[];
 const metadata={id,filename:'overview.txt',size_bytes:9,download_url:`/api/v1/files/${id}/download`};
 api.handle=async(url,options={})=>{
   if(String(url).includes('/files?')&&options.method==='POST'){
     assert.equal(options.headers['Content-Type'],'application/octet-stream');api.calls.push({path:'file-upload',body:options.body});return {ok:true,json:async()=>metadata};
   }
   const reply=await original(url,options);
   if(String(url)==='/api/v1/chat/requests'&&options.method==='POST')api.data.chat.at(-1).attachments=[metadata];
   return reply;
 };
 const {d,w}=setup(t,api,'#tab=chat&chat=1');await settle();
 const drop=new w.Event('drop',{bubbles:true,cancelable:true});Object.defineProperty(drop,'dataTransfer',{value:{types:['Files'],files:[new w.File(['Synthetic'],'overview.txt')]}});
 d.getElementById('chat-pane').dispatchEvent(drop);
 assert.match(d.getElementById('chat-files').textContent,/overview.txt/);assert.equal(api.calls.some(call=>call.path==='file-upload'),false);
 d.getElementById('message').value='Прочитай документ';d.getElementById('chat-form').dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));await settle();
 assert.equal(api.calls.filter(call=>call.path==='file-upload').length,1);
 const sent=api.calls.find(call=>call.path==='/chat/requests'&&call.method==='POST');assert.deepEqual(sent.body.file_ids,[id]);
 assert.equal(d.getElementById('chat-files').textContent,'');assert.equal(d.querySelector('.chat-turn-files a').textContent,'overview.txt');
});

test('chat message Markdown preserves user formatting, dialogue and safe code across reloads', async t => {
  const query = '# План демонстрации\n\n**Цель:** проверить оформление.\n\n- Первый этап\n- Второй этап\n\n| Этап | Статус |\n| --- | --- |\n| Проверка | Готово |\n\n> Примечание\n\n```html\n<script>bad()</script>\n```\n\n<img src="https://example.test/pixel" onerror="bad()">\n\n[Опасная ссылка](javascript:bad())';
  const api=createAPI();
  api.data.chat[0].query=query;
  api.data.chat[0].messages=[{role:'assistant',content:'## Уточнение\n\n1. **Первый вариант**\n2. Второй вариант'},{role:'user',content:'Выбираю **первый** вариант.'}];
  const {w,d}=setup(t,api,'#tab=chat');await settle();
  function checkFormatting(){
    const question=d.querySelector('.chat-turn > .question');
    assert.equal(question.querySelector('h1').textContent,'План демонстрации');
    assert.equal(question.querySelector('strong').textContent,'Цель:');
    assert.equal(question.querySelectorAll('li').length,2);
    assert.equal(question.querySelector('tbody td').textContent,'Проверка');
    assert.ok(question.querySelector('blockquote'));
    assert.equal(question.querySelector('pre code').textContent,'<script>bad()</script>\n');
    assert.equal(question.querySelector('script,img,a[href^="javascript:"]'),null);
    assert.ok(d.querySelector('.chat-dialogue-message.answer h2'));
    assert.ok(d.querySelector('.chat-dialogue-message.answer ol strong'));
    assert.ok(d.querySelector('.chat-dialogue-message.question strong'));
    assert.ok(d.querySelector('.chat-turn > .answer.markdown h2'));
  }
  checkFormatting();
  click(d,'[data-tab="tasks"]');await settle();click(d,'[data-tab="chat"]');await settle();checkFormatting();
  d.getElementById('message').value=query;
  d.getElementById('chat-form').dispatchEvent(new w.Event('submit',{cancelable:true}));await settle();
  assert.equal(api.data.chat.at(-1).query,query);
});

test('chat message Markdown also formats streamed dialogue and partial answers',async t=>{
  const api=createAPI(),row=api.data.chat[0];row.status='PROCESSING';row.answer=null;
  const {d,chatStreams}=setup(t,api,'#tab=chat','ru',{chatStreams:true});await settle();
  chatStreams[0].message({type:'chat_update',id:row.id,status:'PROCESSING',stage:'answer',partial_answer:'## Черновик\n\n- **Готово**',messages:[{role:'assistant',content:'### Уточнение\n\n> Выберите вариант'},{role:'user',content:'**Первый**'}]});
  const turn=d.querySelector('.chat-turn');
  assert.equal(turn.querySelector('.answer.markdown h2').textContent,'Черновик');
  assert.equal(turn.querySelector('.answer.markdown li strong').textContent,'Готово');
  assert.equal(turn.querySelector('.chat-dialogue-message.answer h3').textContent,'Уточнение');
  assert.ok(turn.querySelector('.chat-dialogue-message.answer blockquote'));
  assert.equal(turn.querySelector('.chat-dialogue-message.question strong').textContent,'Первый');
});

test('public MESSAGE sections survive the transition to tools, failure and reload',async t=>{
  const api=createAPI(),row=api.data.chat[0];row.status='PROCESSING';row.answer=null;
  const {d,chatStreams}=setup(t,api,'#tab=chat','ru',{chatStreams:true});await settle();
  const first='Проверяю актуальный каталог.', second='Повторно проверяю подключения.';
  const stream=chatStreams[0];
  stream.message({type:'chat_update',id:row.id,status:'PROCESSING',stage:'answer',partial_answer:first,messages:[]});
  assert.match(d.querySelector('.chat-turn > .answer:not(.chat-dialogue-message)').textContent,/Проверяю актуальный каталог/);
  const messages=[{role:'assistant',content:first},{role:'assistant',content:second}];
  stream.message({type:'chat_update',id:row.id,status:'PROCESSING',stage:'tools',partial_answer:'',messages});
  assert.deepEqual([...d.querySelectorAll('.chat-dialogue-message.answer')].map(el=>el.textContent.trim()),[first,second]);
  row.status='FAILED';row.error='Ошибка учебной модели';row.messages=messages;
  stream.message({type:'chat_update',id:row.id,status:'FAILED',stage:'failed',partial_answer:'',messages,error:row.error});
  await settle();
  assert.deepEqual([...d.querySelectorAll('.chat-dialogue-message.answer')].map(el=>el.textContent.trim()),[first,second]);
  click(d,'[data-tab="tasks"]');await settle();click(d,'[data-tab="chat"]');await settle();
  assert.deepEqual([...d.querySelectorAll('.chat-dialogue-message.answer')].map(el=>el.textContent.trim()),[first,second]);
  assert.match(d.querySelector('.chat-turn > .answer:not(.chat-dialogue-message)').textContent,/Ошибка учебной модели/);
});

test('chat composer preserves leading code indentation and trailing newlines',async t=>{
 const api=createAPI(),{w,d}=setup(t,api,'#tab=chat');await settle();
 const text='    synthetic code\n\n# План\n\n- Пункт\n';
 d.getElementById('message').value=text;d.getElementById('chat-form').dispatchEvent(new w.Event('submit',{cancelable:true}));await settle();
 const sent=api.data.chat.at(-1);
 assert.equal(sent.query,text);
 assert.equal(d.querySelector(`[data-request-id="${sent.id}"] .question pre code`).textContent,'synthetic code\n');
});

test('composer status stays above the project and preserves terminal duration across reloads',async t=>{
 const api=createAPI(),row=api.data.chat[0];row.status='PROCESSING';row.answer=null;
 const start=Date.parse('2026-11-05T09:00:00Z');row.created_at=new Date(start).toISOString();
 const {w,d,chatStreams}=setup(t,api,'#tab=chat','ru',{chatStreams:true});await settle();let now=start+23000;w.Date.now=()=>now;
 const stream=chatStreams[0],update={type:'chat_update',id:row.id,status:'PROCESSING',work_state:'working',created_at:row.created_at,stage:'intent',message:'Проверяю учебные материалы',steps:[],sources:[]};
 stream.message(update);
 const status=()=>d.querySelector('#chat-status');
 assert.ok(status());assert.equal(status().hidden,false);
 assert.ok(status().compareDocumentPosition(d.querySelector('#chat-project'))&w.Node.DOCUMENT_POSITION_FOLLOWING);
 assert.match(status().textContent,/Работаю/);assert.equal(status().querySelector('time').textContent,'00:23');
 assert.ok(status().querySelector('.chat-hourglass'));assert.equal(d.querySelector('#chat-messages .chat-progress'),null);
 assert.equal(status().querySelector('.chat-current-operation').textContent,'Проверяю учебные материалы');
 assert.ok(status().querySelector('time').compareDocumentPosition(status().querySelector('.chat-current-operation'))&w.Node.DOCUMENT_POSITION_FOLLOWING);
 stream.message({...update,message:'Выполняю: Создать презентацию PowerPoint',messages:[{role:'assistant',content:'Создать презентацию PowerPoint',is_operation:true},{role:'assistant',content:'Учебный ответ модели'}]});
 assert.equal(status().querySelector('.chat-current-operation').textContent,'Создаю презентацию PowerPoint');
 assert.doesNotMatch(d.querySelector('#chat-messages').textContent,/Создать презентацию PowerPoint/);assert.match(d.querySelector('#chat-messages').textContent,/Учебный ответ модели/);
 const input=d.querySelector('#message');input.value='Учебный черновик';input.focus();input.setSelectionRange(4,4);
 now+=1000;const calls=api.calls.length;w.SecretaryObjectChat.tickElapsed();assert.equal(status().querySelector('time').textContent,'00:24');assert.equal(api.calls.length,calls);assert.equal(d.activeElement,input);assert.equal(input.selectionStart,4);
 stream.message({...update,work_state:'waiting_user'});assert.match(status().textContent,/Ожидание ответа/);assert.equal(status().querySelector('.chat-hourglass'),null);
 row.status='COMPLETED';row.answer='Учебный результат';row.completed_at=new Date(start+42000).toISOString();row.updated_at=new Date(start+60000).toISOString();
 stream.message({...update,status:row.status,answer:row.answer,completed_at:row.completed_at,updated_at:row.updated_at,work_state:'complete',stage:'complete'});await settle();
 assert.match(status().textContent,/Завершено/);assert.equal(status().querySelector('time').textContent,'00:42');assert.equal(status().querySelector('[data-chat-elapsed-start]'),null);
 now+=600000;w.SecretaryObjectChat.tickElapsed();assert.equal(status().querySelector('time').textContent,'00:42');
 click(d,'[data-tab="tasks"]');await settle();click(d,'[data-tab="chat"]');await settle();assert.equal(status().querySelector('time').textContent,'00:42');
 row.status='FAILED';row.error='Ошибка учебной модели';row.answer=null;row.updated_at=new Date(start+999000).toISOString();
 click(d,'[data-tab="tasks"]');await settle();click(d,'[data-tab="chat"]');await settle();assert.match(status().textContent,/Ошибка/);assert.equal(status().querySelector('time').textContent,'00:42');
 d.querySelector('#chat-new').click();await settle();assert.equal(status().hidden,true);
});

test('chat copies fenced code exactly and offers local image downloads',async t=>{
 const api=createAPI(),url='/api/v1/files/12345678-1234-1234-1234-123456789abc/download';
 api.data.chat[0].answer='```js\n  const value = "<example>";\n```\n\n![Учебная схема]('+url+')';
 const {w,d}=setup(t,api,'#tab=chat');await settle();let copied;
 Object.defineProperty(w.navigator,'clipboard',{value:{writeText:async value=>{copied=value}},configurable:true});
 const button=d.querySelector('[data-chat-copy]');assert.ok(button);assert.ok(button.querySelector('svg'));assert.equal(button.textContent,'');assert.equal(button.getAttribute('aria-label'),'Копировать');button.click();await settle();
 assert.equal(copied,'  const value = "<example>";\n');assert.equal(d.querySelectorAll('.chat-turn pre button').length,1);
 const image=d.querySelector('.chat-inline-image img');assert.equal(image.getAttribute('src'),url);const save=image.parentElement.querySelector('.image-save-icon');assert.equal(save.getAttribute('href'),url);assert.ok(save.hasAttribute('download'));assert.ok(save.querySelector('svg'));assert.equal(save.textContent,'');assert.equal(save.getAttribute('aria-label'),'Сохранить изображение');
});

test('desktop task read waits until an app window actually has focus',async t=>{
 const api=createAPI();api.data.tasks[0].viewed_at=null;
 const {d,w}=setup(t,api,'','ru',{desktopNotifications:true});await settle();
 click(d,'#list [data-open-id="task1"]');await settle();
 assert.equal(api.calls.some(c=>c.path==='/tasks/task1/viewed'),false);
 d.hasFocus=()=>true;w.dispatchEvent(new w.Event('focus'));await settle();
 assert.ok(api.calls.some(c=>c.path==='/tasks/task1/viewed'&&c.method==='PUT'));
});
