var tr = globalThis.SecretaryI18n?.t || ((s, ...a) => s.replace(/\{(\d+)\}/g, (m, i) => i < a.length ? String(a[i]) : m));
(() => {
  "use strict";
  const $ = (id) => document.getElementById(id);
  const C = window.SecretaryCore,
    e = C.escape;
  const tabs = [
    "chat",
    "review",
    "important",
    "tasks",
    "delegations",
    "meetings",
    "results",
    "threads",
    "memory",
    "status",
  ];
  const names = {
    chat: tr("Чат с AI"),
    review: tr("Рецензия"),
    important: tr("Важное"),
    tasks: tr("План на сегодня"),
    delegations: tr("Поручения"),
    meetings: tr("Предстоящие встречи"),
    results: tr("Результаты встреч"),
    threads: tr("Резюме переписок"),
    memory: tr("Память"),
    status: tr("Состояние компонентов"),
  };
  const searches = {
    review: tr("записям"),
    tasks: tr("задачам"),
    delegations: tr("поручениям"),
    meetings: tr("встречам"),
    results: tr("итогам"),
    threads: tr("перепискам"),
    memory: tr("памяти"),
  };
  const priorities = {
    LOW: tr("Низкий"),
    NORMAL: tr("Обычный"),
    HIGH: tr("Высокий"),
    CRITICAL: tr("Критический"),
  };
  const statuses = {
    ASSIGNED: tr("Назначено"),
    IN_REVIEW: tr("На проверке"),
    NEEDS_CONFIRMATION: tr("Нужно подтвердить"),
    NEW: tr("Новая"),
    IN_PROGRESS: tr("В работе"),
    POSSIBLY_COMPLETED: tr("Возможно выполнена"),
    COMPLETED: tr("Завершена"),
    CANCELLED: tr("Отменена"),
    PENDING: tr("В очереди"),
    PROCESSING: tr("Обработка"),
    READY: tr("Контекст готов"),
    EMPTY: tr("Материалы не найдены"),
    NOT_REQUESTED: tr("Контекст не запрошен"),
    FAILED: tr("Ошибка"),
    ENDED: tr("Встреча завершена"),
    OK: tr("Норма"),
    BUSY: tr("Занят"),
    DEGRADED: tr("Есть проблемы"),
    ERROR: tr("Ошибка"),
    STALE: tr("Данные устарели"),
    UNKNOWN: tr("Нет данных"),
    DISABLED: tr("Отключён"),
  };
  const state = {
    tab: "tasks",
    q: "",
    resultDay: "",
    order: "rank",
    archive: false,
    selected: null,
    chat: false,
    zone: "UTC",
    configured: false,
    importantEnabled: false,
    views: {},
    detail: null,
    workflowActions: [],
    workflowActionKey: "",
    workflowActionRevision: null,
    detailKey: "",
    chatRows: [],
    chatSessions: [],
    chatSession: null,
    chatRowsSession: null,
    chatDrafts: {},
    pendingChatDraft: null,
    system: null,
    statusLive: false,
    statusUnavailable: false,
    forceLLMBusy: false,
	processingPauseBusy: false,
    tokenPeriod: "day",
  };
  const tabVisible = (tab) => tab !== "important" || state.importantEnabled;
  let listController,
    detailController,
    listSerial = 0,
    detailSerial = 0,
    searchTimer,
    toastTimer,
    statusTimer,
    pollBusy = false,
    chatBusy = false,
    listLoading = false,
    actionBusy = false,
    chatRevision = 0;
  for (const id of [
    "delegation-assignee",
    "delegation-status",
    "delegation-due",
  ])
    $(id).addEventListener("change", () => {
      state.selected = null;
      view().rows = [];
      void loadList();
    });
  const view = () =>
    (state.views[state.tab] ||= {
      rows: [],
      hasMore: false,
      loaded: false,
      signature: "",
      scroll: 0,
    });
  const selectionKey = (s) => (s ? `${s.kind}:${s.id}` : "");
  window.SecretaryCardFind?.attach($("detail"), {
    isAvailable: () => Boolean(state.selected) && !state.chat && !$("detail").matches(".result-editing,.task-editing"),
    getKey: () => selectionKey(state.selected),
  });
  const badge = (text, cls = "") =>
    `<span class="tag ${e(cls)}">${e(text)}</span>`;
  const componentName = c => ({ processing: tr("Обработка"), "worker-watchdog": tr("Контроль обработчиков и очереди"), "ollama-semaphore": tr("Семафор LLM"), "worker-main": tr("Фоновая обработка"), gateway: tr("Подключение через шлюз") }[c.id] || c.label);
  const label = (s) => statuses[s] || s || tr("Не указано");
  const delegationLabel = (s) => ({ COMPLETED: tr("Выполнено"), CANCELLED: tr("Отменено") }[s] || label(s));
  const closed = (t) => ["COMPLETED", "CANCELLED"].includes(t.status);
  const date = (value, time = true) =>
    value && Number.isFinite(Date.parse(value))
      ? new Intl.DateTimeFormat((globalThis.SecretaryI18n?.locale || "ru-RU"), {
          timeZone: state.zone,
          day: "numeric",
          month: "short",
          year: "numeric",
          ...(time ? { hour: "2-digit", minute: "2-digit" } : {}),
        }).format(new Date(value))
      : tr("Не указано");
  const clock = (value) =>
    value
      ? new Intl.DateTimeFormat((globalThis.SecretaryI18n?.locale || "ru-RU"), {
          timeZone: state.zone,
          hour: "2-digit",
          minute: "2-digit",
        }).format(new Date(value))
      : "";
  const dateInput = (value) => {
    if (!value) return "";
    const parts = Object.fromEntries(new Intl.DateTimeFormat("en-CA", {
      timeZone: state.zone, year: "numeric", month: "2-digit", day: "2-digit",
      hour: "2-digit", minute: "2-digit", hourCycle: "h23",
    }).formatToParts(new Date(value)).map((part) => [part.type, part.value]));
    return `${parts.year}-${parts.month}-${parts.day}T${parts.hour}:${parts.minute}`;
  };
  const interval = (x) =>
    x.all_day
      ? tr("{0} · весь день", date(x.starts_at, false))
      : `${date(x.starts_at)} – ${date(x.starts_at, false) === date(x.ends_at, false) ? clock(x.ends_at) : date(x.ends_at)}`;
  const resultTime = (x) =>
    x.time_basis === "transcript"
      ? tr("По временным отметкам расшифровки: {0}", interval(x))
      : x.time_known === false
        ? tr("Время встречи неизвестно · письмо получено {0}", date(x.received_at))
        : interval(x);
  const calendarLabel = (day, options) => new Intl.DateTimeFormat(
    globalThis.SecretaryI18n?.locale || "ru-RU", {timeZone: "UTC", ...options},
  ).format(new Date(`${day}T00:00:00Z`));
  function resultDayFromURL(value) {
    if (!/^\d{4}-\d{2}-\d{2}$/.test(value || "")) return "";
    const parsed = new Date(`${value}T00:00:00Z`);
    return Number.isFinite(parsed.getTime()) && parsed.toISOString().slice(0, 10) === value ? value : "";
  }
  const link = (url, title) =>
    C.safeURL(url)
      ? `<a href="${e(C.safeURL(url))}" target="_blank" rel="noopener noreferrer">${e(title)}</a>`
      : "";
  const openButton = (kind, id, title, cls = "link-button") =>
    id
      ? `<button class="${cls}" data-open-kind="${e(kind)}" data-open-id="${e(id)}">${e(title)}</button>`
      : "";
  const markdown = (text) => `<div class="markdown">${C.markdown(text)}</div>`;
  const fact = (title, html) =>
    `<div class="fact"><span>${e(title)}</span>${html || tr("Не указано")}</div>`;
  const head = (text) =>
    `<div class="detail-head"><span class="eyebrow">${e(text)}</span></div>`;
  const technicalExchangeAddress = (value) => /^(?:(?:X500|EX):)?\/O=.*\/OU=.*\/CN=/i.test(String(value || "").trim());
  function people(values) {
    return `<div class="participants">${(values || []).filter((p) => typeof p === "string" ? !technicalExchangeAddress(p) : ![p.name, p.address, p.email].some(technicalExchangeAddress)).map((p) => (typeof p === "string" ? `<span class="person">${e(p)}</span>` : `<span class="person">${e(p.name || p.display_name || p.address || p.email || tr("Участник"))}${p.address || p.email ? `<small>${e(p.address || p.email)}</small>` : ""}</span>`)).join("")}</div>`;
  }
  function toast(message, error = false) {
    $("toast").textContent = message;
    $("toast").classList.toggle("error", error);
    $("toast").hidden = false;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => ($("toast").hidden = true), 5500);
  }
  function errorBox(id, message, retry = "") {
    $(id).hidden = !message;
    $(id).innerHTML = message
      ? `${e(message)}${retry ? ` <button data-retry="${retry}">${tr("Повторить")}</button>` : ""}`
      : "";
  }
  async function api(path, options = {}) {
	await globalThis.SecretaryI18n?.ready;
    const response = await fetch(`/api/v1${path}`, {
      credentials: "same-origin",
      cache: "no-store",
      ...options,
      headers: {
        Accept: "application/json",
        ...(options.body ? { "Content-Type": "application/json" } : {}),
        ...options.headers,
      },
    });
    if (!response.ok) {
      const body = await response.json().catch(() => ({}));
      const detail = Array.isArray(body.detail)
        ? body.detail.map((x) => x.msg).join("; ")
        : body.detail;
      const error = new Error(
        response.status === 404
          ? tr("Запись не найдена. Возможно, она была удалена.")
          : response.status === 401 || response.status === 403
            ? tr("Нет доступа. Проверьте клиентский сертификат.")
            : detail || tr("Сервер вернул ошибку {0}", response.status),
      );
      error.status=response.status;
      throw error;
    }
    return response.status === 204 ? null : response.json();
  }
  function failText(err) {
    return err instanceof TypeError
      ? tr("Сервер недоступен. Проверьте соединение.")
      : err.message;
  }
  function saveLocation(replace = false, detailBack = false) {
    const params = new URLSearchParams({ tab: state.tab });
    if (state.q) params.set("q", state.q);
    if (state.tab === "results" && state.resultDay) params.set("day", state.resultDay);
    if (state.order !== "rank") params.set("order", state.order);
    if (state.archive && ["tasks", "delegations"].includes(state.tab)) params.set("archive", "1");
    if (state.selected) {
      params.set("kind", state.selected.kind);
      params.set("id", state.selected.id);
    }
    if (state.chatArchive) params.set("chat_archive", "1");
    if (state.chat) {params.set("chat","1");if(state.chatSession)params.set("chat_id",state.chatSession);if($("chat-project").value)params.set("chat_scope",$("chat-project").value);}
    if (state.selected?.kind === "knowledge" && (state.chatScope || $("chat-project").value)) params.set("chat_scope", state.chatScope || $("chat-project").value);
    const next = `#${params}`;
    if (location.hash !== next)
      history[replace ? "replaceState" : "pushState"](
        {
          detailBack,
          listScroll: $("list-scroll").scrollTop,
          detailScroll: $("detail").scrollTop,
        },
        "",
        next,
      );
  }
  function storeScroll() {
    view().scroll = $("list-scroll").scrollTop;
    history.replaceState(
      {
        ...history.state,
        knowledgeLength: state.selected?.kind === "knowledge" ? state.detail?.next_offset : undefined,
        listScroll: $("list-scroll").scrollTop,
        detailScroll: $("detail").scrollTop,
        chatScroll: $("chat-scroll").scrollTop,
      },
      "",
      location.href,
    );
  }
  function fromLocation() {
    const previousChat=state.chatSession,previousScope=state.chatScope;
    saveChatDraft();
    const p = new URLSearchParams(location.hash.slice(1));
    const tab = p.get("tab");
    if (state.configured && !tabVisible(tab)) {
      p.delete("q");
      p.delete("kind");
      p.delete("id");
      p.set("tab", "tasks");
      history.replaceState(null, "", `#${p}`);
      state.detail = null;
      state.detailKey = "";
      setDetail(`<p class="empty">${tr("Выберите запись слева.")}</p>`);
    }
    state.tab = tabs.includes(p.get("tab")) ? p.get("tab") : "tasks";
    state.q = (p.get("q") || "").slice(0, 200);
    if (state.tab === "results") {
      const day = resultDayFromURL(p.get("day"));
      if (day !== state.resultDay) {
        state.resultDay = day;
        resetSearchRows();
      }
    }
    state.order = p.get("order") === "due" ? "due" : "rank";
    state.archive = p.get("archive") === "1" && ["tasks", "delegations"].includes(state.tab);
    const kind = p.get("kind"),
      id = p.get("id");
    state.selected =
      [
        "task",
        "delegation",
        "meeting",
        "result",
        "thread",
        "event",
        "component", "memory", "knowledge", "review",
      ].includes(kind) && id
        ? { kind, id }
        : null;
    // Keep links from the former header chat compatible with the dedicated tab.
    state.chat = p.get("chat") === "1" || state.tab === "chat" && !state.selected;
    if (state.chat) {state.tab = "chat";state.selected = null;}
    state.chatArchive = p.get("chat_archive") === "1";
    state.librechatPending = null;
    state.chatSession=p.get("chat_id")||null;
    state.chatScope=p.get("chat_scope")||"";
    if(previousChat!==state.chatSession||previousScope!==state.chatScope){chatRevision++;state.chatRows=[];state.chatRowsSession=null;}
    if([...$("chat-project").options].some(option=>option.value===state.chatScope))$("chat-project").value=state.chatScope;
  }
  function useLibreChat() {
    return state.chat && !!state.librechatURL && !state.chatArchive;
  }
  function showLibreChat(prompt) {
    const frame = $("librechat-frame");
    const conversation = state.chatSession || state.librechatPending || "";
    if (frame.hasAttribute("src") && frame.dataset.conversation === conversation) return;
    const url = new URL(state.librechatURL, location.origin);
    if (conversation) {
      url.pathname = url.pathname.replace(/\/c\/new\/?$/, `/c/${conversation}`);
      url.search = "";
    }
    if (prompt) {
      url.searchParams.set("prompt", prompt);
      url.searchParams.set("submit", "true");
    }
    url.searchParams.set("secretary_parent", location.origin);
    frame.dataset.conversation = conversation;
    frame.src = url.href;
  }
  window.addEventListener("message", event => {
    const frame = $("librechat-frame");
    if (!useLibreChat() || event.source !== frame.contentWindow ||
        event.origin !== new URL(state.librechatURL, location.origin).origin ||
        event.data?.type !== "secretary:librechat-conversation" ||
        typeof event.data.conversation !== "string" ||
        !/^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i.test(event.data.conversation)) return;
    const conversation = event.data.conversation;
    if (frame.dataset.conversation && frame.dataset.conversation !== conversation) return;
    frame.dataset.conversation = conversation;
    if (state.chatSession === conversation) return;
    state.librechatPending = conversation;
    state.librechatPendingUntil = Date.now() + 20000;
    void loadChat();
  });
  function chrome(chatPrompt) {
    document.querySelector('[data-tab="important"]').hidden = !state.importantEnabled;
    if (!state.configured && state.tab === "important") return;
    $("page-title").textContent = state.archive
      ? state.tab === "tasks" ? tr("Архив задач") : tr("Архив поручений")
      : names[state.tab];
    const hasArchive = ["tasks", "delegations"].includes(state.tab);
    $("page-title").hidden = hasArchive;
    $("archive-tabs").hidden = !hasArchive;
    $("active-toggle").textContent = state.tab === "tasks" ? tr("План на сегодня") : tr("Поручения");
    $("active-toggle").setAttribute("aria-pressed", String(!state.archive));
    $("archive-toggle").setAttribute("aria-pressed", String(state.archive));
    $("page-sub").textContent =
      state.tab === "tasks" && !state.archive
        ? tr("Встречи сегодня и активные задачи")
        : state.tab === "status"
          ? tr("Загрузчики, обработка и сервисы")
          : "";
    $("search").value = state.q;
    $("search").placeholder = tr("Поиск по {0}", searches[state.tab] || tr("записям"));
    $("search").setAttribute("aria-label", $("search").placeholder);
    $("search-wrap").hidden = state.tab === "status";
    $("clear-search").hidden = !state.q;
    renderResultDateFilter();
    $("memory-filters").hidden = state.tab !== "memory";
    $("delegation-filters").hidden = state.tab !== "delegations";
    $("delegation-status").querySelectorAll("option").forEach((option) => {
      option.hidden = option.value && (state.archive ? !closed({ status: option.value }) : closed({ status: option.value }));
    });
    $("sort").hidden = state.tab !== "tasks" || state.archive;
    $("sort").value = state.order;
    $("create-task").hidden = state.tab !== "tasks" || state.archive;
    document
      .querySelectorAll("[data-tab]")
      .forEach((b) =>
        b.setAttribute(
          "aria-current",
          b.dataset.tab === state.tab ? "page" : "false",
        ),
      );
    document.querySelector(".layout").classList.toggle("chat-section", state.tab === "chat");
    document.querySelector(".list-body").hidden = state.tab === "chat";
    const embedded = useLibreChat();
    $("chat-shell").hidden = !state.chat;
    $("chat-pane").hidden = !state.chat || embedded;
    $("librechat-pane").hidden = !embedded;
    if (embedded) showLibreChat(chatPrompt);
    $("detail").hidden = state.chat;
    $("detail-error").hidden = state.chat || !$("detail-error").textContent;
  }
  let memoryProjectsLoaded = false;
  const memoryStatus = s => tr(({ACTIVE:"Действующие",REVIEW:"Требует проверки",PROPOSED:"Предложения",CANCELLED:"Отменённые",SUPERSEDED:"Заменённые"})[s] || s);
  async function loadMemoryProjects(force=false) {
    if(memoryProjectsLoaded && !force) return;
    const projects=await api("/admin/tags");
    for(const id of ["memory-project","chat-project"]) {
      const select=$(id), current=id==="chat-project"&&state.chatScope?state.chatScope:select.value;
      for (const option of [...select.options]) { if (option.value && option.value!=="*") option.remove(); }
      for(const project of projects) { if([...select.options].some(x=>x.value===project.id)) continue; const option=document.createElement("option");option.value=project.id;option.textContent=project.path || project.name;select.append(option); }
      select.value=[...select.options].some(option=>option.value===current)?current:"";
    }
    memoryProjectsLoaded=true;
  }
  function knowledgePath(id) { const scope=state.chatScope || $("chat-project").value; return `/rag/documents/${id}?format=markdown&${(!scope||scope==="*")?"all_projects=true":`project_ids=${encodeURIComponent(scope)}`}`; }
  function knowledgeHTML(x) {
    return head(tr("База знаний"))+`<h2>${e(x.title)}</h2><p class="muted">${e(({analysis:tr("Результаты анализа"),thread:tr("Резюме переписки"),result:tr("Итоги встречи"),memory:tr("Память"),document:tr("Документ")})[x.metadata?.kind || x.kind] || x.metadata?.kind || x.kind)} · ${e(date(x.updated_at))}</p>${x.metadata?.truncated || x.has_more ? `<p>${tr("Показан фрагмент материала")}</p>`:""}${markdown(x.content)}${x.has_more?`<button data-knowledge-more>${tr("Показать ещё")}</button>`:""}${x.metadata?.source_kind ? openButton(x.metadata.source_kind,x.metadata.source_record_id,tr("Открыть оригинал")):""}`;
  }
  function memoryHTML(x) {
    const origin=x.origin?.metadata;
    return head(tr("Память"))+`<h2>${e(x.title)}</h2><p>${badge(x.project_name || tr("Общая память"))} ${badge(memoryStatus(x.status))}</p><p class="muted">${e(date(x.updated_at))} · ${e(x.kind)}</p>${x.stale?`<p class="inline-error">${tr("Основание изменилось. Проверьте запись.")}</p>`:""}${markdown(x.content)}<div class="actions"><button data-memory-edit>${tr("Редактировать")}</button><button data-memory-delete>${tr("Забыть запись")}</button></div>${origin?.source_kind?openButton(origin.source_kind,origin.source_record_id,tr("Открыть основание")):""}<h3>${tr("История изменений")}</h3>${(x.history||[]).map(h=>`<article class="source"><p>${e(date(h.created_at))} · ${e(memoryStatus(h.snapshot.status))}</p>${markdown(h.snapshot.content)}</article>`).join("")}`;
  }
  function memoryEditor(x={}) {
    state.detail=x;
    setDetail(`<form id="memory-editor"><h2>${tr("Запись памяти")}</h2><p>${e(x.project_name || ($("memory-project").selectedOptions[0]?.textContent) || tr("Общая память"))}</p><label>${tr("Название")}<input name="title" required maxlength="300" value="${e(x.title||"")}"></label><label>${tr("Содержимое")}<textarea name="content" rows="14" required maxlength="50000">${e(x.content||"")}</textarea></label><label>${tr("Тип")}<select name="kind">${["decision","preference","constraint","question","summary"].map(k=>`<option value="${k}" ${k===(x.kind||"decision")?"selected":""}>${e(tr(({decision:"Решение",preference:"Предпочтение",constraint:"Ограничение",question:"Открытый вопрос",summary:"Сводка"})[k]))}</option>`).join("")}</select></label><label>${tr("Статус")}<select name="status">${["ACTIVE","REVIEW","PROPOSED","CANCELLED","SUPERSEDED"].map(k=>`<option value="${k}" ${k===(x.status||"ACTIVE")?"selected":""}>${e(memoryStatus(k))}</option>`).join("")}</select></label><div class="actions"><button type="submit">${tr("Сохранить")}</button><button type="button" data-memory-cancel>${tr("Отмена")}</button></div><p id="memory-save-error" role="alert"></p></form>`);
    $("memory-editor").onsubmit=async ev=>{
      ev.preventDefault(); const form=ev.currentTarget;const payload=Object.fromEntries(new FormData(form));
      payload.project_id=x.id ? x.project_id : $("memory-project").value || null;payload.revision=x.revision;
      const button=form.querySelector('[type="submit"]');button.disabled=true;
      try { const saved=await api(x.id?`/memory/${x.id}`:"/memory",{method:x.id?"PATCH":"POST",body:JSON.stringify(payload)});form.remove();state.detailKey="";await selectRecord("memory",saved.id);void loadList(); }
      catch(err){$("memory-save-error").textContent=failText(err);button.disabled=false;}
    };
  }
  $("create-memory").onclick=()=>memoryEditor();
  for(const id of ["memory-project","memory-status","memory-kind"]) $(id).onchange=()=>{detailSerial++;detailController?.abort();state.selected=null;state.detail=null;state.detailKey="";view().rows=[];setDetail(`<p>${tr("Выберите запись слева.")}</p>`);void loadList();};
  $("chat-project").onchange=()=>{saveChatDraft();chatRevision++;closeChatStreams();state.chatScope=$("chat-project").value;restoreChatDraft();saveLocation(true);renderChat();void loadChat();};
  $("detail").addEventListener("click",async ev=>{
    const button=ev.target.closest("button");if(!button)return;
    if(button.hasAttribute("data-knowledge-more")) {
      const current=state.detail, revision=detailSerial;button.disabled=true;
      try {const page=await api(knowledgePath(current.id)+`&offset=${current.next_offset}`);if(revision!==detailSerial)return;state.detail={...page,content:current.content+page.content};setDetail(knowledgeHTML(state.detail));}
      catch(err){errorBox("detail-error",failText(err));button.disabled=false;}
    }
    if(button.hasAttribute("data-memory-edit"))memoryEditor(state.detail);
    if(button.hasAttribute("data-memory-cancel")){button.closest("form").remove();state.detailKey="";if(state.selected)void loadDetail();else setDetail(`<p>${tr("Выберите запись слева.")}</p>`);}
    if(button.hasAttribute("data-memory-delete") && confirm(tr("Забыть эту запись памяти?"))) {
      try{await api(`/memory/${state.detail.id}`,{method:"DELETE"});state.selected=null;state.detailKey="";setDetail(`<p>${tr("Запись удалена")}</p>`);await loadList();}catch(err){errorBox("detail-error",failText(err));}
    }
  });
  function taskCard(x) {
    const overdue = x.due_at && Date.parse(x.due_at) < Date.now() && !closed(x);
    return {
      title: x.title,
      sub: x.due_at ? tr("Срок: {0}", date(x.due_at)) : tr("Без срока"),
      preview: x.description || x.evidence,
      tags:
        badge(priorities[x.priority], x.priority.toLowerCase()) +
        badge(
          x.merged_into_id ? tr("Объединена") : label(x.status),
          x.status === "NEEDS_CONFIRMATION" ? "warning" : "",
        ) +
        (overdue ? badge(tr("Просрочена"), "error") : ""),
    };
  }
  const reviewCategory = category => ({mail:tr("Исходящие письма"),task:tr("Задачи и поручения"),other:tr("Другие объекты")}[category] || tr("Другие объекты"));
  function reviewFields(item) {
    if (Array.isArray(item.fields)) return item.fields;
    const labels={title:"Название",name:"Название",subject:"Тема",recipients:"Получатели",to:"Получатели",description:"Описание",body:"Текст",summary:"Резюме",due_at:"Срок",priority:"Приоритет",evidence:"Основание",assignee_name:"Исполнитель",assignee_email:"Email исполнителя",expected_result:"Ожидаемый результат"};
    const result=[];
    function visit(value,path=[]) {
      for (const [key,label] of Object.entries(labels)) if (Object.hasOwn(value,key) && (value[key]==null || typeof value[key]==="string" || Array.isArray(value[key])))
        result.push({path:[...path,key],label,type:["recipients","to"].includes(key)?"recipients":key==="due_at"?"datetime":key==="priority"?"priority":["description","body","summary","evidence","expected_result"].includes(key)?"multiline":"text",value:value[key],editable:false});
      for (const key of ["task","assignment","outgoing","mail","result","review"]) if(value[key] && typeof value[key]==="object") visit(value[key],[...path,key]);
    }
    visit(item.payload||{});return result;
  }
  function reviewValue(field) {
    if (field.value==null || field.value==="") return `<span class="muted">${tr("Не указано")}</span>`;
    if (field.type==="boolean") return e(tr(field.value ? "Да" : "Нет"));
    if (field.type==="datetime") return e(date(field.value));
    if (field.type==="priority") return e(priorities[field.value]||field.value);
    if (Array.isArray(field.value)) return `<ul>${field.value.map(v=>`<li>${e(v)}</li>`).join("")}</ul>`;
    return field.type==="multiline" ? markdown(field.value) : `<span class="text-body">${e(field.value)}</span>`;
  }
  function reviewHTML(item) {
    const choice=item.choice||{}, hasChoice=!!choice.mode, fromChat=item.source?.kind==="chat";
    const fields=hasChoice?[]:reviewFields(item);
    const choiceHTML=hasChoice?(item.status==="PENDING"?(fromChat?"":`<fieldset class="review-choice"><legend>${e(item.title)}</legend>${(choice.options||[]).map(o=>`<label class="review-choice-option"><input type="${choice.mode==="multiple"?"checkbox":"radio"}" name="review-choice" value="${e(o.id)}"><span>${e(o.label)}${o.description?`<small>${e(o.description)}</small>`:""}</span></label>`).join("")}${choice.allow_text?`<textarea data-review-answer-text aria-label="${e(tr("Ваш ответ"))}" maxlength="8000"></textarea>`:""}</fieldset>`):`<div class="review-answer">${(item.answer?.labels||[]).map(v=>`<p>${e(v)}</p>`).join("")}${item.answer?.text?`<p>${e(item.answer.text)}</p>`:""}</div>`):"";
    const status = item.status === "PENDING" ? tr(hasChoice?"Нужен ответ":"Нужно подтвердить") : item.status === "APPROVED" ? tr(hasChoice?"Ответ получен":"Подтверждено") : tr("Отклонено");
    const simulation = item.is_simulation ? `<div class="callout">${tr("Симуляция процесса. Решение влияет только на тестовый запуск.")} <a href="/admin#workflows">${tr("Вернуться к симуляции")}</a></div>` : "";
    const attrs=(field,index)=>field.editable&&item.status==="PENDING"?` data-review-field="${index}" role="button" tabindex="0" aria-label="${e(tr("Изменить")+": "+tr(field.label))}"`:"";
    const headingIndex=fields.findIndex(f=>["title","name","subject"].includes(f.path.at(-1)) && f.value===item.title);
    const title=headingIndex>=0?`<h2 class="review-title"${attrs(fields[headingIndex],headingIndex)}>${e(item.title)}</h2>`:`<h2>${e(item.title)}</h2>`;
    const sourceLink=fromChat&&item.source.id?`<a href="#tab=chat&chat_id=${e(encodeURIComponent(item.source.id))}">${e(tr("Чат с AI"))}</a>`:item.source?.url?link(item.source.url,tr("Открыть источник ↗")):item.source?.id?openButton(item.source.kind,item.source.id,item.source.title||tr("Открыть полный оригинал")):"";
    const source=sourceLink?`<section class="review-source"><h3>${tr("Первоисточник")}</h3>${sourceLink}</section>`:"";
    const content=fields.map((field,index)=>index===headingIndex?"":`<section class="review-field"${attrs(field,index)}><h3>${e(tr(field.label))}${field.editable&&item.status==="PENDING"?`<span class="review-edit-mark" aria-hidden="true">✎</span>`:""}</h3><div class="review-value">${reviewValue(field)}</div></section>`).join("");
    return head(reviewCategory(item.category))+simulation+title+`<div class="tags">${badge(status)}</div>${item.description?`<p class="text-body">${e(item.description)}</p>`:""}<div class="review-content">${choiceHTML}${content}${source}</div>${item.status==="PENDING"&&!(fromChat&&hasChoice)?`<div class="actions review-decisions"><button class="primary" data-review-decision="APPROVED" data-revision="${e(item.revision||'')}">${tr(hasChoice?"Ответить":"Подтвердить")}</button><button data-review-decision="REJECTED" data-revision="${e(item.revision||'')}">${tr(hasChoice?"Отменить":"Отклонить")}</button></div>`:""}`;
  }

  function card(row) {
    const x = row.value;
    let c;
    if (row.important) {
      const kind = ({task: tr("Задача"), delegation: tr("Поручение"), event: tr("Письмо"), result: tr("Итоги встречи")})[row.kind];
      c = {title: x.title || tr("Без темы"), sub: date(x.occurred_at), preview: x.preview, tags: badge(kind)};
    }
    else if (row.reviewCategory) c = {title:x.title, sub:date(x.created_at), preview:x.description, tags:badge(tr("Нужно подтвердить"))+(x.is_simulation?badge(tr("Симуляция")):"")};
    else if (row.kind === "task") c = taskCard(x);
    else if (row.kind === "delegation")
      c = {
        title: x.title,
        sub: `${x.assignee_name || x.assignee_email || tr("Исполнитель не определён")} · ${date(x.due_at)}`,
        preview: x.description,
        tags:
          badge(delegationLabel(x.status)) +
          (!closed(x) && x.due_at && Date.parse(x.due_at) < Date.now()
            ? badge(tr("Просрочено"), "error")
            : ""),
      };
    else if (row.kind === "meeting")
      c = {
        title: x.title,
        sub: interval(x),
        preview: x.location || x.source_label,
        tags: badge(x.all_day ? tr("Весь день") : tr("Встреча"), "blue"),
      };
    else if (row.kind === "result")
      c = {
        title: x.title,
        sub: resultTime(x),
        preview: x.brief_summary || x.summary,
        tags:
          badge(
            label(x.analysis_state),
            x.analysis_state === "FAILED" ? "error" : "green",
          ) +
          (x.supplement_count
            ? badge(tr("Дополнений: {0}", x.supplement_count))
            : "") + (x.needs_summary_send ? badge(tr("Резюме не отправлено"), "warning") : "") +
          (state.tab === "results" && state.resultDay && !x.calendar_meeting_id && x.time_known !== false ? badge(tr("Без связи с календарём")) : ""),
      };
    else if (row.kind === "memory") c = {title:x.title, sub:date(x.updated_at), preview:x.content, tags:badge(memoryStatus(x.status)) + badge(x.project_name || tr("Общая память"))};
    else if (row.kind === "thread")
      c = {
        title: x.title || tr("Без темы"),
        sub: tr("{0} · {1} сообщений · {2}", x.source_label, x.event_count, date(x.last_event_at)),
        preview: x.summary || tr("Резюме ещё не сформировано."),
        tags: "",
      };
    else
      c = {
        title: componentName(x),
        sub: date(x.observed_at),
        preview: tr(x.message || ""),
        tags: badge(label(x.status), C.healthClass(x.status)),
      };
    const unread = (["task","delegation","result"].includes(row.kind)) &&
      Object.prototype.hasOwnProperty.call(x, "viewed_at") && !x.viewed_at;
    return `<button class="item${unread ? " is-new" : ""}${row.kind === "result" && x.needs_summary_send ? " needs-summary-send" : ""}${selectionKey(state.selected) === selectionKey({ kind: row.kind, id: x.id }) ? " selected" : ""}" data-open-kind="${row.kind}" data-open-id="${e(x.id)}" aria-pressed="${selectionKey(state.selected) === `${row.kind}:${x.id}`}"><span class="item-heading"><span class="item-title">${e(c.title)}</span>${unread ? `<span class="new-marker" aria-label="${tr("Новое")}">${tr("Новое")}</span>` : ""}</span><span class="item-meta"><span class="item-sub">${e(c.sub)}</span>${c.tags ? `<span class="tags">${c.tags}</span>` : ""}</span>${c.preview ? `<span class="item-preview">${e(C.plainText(c.preview))}</span>` : ""}</button>`;
  }
  let renderedList = "";
  function renderList() {
    const v = view(),
      scroll = $("list-scroll").scrollTop;
    let group = "";
    const html =
      v.rows
        .map((row) => {
          const next = row.group || "";
          const h = next !== group ? `<div class="group">${e(next)}</div>` : "";
          group = next;
          return h + card(row);
        })
        .join("") ||
      `<div class="empty">${!v.loaded ? (v.failed ? tr("Не удалось загрузить.") : tr("Загрузка…")) : state.q ? tr("По запросу ничего не найдено.") : state.tab === "results" && state.resultDay ? tr("За этот день итогов нет.") : state.tab === "important" ? tr("Важных записей пока нет.") : tr("Здесь пока нет записей.")}</div>`;
    if (html !== renderedList) {
      const focused = document.activeElement?.closest("#list [data-open-id]")
        ?.dataset.openId;
      $("list").innerHTML = html;
      renderedList = html;
      if (focused) {
        [...$("list").querySelectorAll("[data-open-id]")]
          .find((node) => node.dataset.openId === focused)
          ?.focus({ preventScroll: true });
      }
    }
    $("load-more").hidden = !v.hasMore;
    $("count").textContent = v.loaded
      ? tr("{0} записей{1}", v.rows.length, v.hasMore ? tr(" · есть ещё") : "")
      : tr("Загрузка…");
    $("list-scroll").scrollTop = scroll;
  }
  async function loadList({ more = false, quiet = false } = {}) {
    if (!state.configured) return;
    if (state.tab === "chat") {
      listController?.abort();
      ++listSerial;
      listLoading = false;
      if (!state.chat && state.selected) await loadDetail({quiet});
      return;
    }
    const tab = state.tab,
      v = view(),
      resultDay = tab === "results" ? state.resultDay : "",
      signature = `${state.q}|${state.order}|${state.archive}|${$("delegation-assignee").value}|${$("delegation-status").value}|${$("delegation-due").value}|${resultDay}`,
      serial = ++listSerial;
    listController?.abort();
    listController = new AbortController();
    const signal = listController.signal;
    listLoading = true;
    $("load-more").disabled = true;
    if (!quiet) {
      $("count").textContent = tr("Загрузка…");
      errorBox("list-error", "");
    }
    try {
      let rows = [],
        hasMore = false;
      if (tab === "status") {
        const system = state.system;
        paintHealth();
        rows = (system?.components || []).map((value) => ({
          kind: "component",
          value,
          group: tr("Компоненты"),
        }));
      } else if (tab === "review") {
        const page = await api(`/review?${new URLSearchParams({q:state.q,offset:more?v.rows.length:0,limit:100})}`, {signal});
        rows = page.items.map(value => ({kind:value.kind,value,reviewCategory:value.category,group:reviewCategory(value.category)}));
        hasMore = page.has_more;
      } else if (tab === "memory") {
        await loadMemoryProjects();
        const page = await api(`/memory?${new URLSearchParams({project_id:$("memory-project").value, status:$("memory-status").value, kind:$("memory-kind").value, q:state.q, offset:more?v.rows.length:0, limit:30})}`, {signal});
        rows = page.items.map(value => ({kind:"memory",value})); hasMore=page.has_more;
        $("memory-counts").textContent=(page.counts || []).map(x=>`${memoryStatus(x.status)}: ${x.count}`).join(" · ");
      } else if (tab === "tasks") {
        const [tasks, plan] = await Promise.all([
          api(
            `/tasks?${new URLSearchParams({ q: state.q, order: state.order, ...(state.archive ? { archive: "true" } : {}) })}`,
            { signal },
          ),
          state.q || state.archive
            ? Promise.resolve({ meetings: [] })
            : api("/plans/today", { signal }),
        ]);
        rows = [
          ...plan.meetings.map((value) => ({
            kind: "meeting",
            value,
            group: tr("Встречи сегодня"),
          })),
          ...tasks.map((value) => ({ kind: "task", value, group: tr("Задачи") })),
        ];
      } else {
        const path = {
          important: "important",
          meetings: "meetings",
          results: "meeting-results",
          threads: "threads",
          delegations: "delegations",
        }[tab];
        let offset = more ? v.nextOffset || v.rows.length : 0;
        const target = more ? 30 : Math.max(30, v.rows.length);
        const items = [];
        let page;
        do {
          const limit = Math.min(100, target - items.length);
          page = await api(
            `/${path}?${new URLSearchParams({ q: state.q, offset, limit, ...(resultDay ? { day: resultDay } : {}), ...(tab === "delegations" ? { assignee: $("delegation-assignee").value, status: $("delegation-status").value, due: $("delegation-due").value, ...(state.archive ? { archive: "true" } : {}) } : {}) })}`,
            { signal },
          );
          items.push(...page.items);
          offset += page.items.length;
        } while (page.has_more && items.length < target && page.items.length);
        if (serial === listSerial) v.nextOffset = offset;
        rows = items.map((value) => ({
          important: tab === "important",
          kind: {
            delegations: "delegation",
            meetings: "meeting",
            results: "result",
            threads: "thread",
          }[tab] || value.kind,
          value,
          group:
            tab === "meetings"
              ? date(value.starts_at, false)
              : tab === "important"
                ? date(value.occurred_at, false)
                : tab === "results"
                ? date(value.starts_at, false)
                : date(value.last_event_at, false),
        }));
        hasMore = page.has_more;
        if (tab === "delegations" && serial === listSerial) {
          const select = $("delegation-assignee"),
            current = select.value;
          const seen = new Set();
          select.innerHTML =
            `<option value="">${tr("Все исполнители")}</option>` +
            (page.recipients || [])
              .filter((p) => {
                const key = p.assignee_email || p.assignee_name;
                if (!key || seen.has(key)) return false;
                seen.add(key);
                return true;
              })
              .map(
                (p) =>
                  `<option value="${e(p.assignee_email || p.assignee_name)}">${e(p.assignee_name || p.assignee_email)}${p.assignee_name && p.assignee_email ? " · " + e(p.assignee_email) : ""}</option>`,
              )
              .join("");
          select.value = current;
        }
      }
      if (serial !== listSerial) return;
      v.rows = more
        ? [
            ...v.rows,
            ...rows.filter(
              (r) => !v.rows.some((old) => old.kind === r.kind && old.value.id === r.value.id),
            ),
          ]
        : rows;
      v.hasMore = hasMore;
      v.loaded = true;
      v.failed = false;
      v.signature = signature;
      renderList();
      errorBox("list-error", "");
      $("updated").textContent = tr("Обновлено {0}", clock(new Date().toISOString()));
      if (!state.selected && v.rows.length && tab !== "status") {
        state.selected = { kind: v.rows[0].kind, id: v.rows[0].value.id };
        saveLocation(true);
        renderList();
      }
      if (!state.chat) {
        if (tab === "status" && !state.selected) renderSystem();
        else if (state.selected)
          await loadDetail({
            quiet: quiet && selectionKey(state.selected) === state.detailKey,
          });
      }
    } catch (err) {
      if (err.name !== "AbortError" && serial === listSerial) {
        if (!v.loaded) {
          v.failed = true;
          renderList();
        }
        errorBox(
          "list-error",
          failText(err) + (v.loaded ? tr(" Ранее загруженные данные сохранены.") : ""),
          "list",
        );
        $("count").textContent = tr("Не удалось обновить");
      }
    } finally {
      if (serial === listSerial) {
        listLoading = false;
        $("load-more").disabled = false;
      }
    }
  }
  function references(refs) {
    return refs?.length
      ? `<h3>${tr("Источники")}</h3><div class="references">${refs.map((r) => `<button class="source" data-open-kind="${r.meeting_result_id ? "result" : e(r.kind)}" data-open-id="${e(r.meeting_result_id || r.id)}"><strong>[${e(r.key)}] ${e(r.title)}</strong><p class="muted">${e([r.source_label, r.occurred_at ? date(r.occurred_at) : null].filter(Boolean).join(" · "))}</p><div class="item-preview">${e(r.snippet)}</div></button>`).join("")}</div>`
      : "";
  }
  function enhance(container, refs = []) {
    container.querySelectorAll(".markdown pre").forEach((pre) => {
      if (pre.querySelector("[data-chat-copy], [data-copy]")) return;
      const b = document.createElement("button");
      b.type = "button";
      b.className = "copy-code";
      b.dataset.copy = "code";
      b.innerHTML = C.actionIcon("copy");
      b.title = tr("Копировать");
      b.setAttribute("aria-label",b.title);
      pre.prepend(b);
    });
    if (!refs.length) return;
    const byKey = new Map(refs.map((r) => [r.key, r]));
    const walk = document.createTreeWalker(container, NodeFilter.SHOW_TEXT);
    const nodes = [];
    while (walk.nextNode()) {
      const n = walk.currentNode;
      if (
        n.parentElement?.closest(".markdown") &&
        !n.parentElement.closest("pre,code,a,button") &&
        /\[[A-Z]\d+\]/.test(n.textContent)
      )
        nodes.push(n);
    }
    for (const node of nodes) {
      const fragment = document.createDocumentFragment();
      let at = 0;
      for (const match of node.textContent.matchAll(/\[([A-Z]\d+)\]/g)) {
        fragment.append(node.textContent.slice(at, match.index));
        const ref = byKey.get(match[1]);
        if (ref) {
          const b = document.createElement("button");
          b.className = "reference-link";
          b.dataset.openKind = ref.meeting_result_id ? "result" : ref.kind;
          b.dataset.openId = ref.meeting_result_id || ref.id;
          b.textContent = match[0];
          b.title = ref.title;
          fragment.append(b);
        } else fragment.append(match[0]);
        at = match.index + match[0].length;
      }
      fragment.append(node.textContent.slice(at));
      node.replaceWith(fragment);
    }
  }
  function sourceHTML(s) {
    if (!s)
      return `<p class="muted">${tr("Исходное сообщение отсутствует.")}</p>`;
    const resources = (s.external_context || []).map(item => `<li><strong>${e(item.title || item.reference)}</strong> · ${e(item.relation || "")}${item.state === "READY" ? ` · ${tr("Получено")}${item.version ? ` · ${e(item.version)}` : ""}${item.content ? `<p class="text-body">${e(item.content)}</p>` : ""}${item.analysis ? `<h5>${tr("Вывод по связанным материалам")}</h5>${markdown(item.analysis)}` : ""}${link(item.url, tr("Открыть источник ↗"))}` : ` · ${e(({WAITING: tr("Ожидание доступа"), CHECK_PENDING: tr("Проверка доступа"), CHECKING: tr("Проверка доступа"), GET_PENDING: tr("Загрузка"), GETTING: tr("Загрузка"), MISSING: tr("Источник не подключён"), DENIED: tr("Нет прав"), NOT_FOUND: tr("Ресурс не найден")})[item.state] || item.state)}${item.detail ? `: ${e(item.detail)}` : ""}`}</li>`).join("");
    return `<article class="source"><div class="eyebrow">${e(s.source_label || s.source_id || tr("Первоисточник"))}</div><h3>${e(s.subject || tr("Без темы"))}</h3><p class="muted">${e(s.author || tr("Автор не указан"))} · ${e(date(s.occurred_at))} · ${e({ INCOMING: tr("Входящее"), OUTGOING: tr("Исходящее"), INTERNAL: tr("Внутреннее") }[s.direction] || s.direction || "")}</p>${s.analysis_error ? `<p class="${s.analysis_state === "WAITING_RESOURCE" ? "muted" : "inline-error"}">${e(s.analysis_error)}</p>` : ""}${people(s.participants)}<div class="text-body">${e(s.body || tr("Текст отсутствует"))}</div>${resources && s.context_summary ? `<h4>${tr("Вывод по связанным материалам")}</h4>${markdown(s.context_summary)}` : ""}${resources ? `<h4>${tr("Связанные материалы")}</h4><ul>${resources}</ul>` : ""}${link(s.source_url, tr("Открыть в источнике ↗"))}</article>`;
  }
  function actionSourcesHTML(sources) {
    if (!sources?.length) return "";
    return `<h3>${tr("Исходные сообщения")}</h3>${sources.map(source=>`<article class="source"><p class="muted">${e(source.author || tr("Автор не указан"))} · ${e(date(source.occurred_at))}</p><div class="text-body">${e(source.evidence)}</div>${openButton("event",source.event_id,tr("Открыть сообщение"))}</article>`).join("")}`;
  }
  function taskSourcesHTML(sources) {
    if(!sources?.length)return `<p class="muted">${tr("Исходное сообщение отсутствует.")}</p>`;
    return sources.map(source=>`<article class="source task-source-card"><div class="eyebrow">${e(source.source_label||tr("Первоисточник"))}</div><h4>${e(source.subject||tr("Без темы"))}</h4><p class="muted">${e(source.author||tr("Автор не указан"))} · ${e(date(source.occurred_at))}</p><p><span class="muted">${source.summary_kind==='summary'?tr("Краткое описание"):tr("Фрагмент текста")}:</span> ${e(String(source.summary||'').replace(/\s+/g,' ').slice(0,420))}</p><div class="actions">${openButton(source.thread_id?'thread':'event',source.thread_id||source.id,source.thread_id?tr("Открыть переписку"):tr("Открыть сообщение"))}${source.thread_id?openButton('event',source.id,tr("Сообщение-основание")):''}</div></article>`).join('');
  }
  function importanceButton(record) {
    if (typeof record.important !== "boolean") return "";
    const { important } = record;
    return `<button type="button" data-action="importance" aria-pressed="${important}"><span aria-hidden="true">${important ? "★" : "☆"}</span> ${tr("Важно")}</button>`;
  }
  function taskHTML(data) {
    const t = data.task;
    if(t.merged_into_id)return head(tr("Задача"))+`<h2>${e(t.title)}</h2><div class="callout">${tr("Объединена с основной задачей")}</div>${openButton('task',t.merged_into_id,tr("Открыть основную задачу"))}${t.description?`<h3>${tr("Исходное описание")}</h3>${markdown(t.description)}`:''}<h3>${tr("Первоисточники")}</h3>${taskSourcesHTML(data.sources)}`;
    const rejectButton = `<button data-action="reject" title="${tr("Отказаться от задачи")}" aria-label="${tr("Отказаться от задачи")}">${tr("Отменить")}</button>`;
    return (
      head(tr("Задача")) +
      `<h2>${e(t.title)}</h2><div class="actions"><button data-action="edit-task">${tr("Изменить задачу")}</button>${importanceButton(t)}${data.source?.analysis_action_available && !closed(t) ? `<button data-action="repeat-source-analysis" ${data.source.manual_analysis_result === "pending" ? "disabled" : ""}>${tr("Повторить анализ")}</button>` : ""}${!closed(t) ? `${t.status === "NEEDS_CONFIRMATION" ? `<button class="primary" data-action="confirm">${tr("Подтвердить")}</button>` : `<button class="primary" data-action="complete">${tr("✓ Завершить")}</button>`}${rejectButton}<button data-action="remind">${tr("◷ Напомнить")}</button>` : ""}${diagnosticAction("task", data)}</div>${data.source?.manual_analysis_result === "no_changes" ? `<p class="muted">${tr("Новых изменений нет")}</p>` : data.source?.manual_analysis_result === "pending" ? `<p class="muted">${tr("Анализ ожидается")}</p>` : ""}<div class="tags">${badge(priorities[t.priority], t.priority.toLowerCase())}${badge(label(t.status))}</div>${t.edited_at ? `<p class="muted">${tr("Последнее редактирование: {0}", e(date(t.edited_at)))}</p>` : ""}<div class="facts">${fact(tr("Срок"), e(t.due_at ? date(t.due_at) : tr("Без срока")))}${fact(tr("Статус"), e(label(t.status)))}${fact(tr("Приоритет"), e(priorities[t.priority]))}${fact(tr("Рейтинг"), e(t.ranking_score.toFixed(2)))}</div><h3>${tr("Что нужно сделать")}</h3>${t.description ? markdown(t.description) : `<p class="muted">${tr("Описание не указано.")}</p>`}${t.ranking_reasons.length ? `<h3>${tr("Почему задача в плане")}</h3><ul>${t.ranking_reasons.map((r) => `<li>${e(r)}</li>`).join("")}</ul>` : ""}${t.evidence ? `<h3>${tr("Основание назначения")}</h3><div class="callout text-body">${e(t.evidence)}</div>` : ""}<h3>${tr("Напоминания")}</h3>${t.reminders.length ? `<ul>${t.reminders.map((r) => `<li>${e(date(r.remind_at))} · ${r.sent_at ? tr("Отправлено") : r.enabled ? tr("Запланировано") : tr("Отключено")} ${!r.sent_at ? `<button class="link-button" data-remove-reminder="${e(r.id)}">${tr("Удалить")}</button>` : ""}</li>`).join("")}</ul>` : `<p class="muted">${tr("Напоминания не установлены.")}</p>`}<h3>${tr("Первоисточники")}</h3>${taskSourcesHTML(data.sources || (data.source?[{...data.source,summary:data.source.context_summary||data.source.body}]:[]))}${data.merged_tasks?.length?`<h3>${tr("Объединённые задачи")}</h3>${data.merged_tasks.map(x=>`<article class="source">${openButton('task',x.id,x.title)}</article>`).join('')}`:''}`
    );
  }
  function taskEditorHTML(data) {
    const t = data.task;
    return head(tr("Изменить задачу")) +
      `<form id="task-edit-form" class="result-editor task-editor" data-task-id="${e(t.id)}"><label for="task-edit-title">${tr("Название")}<input id="task-edit-title" maxlength="500" required value="${e(t.title)}"></label><label class="task-description" for="task-edit-description">${tr("Описание")}<textarea id="task-edit-description" maxlength="30000">${e(t.description || "")}</textarea></label><div class="result-editor-secondary"><label for="task-edit-priority">${tr("Приоритет")}<select id="task-edit-priority">${Object.entries(priorities).map(([value, title]) => `<option value="${value}" ${value === t.priority ? "selected" : ""}>${e(title)}</option>`).join("")}</select></label><label for="task-edit-due">${tr("Срок (необязательно)")}<input id="task-edit-due" type="datetime-local" value="${e(dateInput(t.due_at))}"></label></div><p id="task-edit-error" class="inline-error" role="alert" hidden></p><div class="actions result-editor-actions"><button type="submit" class="primary">${tr("Сохранить")}</button><button type="button" data-action="cancel-task-edit">${tr("Отмена")}</button></div></form>`;
  }
  function delegationHTML(d) {
    return (
      head(tr("Поручение · выявлено ИИ")) +
      `<h2>${e(d.title)}</h2><div class="actions">${importanceButton(d)}</div><div class="tags">${badge(delegationLabel(d.status))}</div><div class="facts">${fact(tr("Исполнитель"), e(d.assignee_name || d.assignee_email || tr("Не определён")))}${fact("Email", e(d.assignee_email))}${fact(tr("Срок"), e(date(d.due_at)))}</div>${markdown(d.description || "")}<h3>${tr("Ожидаемый результат")}</h3>${markdown(d.expected_result || tr("Не указан"))}<h3>${tr("Основание")}</h3><div class="text-body">${e(d.evidence)}</div>${actionSourcesHTML(d.source_messages)}${openButton("event", d.source_event_id, tr("Открыть исходное письмо"))}<h3>${tr("Изменить статус")}</h3><div class="actions">${["ASSIGNED", "IN_PROGRESS", "IN_REVIEW", "COMPLETED", "CANCELLED"].map((s) => `<button data-delegation-status="${s}" ${s === d.status ? "disabled" : ""}>${s === "COMPLETED" ? tr("Принять результат") : e(delegationLabel(s))}</button>`).join("")}${diagnosticAction("delegation", d)}</div><h3>${tr("История изменений")}</h3>${(d.history || []).map((h) => `<article class="source"><strong>${e(h.new_assignee_name || h.new_assignee_email ? `${h.old_assignee_name || h.old_assignee_email || tr("Не определён")} → ${h.new_assignee_name || h.new_assignee_email}` : (h.old_status ? delegationLabel(h.old_status) + " → " : "") + delegationLabel(h.new_status))}</strong><p>${e(date(h.created_at))} · ${h.actor === "USER" ? tr("Пользователь") : tr("ИИ")}</p><div class="text-body">${e(h.explanation)}</div>${openButton("event", h.source_event_id, tr("Письмо-основание"))}</article>`).join("")}`
    );
  }
  function meetingHTML(data) {
    const m = data.meeting,
      pending = ["PENDING", "PROCESSING"].includes(data.status),
      ended =
        ["CANCELLED", "ENDED"].includes(data.status) ||
        Date.parse(m.ends_at) <= Date.now();
    return (
      head(tr("Подготовка к встрече")) +
      `<h2>${e(m.title)}</h2><div class="tags">${badge(label(data.status), pending ? "blue" : data.status === "FAILED" ? "error" : "green")}${data.needs_summary_send ? badge(tr("Резюме не отправлено"), "warning") : ""}</div><div class="facts">${fact(tr("Время · {0}", state.zone), e(interval(m)))}${fact(tr("Организатор"), people(m.organizer ? [m.organizer] : []))}${fact(tr("Место"), e(m.location))}${fact(tr("Подключение"), link(m.mts_link_url, tr("Открыть встречу ↗")))}</div><h3>${tr("Участники")}</h3>${m.attendees.length ? people(m.attendees) : `<p class="muted">${tr("Участники не указаны.")}</p>`}<div class="actions">${!ended ? `<button class="primary" data-action="context" ${pending ? "disabled" : ""}>${pending ? tr("Контекст готовится…") : data.summary ? tr("Обновить контекст") : tr("Создать контекст")}</button>` : ""}</div>${openButton("event", m.source_event_id, tr("Открыть приглашение"))}${openButton("result", data.meeting_result_id, tr("Итоги встречи"))}${data.generated_at ? `<p class="muted">${tr("Подготовлено")} ${e(date(data.generated_at))}${pending ? tr(" · показана предыдущая версия") : ""}${data.stale ? tr(" · встреча изменилась, контекст устарел") : ""}</p>` : ""}${data.error ? `<p class="inline-error">${e(data.error)}</p>` : ""}${data.summary ? markdown(data.summary) : `<div class="callout">${ended ? tr("Сохранённого контекста нет.") : pending ? tr("Подготовка продолжается на сервере. Можно выбрать другую запись.") : tr("Контекст пока не запрашивался. Нажмите «Создать контекст», чтобы подготовить материалы.")}</div>`}${references(data.references)}`
    );
  }
  function resultDelivery(x) {
    const status = x.send_status || "NOT_SENT";
    const labels = {NOT_SENT: tr("Резюме не отправлено"), PENDING: tr("Письмо в очереди"), SENDING: tr("Письмо обрабатывается"), DRAFT: tr("Черновик создан в Exchange"), SENT: tr("Резюме отправлено"), UNKNOWN: tr("Статус отправки требует проверки"), FAILED: tr("Ошибка подготовки письма")};
    const detail = x.sent_at ? ` · ${tr("Последняя отправка: {0}", date(x.sent_at))}` : "";
    const delivery = status === "NOT_SENT" && !x.is_organizer ? "" : `<p class="muted">${e(labels[status] || status)}${e(detail)}</p>`;
    return `${delivery}${x.send_error ? `<p class="inline-error">${e(x.send_error)}</p>` : ""}${x.last_edited_at ? `<p class="muted">${tr("Последнее редактирование: {0}", e(date(x.last_edited_at)))}</p>` : ""}`;
  }
  function resultHTML(x) {
    const topActions = `<div class="actions"><button data-action="edit-result">${tr("Редактировать результаты")}</button>${importanceButton(x)}${x.analysis_state === "FAILED" ? `<button data-action="reanalyze-event" data-event-id="${e(x.source_event_id)}">${tr("Обработать заново")}</button>` : ""}${["email_followup", "mts_transcript"].includes(x.origin_type) ? `<button data-action="link-meeting">${tr("Связать с календарной встречей")}</button>` : ""}${diagnosticAction("result", x)}</div>${openButton("meeting", x.calendar_meeting_id, tr("Календарная встреча"))}`;
    const originalAction = `<div class="actions">${openButton("event", x.source_event_id, tr("Открыть полный оригинал"))}${x.origin_type === "mts_transcript" ? `<a href="/admin/terminology?transcript=${encodeURIComponent(x.source_event_id || "")}">Проверить терминологию</a>` : ""}</div>`;
    return (
      head(tr("Итоги встречи")) +
      `<h2>${e(x.title)}</h2>${topActions}<p class="muted">${e(resultTime(x))} · ${e(x.source_label)}</p><div class="tags">${badge(label(x.analysis_state), x.analysis_state === "FAILED" ? "error" : "green")}</div>${resultDelivery(x)}<h3>${tr("Участники")}</h3>${x.participants.length ? people(x.participants) : `<p class="muted">${tr("Участники не указаны.")}</p>`}<h3>${tr("Резюме")}</h3>${x.summary ? markdown(x.summary) : `<p class="muted">${x.analysis_state === "COMPLETED" ? tr("Резюме отсутствует.") : x.analysis_state === "FAILED" ? tr("Анализ завершился ошибкой.") : tr("Анализ ещё не завершён.")}</p>`}<h3>${tr("Решения")}</h3>${x.decisions.length ? markdown(x.decisions.map((v) => `- ${v}`).join("\n")) : `<p class="muted">${tr("Решения не выделены.")}</p>`}<h3>${tr("Договорённости")}</h3>${x.agreements.length ? markdown(x.agreements.map((v) => `- ${v}`).join("\n")) : `<p class="muted">${tr("Договорённости не выделены.")}</p>`}${originalAction}${x.participant_summaries.length ? `<h3>${tr("Дополнения участников")}</h3>` : ""}${x.participant_summaries.map((p) => `<article class="source"><strong>${e(p.author || tr("Автор не указан"))}</strong><p class="muted">${e(p.source_label)} · ${e(date(p.occurred_at))}</p>${markdown(p.summary)}${p.decisions.length ? `<h4>${tr("Решения")}</h4>${markdown(p.decisions.map((v) => `- ${v}`).join("\n"))}` : ""}${p.agreements.length ? `<h4>${tr("Договорённости")}</h4>${markdown(p.agreements.map((v) => `- ${v}`).join("\n"))}` : ""}${openButton("event", p.source_event_id, tr("Открыть оригинал дополнения"))}</article>`).join("")}`
    );
  }
  function resultEditorHTML(x) {
    return head(tr("Редактировать результаты")) +
      `<form id="result-edit-form" class="result-editor" data-result-id="${e(x.id)}"><h2>${e(x.title)}</h2><div class="actions result-editor-actions"><button type="submit">${tr("Сохранить")}</button><button type="submit" class="primary" data-save-send ${x.calendar_meeting_id ? "" : `disabled title="${e(tr("Сначала свяжите итоги с календарной встречей"))}"`}>${tr("Сохранить и отправить")}</button><button type="button" data-action="cancel-result-edit">${tr("Отмена")}</button></div><p id="result-edit-error" class="inline-error" role="alert" hidden></p><label for="result-edit-summary">${tr("Резюме")}<textarea id="result-edit-summary" maxlength="30000">${e(x.summary || "")}</textarea></label><div class="result-editor-secondary"><label for="result-edit-decisions">${tr("Решения · по одному в строке")}<textarea id="result-edit-decisions">${e((x.decisions || []).join("\n"))}</textarea></label><label for="result-edit-agreements">${tr("Договорённости · по одной в строке")}<textarea id="result-edit-agreements">${e((x.agreements || []).join("\n"))}</textarea></label></div></form>`;
  }
  function threadHTML(x) {
    const chatSummary = String(x.topic_summary_target_version || x.topic_summary_version || "").startsWith("chat-summary-v1:");
    const topics = chatSummary ? [] : Array.isArray(x.topics) ? x.topics : [];
    const changes = chatSummary ? [] : Array.isArray(x.topic_changes) ? x.topic_changes : [];
    const referenceList = (items) => (items || []).map((item) =>
      `<li><span>${e(item.text)}</span>${openButton("event", item.event_id, tr("Открыть письмо"))}</li>`).join("");
    const section = (title, items) => items?.length
      ? `<section><h4>${tr(title)}</h4><ul class="topic-references">${referenceList(items)}</ul></section>` : "";
    const history = (items) => items.map((item) =>
      `<li><span class="muted">${e(date(item.occurred_at))}</span> ${e(item.text)}${openButton("event", item.event_id, tr("Открыть письмо"))}</li>`).join("");
    const topicCards = topics.map((topic) => {
      const related = changes.filter((item) => item.topic === topic.title);
      return `<article class="source thread-topic"><h3>${e(topic.title)}</h3><h4>${tr("Текущее состояние")}</h4>${markdown(topic.current_state || "")}${section("Решения", topic.decisions)}${section("Открытые вопросы", topic.open_questions)}${section("Следующие шаги", topic.next_steps)}${related.length ? `<section><h4>${tr("История изменений")}</h4><ul class="topic-references">${history(related)}</ul></section>` : ""}</article>`;
    }).join("");
    const unmatched = changes.filter((item) => !topics.some((topic) => topic.title === item.topic));
    const status = x.topic_summary_status === "FAILED" ? `<p class="inline-error">${e(x.topic_summary_error || tr("Не удалось обновить резюме переписки"))}</p>`
      : x.topic_summary_status === "PROCESSING" ? `<p class="muted">${tr("Резюме переписки обновляется")}</p>`
      : x.topic_summary_status !== "READY" ? `<p class="muted">${tr("Резюме переписки подготавливается")}</p>` : "";
    return head(tr("Переписка")) +
      `<h2>${e(x.title || tr("Без темы"))}</h2><p class="muted">${e(x.source_label)} · ${x.event_count} ${tr("сообщений ·")} ${e(date(x.first_event_at))} — ${e(date(x.last_event_at))}</p>${people(x.participants)}` +
      `<h3>${tr("Текущий итог")}</h3>${x.topic_summary_version ? markdown(x.summary || "") : status || `<p class="muted">${tr("Резюме ещё не сформировано.")}</p>`}${x.topic_summary_version ? status : ""}` +
      (chatSummary || (!topics.length && !changes.length) ? "" : `<h3>${tr("Темы переписки")}</h3>${topicCards || `<p class="muted">${tr("Темы пока не выделены")}</p>`}`) +
      `${unmatched.length ? `<h3>${tr("Другие изменения")}</h3><ul class="topic-references">${history(unmatched)}</ul>` : ""}` +
      `<h3>${tr("Сообщения · сначала новые")}</h3>${x.events.map((ev) => `<article class="source"><strong>${e(ev.subject || tr("Без темы"))}</strong><p class="muted">${e(ev.author || tr("Автор не указан"))} · ${e(date(ev.occurred_at))}</p>${ev.analysis_error ? `<p class="inline-error" role="alert">${e(ev.analysis_error)}</p>` : ""}<div class="text-body">${e(ev.preview)}</div>${openButton("event", ev.id, tr("Читать полное сообщение"))}</article>`).join("")}<p class="muted">${tr("Показано")} ${x.events.length} ${tr("из")} ${x.event_count}</p>${x.has_more_events ? `<button data-action="more-events">${tr("Загрузить следующие сообщения")}</button>` : ""}`;
  }
  function formatMetric(value) {
    return typeof value === "number"
      ? value.toLocaleString((globalThis.SecretaryI18n?.locale || "ru-RU"), { maximumFractionDigits: 2 })
      : value;
  }
  function statusMetrics(metrics, definitions, summary = false) {
    if (Array.isArray(definitions)) {
      return definitions.filter(d => (!summary || d.summary) && (typeof metrics?.[d.key] === "number" || d.show_unknown))
        .map(d => {
          const options = { maximumFractionDigits: d.format === "integer" ? 0 : 2 };
          const known = typeof metrics?.[d.key] === "number";
          let value = !known ? "—" : Number(metrics[d.key]).toLocaleString(globalThis.SecretaryI18n?.locale || "ru-RU", options);
          if (known && metrics[`${d.key}_estimated`]) value = "≈ " + value;
          if (d.format === "percent") value += "%";
          if (d.unit) value += " " + tr(d.unit);
          return [tr(d.label), value];
        });
    }
    // Old external components may not have a presentation declaration yet.
    return Object.entries(metrics || {}).filter(([key]) => !["events_failed", "chat_failed", "contexts_failed", "paused"].includes(key))
      .sort(([a], [b]) => a.localeCompare(b));
  }
  function metricsHTML(metrics, definitions) {
    return `<div class="metrics">${statusMetrics(metrics, definitions)
      .map(([key, value]) => `<div class="metric"><strong class="numbers">${e(formatMetric(value))}</strong><span>${e(key)}</span></div>`)
      .join("")}</div>`;
  }
  function queueHTML(metrics) {
    if (!metrics || metrics.events_total == null) return "";
    const n = (key) => Math.max(0, Number(metrics[key]) || 0);
    const fmt = (value, digits = 0) =>
      new Intl.NumberFormat((globalThis.SecretaryI18n?.locale || "ru-RU"), { maximumFractionDigits: digits }).format(
        value,
      );
    const total = n("events_total"),
      completed = n("events_completed"),
      excluded = n("events_excluded"),
      failed = n("events_failed");
    const done = Math.min(total, metrics.events_finished == null ? completed + excluded + failed : n("events_finished")),
      percent = total ? Math.min(100, (done / total) * 100) : 0;
    const cards = [
      [tr("Ожидают"), fmt(n("events_pending")), "queue-waiting"],
      [tr("В обработке"), fmt(n("events_processing")), "queue-active"],
      [tr("Успешно"), fmt(completed), "queue-done"],
      ...(failed ? [[tr("С ошибкой"), fmt(failed), "queue-errors"]] : []),
      [
        tr("Скорость · событий/мин"),
        fmt(n("events_rate_per_minute"), 2),
        "queue-rate",
      ],
    ];
    return `<section class="queue-panel" aria-label="${tr("Очередь обработки")}">
      <div class="queue-heading"><h3>${tr("Очередь обработки")}</h3><span class="tag ${state.statusLive ? "green" : "error"}" role="status">${state.statusLive ? tr("В реальном времени") : tr("Нет связи · данные устарели")}</span></div>
      <p class="muted">${tr("Письма и события встреч · всего")} ${fmt(total)}</p>
      <div class="queue-cards">${cards.map(([title, value, cls]) => `<div class="queue-card ${cls}"><span>${title}</span><strong class="numbers">${value}</strong></div>`).join("")}</div>
      <h4>${tr("Фоновая обработка")}</h4>
      <div class="queue-cards">${[
        [tr("Темы переписок · ожидают"), n("topics_pending")],
        [tr("Темы переписок · обрабатываются"), n("topics_processing")],
        [tr("Ожидают слота LLM"), n("llm_waiting")],
        [tr("Выполняются в LLM"), n("llm_running")],
      ].map(([title, value]) => `<div class="queue-card"><span>${title}</span><strong class="numbers">${fmt(value)}</strong></div>`).join("")}</div>
      <div class="queue-progress-label"><span>${total ? tr("Завершено {0} из {1}", fmt(done), fmt(total)) : tr("Очередь писем пуста")}</span><strong>${fmt(percent, 1)}%</strong></div>
      <progress class="queue-progress" max="${total || 1}" value="${Math.min(done, total)}" aria-label="${tr("Доля разобранных событий")}"></progress>
      <div class="queue-legend"><span>${tr("Исключено фильтрами:")} ${fmt(excluded)}</span><span>${tr("Отменено")}: ${fmt(n("events_cancelled"))}</span><span>${tr("Ожидают повтора:")} ${fmt(n("events_retry_waiting"))}</span><span>${tr("Дополнительная проверка задач:")} ${fmt(n("task_checks_pending"))}</span><span>${tr("Повтор тем переписок:")} ${fmt(n("topics_retry_waiting"))}</span></div>
      <p class="queue-note muted">${tr("Скорость за последние 15 минут: завершено")} ${fmt(n("events_completed_last_15m"))} ${tr("событий.")} ${n("events_rate_per_minute") ? tr("Неудачные попытки и исключённые события в скорость не входят.") : tr("За это время завершений не было; текущий анализ ещё может выполняться.")}</p>
    </section>${indexingQueueHTML(metrics)}`;
  }
  function indexingQueueHTML(metrics) {
    if (metrics?.rag_total == null) return "";
    const n = key => Math.max(0, Number(metrics[key]) || 0);
    const fmt = value => new Intl.NumberFormat(globalThis.SecretaryI18n?.locale || "ru-RU").format(value);
    const total = n("rag_total"), ready = n("rag_ready");
    const cards = [
      [tr("Ожидают"), n("rag_pending"), "queue-waiting"],
      [tr("В обработке"), n("rag_processing"), "queue-active"],
      [tr("Проиндексировано"), ready, "queue-done"],
      [tr("С ошибкой"), n("rag_failed"), "queue-errors"],
    ];
    return `<section class="queue-panel indexing-queue" aria-label="${tr("Индексация")}">
      <div class="queue-heading"><h3>${tr("Индексация")}</h3><span class="tag ${state.statusLive ? "green" : "error"}" role="status">${state.statusLive ? tr("В реальном времени") : tr("Нет связи · данные устарели")}</span></div>
      <p class="muted">${tr("Документы базы знаний · всего")} ${fmt(total)}</p>
      <div class="queue-cards">${cards.map(([title, value, cls]) => `<div class="queue-card ${cls}"><span>${title}</span><strong class="numbers">${fmt(value)}</strong></div>`).join("")}</div>
      <div class="queue-progress-label"><span>${total ? tr("Проиндексировано {0} из {1}", fmt(ready), fmt(total)) : tr("Очередь индексации пуста")}</span></div>
      <progress class="queue-progress" max="${total || 1}" value="${Math.min(ready, total)}" aria-label="${tr("Доля проиндексированных документов")}"></progress>
      <div class="queue-legend"><span>${tr("Ожидают повтора:")} ${fmt(n("rag_retry_waiting"))}</span><span>${tr("Ожидают актуального содержимого:")} ${fmt(n("rag_stale"))}</span></div>
      <h4>${tr("Чтение файлов")}</h4>
      <div class="queue-cards">${[
        [tr("Ожидают чтения"), n("rag_files_pending")],
        [tr("Читаются"), n("rag_files_processing")],
        [tr("Ошибок чтения"), n("rag_files_failed")],
      ].map(([title, value]) => `<div class="queue-card"><span>${title}</span><strong class="numbers">${fmt(value)}</strong></div>`).join("")}</div>
      <p class="queue-note muted">${tr("Индексация включает анализ документов и обновление памяти, если они включены, и создание эмбеддингов. Чтение файлов учитывается отдельно.")}</p>
    </section>`;
  }
  function llmMetricsHTML(metrics) {
    const title = tr("Эффективность LLM");
    const rows = metrics?.rows || [];
    if (!rows.length) return `<section class="llm-metrics"><h3>${title}</h3><p class="muted">${tr("Метрики появятся после первого запроса к LLM.")}</p></section>`;
    const empty = () => ({count: 0, success: 0, duration: 0, wait: 0, http: 0});
    const total = empty(), groups = new Map(), outcomes = new Map();
    const hours = Array.from({length: 24}, (_, i) => ({...empty(), time: new Date(new Date(metrics.since).getTime() + i * 3600000)}));
    const add = (v, r) => {
      v.count += Number(r.attempts) || 0;
      if (r.outcome === "success") v.success += Number(r.attempts) || 0;
      for (const [key, field] of [["duration", "duration_ms"], ["wait", "wait_ms"], ["http", "http_requests"]]) v[key] += Number(r[field]) || 0;
    };
    for (const r of rows) {
      add(total, r);
      const index = Math.floor((new Date(r.hour) - new Date(metrics.since)) / 3600000);
      if (hours[index]) add(hours[index], r);
      const key = JSON.stringify([r.provider, r.model, r.request_type]);
      if (!groups.has(key)) groups.set(key, {...empty(), label: `${r.provider} · ${r.model} · ${r.request_type || tr("Свободный ответ")}`});
      add(groups.get(key), r);
      outcomes.set(r.outcome, (outcomes.get(r.outcome) || 0) + Number(r.attempts));
    }
    const avg = v => v.count ? Math.max(0, v.duration - v.wait) / v.count / 1000 : 0;
    const percent = v => v.count ? `${(100 * v.success / v.count).toFixed(1)}%` : "—";
    const max = Math.max(1, ...hours.map(v => v.count));
    const bars = hours.map((v, i) => {
      const x = 32 + i * 25, good = 130 * v.success / max, bad = 130 * (v.count - v.success) / max;
      return `<g><title>${e(date(v.time))}: ${v.success}/${v.count} · ${avg(v).toFixed(1)} ${tr("с")}</title><rect x="${x}" y="${150-good}" width="18" height="${good}" class="llm-success"/><rect x="${x}" y="${150-good-bad}" width="18" height="${bad}" class="llm-error"/>${i % 4 === 0 ? `<text x="${x}" y="170">${e(v.time.toLocaleTimeString(undefined,{hour:"2-digit",minute:"2-digit"}))}</text>` : ""}</g>`;
    }).join("");
    const maxTime = Math.max(1, ...hours.map(avg));
    const points = hours.map((v,i) => v.count ? `<circle cx="${41+i*25}" cy="${150-130*avg(v)/maxTime}" r="4"><title>${e(date(v.time))}: ${avg(v).toFixed(1)} ${tr("с")}</title></circle>` : "").join("");
    const labels = {provider_error: tr("Ошибки движка модели"), timeout: tr("Таймауты"), token_limit: tr("Лимит ответа"), context_limit: tr("Лимит контекста"), invalid_response: tr("Ошибки формата"), http_error: tr("Ошибки HTTP"), connection_error: tr("Ошибки соединения"), cancelled: tr("Отменено")};
    return `<section class="llm-metrics"><h3>${title}</h3><p class="muted">${tr("Текущий час и предыдущие 23 часа. Повтор LLM считается отдельной попыткой; время ответа включает сетевые повторы, но не ожидание свободного слота. Успех означает получение ответа нужного формата, а не оценку правильности решения.")}</p>
      <div class="facts">${fact(tr("Успешных ответов"), percent(total))}${fact(tr("Попыток"), total.count)}${fact(tr("Среднее время ответа"), `${avg(total).toFixed(1)} ${tr("с")}`)}${fact(tr("Ожидание слота"), `${(total.wait / total.count / 1000).toFixed(1)} ${tr("с")}`)}${fact(tr("HTTP-запросов"), total.http)}</div>
      <h4>${tr("Ответы по часам")}</h4><p class="llm-legend"><span class="llm-good">${tr("Успешно")}: ${total.success}</span> · <span class="llm-bad">${tr("Ошибки и отмены")}: ${total.count-total.success}</span></p>
      <svg class="llm-chart" viewBox="0 0 650 185" role="img" aria-label="${title}"><text x="0" y="20">${max}</text><text x="0" y="150">0</text>${bars}</svg>
      <h4>${tr("Среднее время ответа по часам, с")}</h4><svg class="llm-chart llm-time" viewBox="0 0 650 175" role="img" aria-label="${tr("Среднее время ответа")}"><text x="0" y="20">${maxTime.toFixed(1)}</text><text x="0" y="150">0</text>${points}${hours.filter((_,i)=>i%4===0).map((v,i)=>`<text x="${32+i*100}" y="170">${e(v.time.toLocaleTimeString(undefined,{hour:"2-digit",minute:"2-digit"}))}</text>`).join("")}</svg>
      <p>${Object.entries(labels).map(([key,label]) => `${label}: ${outcomes.get(key) || 0}`).join(" · ")}</p>
      <div class="table-wrap"><table><thead><tr><th>${tr("Модель / тип запроса")}</th><th>${tr("Попыток")}</th><th>${tr("Успешных ответов")}</th><th>${tr("Среднее время ответа")}</th></tr></thead><tbody>${Array.from(groups.values()).map(v=>`<tr><td>${e(v.label)}</td><td>${v.count}</td><td>${percent(v)}</td><td>${avg(v).toFixed(1)} ${tr("с")}</td></tr>`).join("")}</tbody></table></div></section>`;
  }

  function tokenCount(value, estimated = false) {
    return value == null ? "—" : `${estimated ? "≈ " : ""}${new Intl.NumberFormat().format(Number(value) || 0)}`;
  }

  function llmTokenUsageHTML(usage) {
    if (!usage?.periods) return "";
    const period = usage.periods[state.tokenPeriod] || usage.periods.day;
    if (!period) return "";
    const total = period.total || {};
    const number = (row, field) => {
      const unknown = Number(row.requests) > 0 && !Number(row.counted_requests);
      return tokenCount(unknown ? null : Number(row[field]) || 0, Number(row[field === "input_tokens" ? "input_estimated_requests" : "output_estimated_requests"]) > 0);
    };
    const combined = row => tokenCount(Number(row.requests) > 0 && !Number(row.counted_requests) ? null : (Number(row.input_tokens) || 0) + (Number(row.output_tokens) || 0), Number(row.estimated_requests) > 0);
    const connection = row => row.connection_id === "default" ? tr("Модель по умолчанию") : row.connection_id === "embedding" ? tr("Модель эмбеддингов") : row.connection_label || row.connection_id;
    const table = (title, rows, dimension) => `<h4>${tr(title)}</h4><div class="table-wrap"><table><thead><tr><th>${tr(dimension === "connection" ? "Подключение" : "Вид запроса")}</th><th>${tr("Запросов")}</th><th>${tr("Входные токены")}</th><th>${tr("Выходные токены")}</th><th>${tr("Всего токенов")}</th><th>${tr("Без счётчиков")}</th></tr></thead><tbody>${rows.length ? rows.map(row => `<tr><td>${e(dimension === "connection" ? connection(row) : tr(usage.request_types?.[row.request_type] || row.request_type))}</td><td>${tokenCount(row.requests)}</td><td>${number(row,"input_tokens")}</td><td>${number(row,"output_tokens")}</td><td>${combined(row)}</td><td>${tokenCount(Math.max(0,Number(row.requests)-Number(row.counted_requests)))}</td></tr>`).join("") : `<tr><td colspan="6">${tr("За выбранный период запросов нет.")}</td></tr>`}</tbody></table></div>`;
    return `<section class="llm-token-usage"><h3>${tr("Потребление токенов")}</h3><div class="actions" role="group" aria-label="${tr("Период статистики")}">${[["day","За 24 часа"],["week","За 7 дней"],["month","За 30 дней"]].map(([id,label]) => `<button type="button" data-token-period="${id}" aria-pressed="${state.tokenPeriod === id}" class="${state.tokenPeriod === id ? "primary" : ""}">${tr(label)}</button>`).join("")}</div><p class="muted">${tr("Учтены завершённые попытки, включая ошибки и повторы. ≈ — приблизительный подсчёт. Старые запросы без счётчиков показаны отдельно.")}</p><div class="facts">${fact(tr("Запросов"),tokenCount(total.requests || 0))}${fact(tr("Входные токены"),number(total,"input_tokens"))}${fact(tr("Выходные токены"),number(total,"output_tokens"))}${fact(tr("Всего токенов"),combined(total))}${fact(tr("Без счётчиков"),tokenCount(Math.max(0,(Number(total.requests)||0)-(Number(total.counted_requests)||0))))}</div>${table("По виду запроса",period.by_request_type || [],"request_type")}${table("По подключению",period.by_connection || [],"connection")}</section>`;
  }

  function llmRecentHTML(rows) {
    const title = tr("Последние обращения к LLM");
    const historyButton = `<div class="actions"><button type="button" data-llm-errors="">${tr("Ошибки LLM")}</button><button type="button" data-llm-debug>${tr("Отладка LLM")}</button></div>`;
    if (!rows?.length) return `<section class="llm-metrics"><h3>${title}</h3>${historyButton}<p class="muted">${tr("Обращений к LLM пока нет.")}</p></section>`;
    const outcomes = {provider_error: tr("Ошибка движка модели"), context_limit: tr("Лимит контекста"), pending: tr("Выполняется"), success: tr("Успешно"), cancelled: tr("Отменено"), timeout: tr("Таймаут"), token_limit: tr("Лимит ответа"), http_error: tr("Ошибка HTTP"), connection_error: tr("Ошибка соединения"), invalid_response: tr("Ошибка формата"), interrupted: tr("Прервано")};
    const progressPhase = row => {
      if(row.outcome!=="pending" || row.phase==="waiting" || (row.request_type?.startsWith("embedding_") || ["chat_context_embedding", "chat_context_search"].includes(row.request_type))) return "";
      if(row.input_tokens==null) return tr("Подготовка запроса");
      return Number(row.output_tokens)>0 ? tr("Получение ответа") : tr("Ожидание ответа модели");
    };
    const requestTypes = {chat_context_embedding: tr("Индексация контекста чата"), chat_context_search: tr("Поиск в контексте чата"), embedding_index: tr("Индексация базы знаний"), embedding_search: tr("Поиск по базе знаний"), embedding_check: tr("Проверка модели эмбеддингов"), tool_catalog_index: tr("Индексация каталога инструментов"), tool_catalog_search: tr("Поиск по каталогу инструментов")};
    const outcomeHTML = row => {
      const label = e(row.has_tool_rejection ? tr("Вызов инструмента отклонён") : row.outcome === "pending" && row.phase === "waiting" ? tr("Ожидает слота LLM") : outcomes[row.outcome] || row.outcome);
      const color = row.has_tool_rejection ? "error" : row.outcome === "success" ? "green" : row.outcome === "pending" ? "" : "error";
      const retry = row.outcome === "timeout" && row.retryable;
      if (row.has_error_exchange) {
        const badge = `<button type="button" class="tag ${color} llm-error-exchange" data-llm-errors="${e(row.id)}" title="${e(tr("Открыть запрос и ответ"))}">${label}</button>`;
        return retry ? `<span class="llm-outcome-actions"><button type="button" class="llm-retry llm-retry-icon" data-llm-retry="${e(row.id)}" title="${e(tr("Повторить анализ сейчас"))}" aria-label="${e(tr("Повторить анализ сейчас"))}"><span aria-hidden="true">↻</span></button>${badge}</span>` : badge;
      }
      if (retry) return `<button type="button" class="tag error llm-retry" data-llm-retry="${e(row.id)}" title="${e(tr("Повторить анализ сейчас"))}">${label}</button>`;
      return `<span class="tag ${color}">${label}</span>`;
    };
    return `<section class="llm-metrics"><h3>${title}</h3>${historyButton}<p class="muted">${tr("Счётчики обновляются во время запроса. ≈ — оценка; данные провайдера заменяют её при получении. Полученные токены включают рассуждения модели.")}</p><div class="table-wrap"><table><thead><tr><th>${tr("Начало")}</th><th>${tr("Модель / тип запроса")}</th><th>${tr("Время выполнения")}</th><th>${tr("Ожидание слота")}</th><th>${tr("Передано токенов")}</th><th>${tr("Получено токенов")}</th><th>${tr("Тема сообщения")}</th><th>${tr("Результат")}</th></tr></thead><tbody>${rows.slice(0, 10).map(row => `<tr><td>${e(date(row.started_at))}</td><td>${e(row.model || "—")} · ${e(requestTypes[row.request_type] || row.request_type)}${row.connection_label ? `<br><span class="muted">${e(row.connection_id === "default" ? tr("Модель по умолчанию") : row.connection_label)}</span>` : ""}${Number(row.cascade_step)>1 ? ` · ${tr("Попытка")} ${e(row.cascade_step)}` : ""}</td><td>${((Number(row.duration_ms) || 0) / 1000).toFixed(1)} ${tr("с")}</td><td>${((Number(row.wait_ms) || 0) / 1000).toFixed(1)} ${tr("с")}</td><td>${tokenCount(row.input_tokens,row.input_tokens_estimated)}</td><td>${tokenCount(row.output_tokens,row.output_tokens_estimated)}</td><td>${e(row.subject || "—")}</td><td>${outcomeHTML(row)}${progressPhase(row) ? `<br><span class="muted">${e(progressPhase(row))}</span>` : ""}</td></tr>`).join("")}</tbody></table></div></section>`;
  }

  function processingControlsHTML() {
	const paused = !!state.system?.components?.find(c => c.id === "processing")?.metrics?.paused;
	return `<div class="actions"><button type="button" data-processing-pause="${!paused}" ${state.processingPauseBusy ? "disabled" : ""}>${paused ? tr("Возобновить обработку") : tr("Приостановить обработку")}</button><button type="button" class="primary" data-force-llm ${state.forceLLMBusy || paused ? "disabled" : ""}>${state.forceLLMBusy ? tr("Запускаем обработку…") : tr("Обработать сейчас")}</button></div><p class="muted" role="status">${paused ? tr("Обработка приостановлена. Новые фоновые запросы к LLM не запускаются. Текущие запросы завершаются, чат доступен.") : tr("Пауза сохраняет очередь и освобождает LLM после завершения текущих запросов. Чат остаётся доступен.")}</p>`;
  }

  function workerWatchdogHTML(comp) {
    if (comp.id !== "worker-watchdog" || !comp.workers?.length) return "";
    const phases = {idle: "Свободен", working: "Выполняется", llm_running: "Ответ LLM", waiting_llm: "Ожидает слота LLM", paused: "Приостановлен", cancelling: "Восстановление", faulted: "Сбой цикла"};
    return `<h3>${tr("Обработчики")}</h3><div class="table-wrap"><table><thead><tr><th>${tr("Обработчик")}</th><th>${tr("Состояние")}</th><th>${tr("Без прогресса, с")}</th></tr></thead><tbody>${comp.workers.map(w => `<tr><td>${e(w.name)}</td><td>${e(tr(phases[w.phase] || w.phase))}</td><td>${e(formatMetric(Math.round(Number(w.progress_age_seconds) || 0)))}</td></tr>`).join("")}</tbody></table></div>`;
  }

  function systemHTML(selected) {
    const system = state.system;
    if (!system) return `<p class="empty">${tr("Состояние загружается…")}</p>`;
    const comp = selected
      ? system.components.find((x) => x.id === selected)
      : null;
    if (selected && !comp) return `<p class="empty">${tr("Компонент не найден.")}</p>`;
    const componentHealthClass = (component) =>
      component.status === "UNKNOWN" && ["event_loader", "external_loader"].includes(component.component_type)
        ? "no-data" : C.healthClass(component.status);
    if (comp)
      return (
        head(tr("Состояние компонента")) +
		`<h2>${e(componentName(comp))}</h2><p class="${componentHealthClass(comp)}"><span class="dot"></span>${e(label(comp.status))}</p><p>${e(tr(comp.message || "Сообщений нет."))}</p><div class="facts">${fact(tr("Последнее наблюдение"), e(date(comp.observed_at)))}${fact(tr("Актуально до"), e(date(comp.expires_at)))}${fact(tr("Тип"), e(comp.component_type))}${fact(tr("Идентификатор"), e(comp.id))}</div>${comp.id === "processing" ? processingControlsHTML() + queueHTML(comp.metrics) : ""}${statusMetrics(comp.metrics, comp.metric_definitions).length ? `<h3>${tr("Показатели")}</h3>${metricsHTML(comp.metrics, comp.metric_definitions)}` : ""}${workerWatchdogHTML(comp)}`
      );
    return (
      head(tr("Мониторинг")) +
      `<h2>${["OK", "BUSY"].includes(system.overall_status) ? tr("Система работает штатно") : tr("Есть компоненты, требующие внимания")}</h2><p class="muted">${tr("Обновлено")} ${e(date(system.generated_at))}${tr(". Занятость AI не означает сбой.")}</p>${processingControlsHTML()}${queueHTML(system.components.find((c) => c.id === "processing")?.metrics)}${llmRecentHTML(system.llm_recent)}${llmMetricsHTML(system.llm_metrics)}${llmTokenUsageHTML(system.llm_token_usage)}<div class="table-wrap"><table><thead><tr><th>${tr("Компонент")}</th><th>${tr("Состояние")}</th><th>${tr("Обновлено")}</th><th>${tr("Показатели")}</th></tr></thead><tbody>${system.components
        .map(
          (c) =>
            `<tr><td>${openButton("component", c.id, componentName(c))}</td><td class="${componentHealthClass(c)}"><span class="dot"></span>${e(label(c.status))}<p class="muted">${e(tr(c.message || ""))}</p></td><td>${e(date(c.observed_at))}</td><td class="numbers">${statusMetrics(
              c.metrics, c.metric_definitions, true,
            )
              .map(([k, v]) => `${e(k)}: ${e(formatMetric(v))}`)
              .join("<br>")}</td></tr>`,
        )
        .join("")}</tbody></table></div>`
    );
  }
  function renderWorkflowObjectActions() {
    const detail = $("detail"), title = detail.querySelector("h2");
    if (state.detail?.task?.merged_into_id || !title || state.workflowActionKey !== selectionKey(state.selected) || !state.workflowActions.length || detail.querySelector("#result-edit-form,#task-edit-form")) return;
    let toolbar = title.nextElementSibling;
    if (!toolbar?.classList.contains("actions")) {
      toolbar = document.createElement("div");toolbar.className = "actions";title.after(toolbar);
    }
    const group = document.createElement("span");group.className = "workflow-object-actions";
    group.innerHTML = state.workflowActions.map(action => `<button ${action.primary ? 'class="primary"' : ''} ${action.disabled ? 'disabled aria-disabled="true"' : ''} data-workflow-action="${e(action.id)}" data-workflow-id="${e(action.workflow_id)}">${e(action.label || action.id)}</button>`).join("");
    toolbar.append(group);
  }
  function setDetail(html, refs = [], preserve = false) {
    const scroll = $("detail").scrollTop;
    $("detail").classList.remove("result-editing", "task-editing");
    const back=state.selected && history.state?.detailBack?`<div class="actions"><button type="button" data-detail-back>← ${tr("Назад")}</button></div>`:"";
    $("detail").innerHTML = back+html;
    renderWorkflowObjectActions();
    C.linkifyText($("detail"));
    enhance($("detail"), refs);
    if (['task','delegation','result','thread'].includes(state.selected?.kind)) {
      const selection={...state.selected}, title=$("detail").querySelector('h2')?.textContent || tr("Чат по объекту");
      const button=document.createElement('button');
      button.type='button';button.className='primary object-chat-launch';button.dataset.objectChatLaunch='';
      button.textContent=tr("Чат с AI");button.setAttribute('aria-label',tr("Чат с AI")+': '+title);
      const explain=['task','delegation'].includes(selection.kind)?document.createElement('button'):null;
      if(explain){explain.type='button';explain.dataset.assignmentExplain='';explain.textContent=tr("Почему назначено");explain.setAttribute('aria-label',tr("Почему назначено")+': '+title);}
      const launch=async(analyze=false)=>{
        if(button.disabled)return;button.disabled=true;if(explain)explain.disabled=true;
        const key=selectionKey(selection);
        try {
          const session=await api('/chat/sessions',{method:'POST',body:JSON.stringify({...chatScopeBody(),context_type:selection.kind,context_id:selection.id,title:title.slice(0,200)})});
          if(key!==selectionKey(state.selected))return;
          saveChatDraft();chatRevision++;closeChatStreams();state.chatSession=session.id;
          state.chatSessions.unshift(session);state.chatRows=[];state.chatRowsSession=session.id;
          restoreChatDraft();renderChatSessions();renderChat();
          const prompt = analyze ? tr("Проанализируй, почему назначена эта задача или поручение. Используй core.assignments.explain с kind={0} и id={1}. Подготовь отчёт с основаниями, алгоритмом обработки, подтверждёнными фактами и ограничениями, предложением коррекции и обезличенным проверочным сценарием. Ничего не изменяй и не отправляй обращений.",selection.kind,selection.id) : "";
          await switchTab('chat', prompt);
          if(prompt && state.chatSession===session.id && !useLibreChat()){
            $("message").value=prompt;
            saveChatDraft();$("chat-form").requestSubmit();
          }
        }catch(error){toast(failText(error),true);}finally{button.disabled=false;if(explain)explain.disabled=false;}
      };
      button.onclick=()=>launch();if(explain)explain.onclick=()=>launch(true);
      $("detail").append(button);
      if(explain){
        const heading=$('detail').querySelector('h2');
        let toolbar=heading?.nextElementSibling;
        if(!toolbar?.classList.contains('actions')){toolbar=document.createElement('div');toolbar.className='actions';heading?.after(toolbar);}
        toolbar.append(explain);
      }
    } else window.SecretaryObjectChat?.attach($("detail"),state.selected);
    const linkButton=$('detail').querySelector('[data-link-add]');
    if(linkButton){
      const heading=$('detail').querySelector('h2');let toolbar=heading?.nextElementSibling;
      if(!toolbar?.classList.contains('actions')){toolbar=document.createElement('div');toolbar.className='actions';heading?.after(toolbar);}
      if(state.detail?.task?.merged_into_id)linkButton.remove();else toolbar.prepend(linkButton);
    }
    $("detail").scrollTop = preserve ? scroll : 0;
  }
  const diagnosticKinds = {
    task: "task", delegation: "delegation", event: "conversation_event", result: "meeting_result",
  };
  function diagnosticAction(kind, data) {
    if (kind === "task" && !data?.source) return "";
    if (kind === "delegation" && !data?.source_event_id) return "";
    return diagnosticKinds[kind]
      ? `<button type="button" data-action="diagnostic">${tr("Сообщить об ошибке")}</button>`
      : "";
  }
  function renderSystem() {
    state.detailKey = "system";
    setDetail(systemHTML(null), [], true);
  }
  async function loadDetail({ quiet = false } = {}) {
    const selected = state.selected;
    if (!selected || state.chat) return;
    const key = selectionKey(selected),
      serial = ++detailSerial;
    detailController?.abort();
    detailController = new AbortController();
    const signal = detailController.signal;
    if (!quiet && state.detailKey !== key) {
      state.detail = null;
      setDetail(`<p class="empty">${tr("Загрузка деталей…")}</p>`);
    }
    errorBox("detail-error", "");
    try {
      let data;
      if (selected.kind === "component") {
        if (!state.system) await loadHealth();
        data = state.system;
      } else {
        const path = {
          review: `/review/${selected.id}`,
          task: `/tasks/${selected.id}`,
          delegation: `/delegations/${selected.id}`,
          meeting: `/meetings/${selected.id}/context`,
          result: `/meeting-results/${selected.id}`,
          thread: `/threads/${selected.id}?events_limit=30`,
          event: `/events/${selected.id}`,
          memory: `/memory/${selected.id}`,
          knowledge: knowledgePath(selected.id),
        }[selected.kind];
        data = await api(path, { signal });
        if (selected.kind === "knowledge") {
          const wanted = quiet ? state.detail?.next_offset : history.state?.knowledgeLength;
          while (data.has_more && data.next_offset < (wanted || 0)) {
            const offset = data.next_offset;
            const page = await api(knowledgePath(selected.id)+`&offset=${offset}`, {signal});
            if (serial !== detailSerial || key !== selectionKey(state.selected)) return;
            data = {...page,content:data.content+page.content};
            if (!page.content || page.next_offset <= offset) break;
          }
        }
        if (quiet && selected.kind === "thread") {
          const wanted = state.detail?.events?.length || 30;
          while (data.has_more_events && data.events.length < wanted) {
            const page = await api(
              `/threads/${selected.id}?events_offset=${data.events.length}&events_limit=${Math.min(100, wanted - data.events.length)}`,
              { signal },
            );
            data = {
              ...data,
              events: [...data.events, ...page.events],
              has_more_events: page.has_more_events,
            };
            if (!page.events.length) break;
          }
        }
      }
      if (["task","delegation","thread","result","event"].includes(selected.kind)) data.context_links = await api(`/context-links?${new URLSearchParams({kind:selected.kind,id:selected.id})}`,{signal});
      if (
        serial !== detailSerial ||
        key !== selectionKey(state.selected) ||
        state.chat
      )
        return;
      if (selected.kind === "review" && reviewEditor?.itemId===selected.id) return;
      let changed =
        key !== state.detailKey ||
        JSON.stringify(data) !== JSON.stringify(state.detail);
      state.detail = data;
      state.detailKey = key;
      if (selected.kind === "memory" && $("memory-editor")) return;
      if (selected.kind === "result" && $("result-edit-form")?.dataset.resultId === selected.id) return;
      if (selected.kind === "task" && $("task-edit-form")?.dataset.taskId === selected.id) return;
      if (["task","delegation","meeting","result","thread","event","knowledge"].includes(selected.kind)) {
        const kind={delegation:"assignment",knowledge:"document"}[selected.kind]||selected.kind;
        try {const actions=await api(`/workflow-actions?${new URLSearchParams({object_type:kind,object_id:selected.id})}`, {signal}); if (serial!==detailSerial || key!==selectionKey(state.selected)) return; const items=(actions.items||[]).map(action=>({...action,object_type:kind,object_id:selected.id,revision:actions.revision}));
          if (selected.kind === "meeting" && data.meeting_result_id) {
            const linked=await api(`/workflow-actions?${new URLSearchParams({object_type:"result",object_id:data.meeting_result_id})}`,{signal});
            if(serial!==detailSerial || key!==selectionKey(state.selected))return;
            items.push(...(linked.items||[]).filter(action=>!items.some(item=>item.workflow_id===action.workflow_id && item.id===action.id)).map(action=>({...action,object_type:"result",object_id:data.meeting_result_id,revision:linked.revision})));
          }
          changed = changed || JSON.stringify(items)!==JSON.stringify(state.workflowActions);state.workflowActions=items;state.workflowActionRevision=actions.revision;state.workflowActionKey=key;}
        catch {if (serial!==detailSerial || key!==selectionKey(state.selected)) return;changed = changed || state.workflowActions.length>0;state.workflowActions=[];state.workflowActionKey=key;}
        if (serial!==detailSerial || key!==selectionKey(state.selected)) return;
      } else if (changed) state.workflowActions=[];
      if (changed)
        setDetail(
          (selected.kind === "review" ? reviewHTML(data) : selected.kind === "memory" ? memoryHTML(data) : selected.kind === "knowledge" ? knowledgeHTML(data) : selected.kind === "delegation"
            ? delegationHTML(data)
            : selected.kind === "task"
              ? taskHTML(data)
              : selected.kind === "meeting"
                ? meetingHTML(data)
                : selected.kind === "result"
                  ? resultHTML(data)
                  : selected.kind === "thread"
                    ? threadHTML(data)
                    : selected.kind === "event"
                      ? head(tr("Исходное сообщение")) + `<div class="actions">${importanceButton(data)}${data.analysis_state === "FAILED" ? `<button data-action="reanalyze-event" data-event-id="${e(data.id)}">${tr("Обработать заново")}</button>` : ""}${diagnosticAction("event", data)}</div>` + sourceHTML(data)
                      : systemHTML(selected.id)) + (window.SecretaryContextLinks?.html(selected.kind,selected.id,data.context_links) || ""),
          data.references,
          quiet,
        );
      if(["task","delegation","result"].includes(selected.kind))await acknowledge(selected.kind,selected.id);
    } catch (err) {
      if (err.name !== "AbortError" && serial === detailSerial)
        errorBox("detail-error", failText(err), "detail");
    }
  }
  async function selectRecord(kind, id, { back = false } = {}) {
    const detailBack = back && (state.chat || !!state.selected && selectionKey(state.selected) !== selectionKey({kind,id}));
    storeScroll();
    state.selected = { kind, id };
    state.chat = false;
    saveLocation(false, detailBack);
    chrome();
    renderList();
    await loadDetail();
    if (["task","delegation","result"].includes(kind)) await acknowledge(kind, id);
 if(kind==="review"&&state.detail?.id===id){paintNewCounts(await api(`/review/${id}/viewed`,{method:"PUT"}));}
  }
  async function acknowledge(kind,id){
    if(document.hidden||(window.SecretaryDesktopNotifications&&!document.hasFocus()))return;
    const row=view().rows.find(item=>item.kind===kind&&item.value.id===id);
    const detail=state.selected?.kind===kind&&state.selected.id===id?state.detail:null;
    const shown=(kind==='task'?detail?.task:detail)||row?.value;
    if(!shown||shown.id!==id||!Object.prototype.hasOwnProperty.call(shown,'viewed_at')||shown.viewed_at)return;
    const revision=shown.notification_revision;
    const response=await api(`/${{task:'tasks',delegation:'delegations',result:'meeting-results'}[kind]}/${id}/viewed`,{method:'PUT',body:JSON.stringify({notification_revision:revision})});
    void loadNewCounts();
    if(response.notification_revision!==revision)return;
    if(row&&row.value.notification_revision===revision)row.value.viewed_at=response.viewed_at;
    if(state.selected?.kind===kind&&state.selected.id===id&&state.detail){
      const current=kind==='task'?state.detail.task:state.detail;
      if(current?.notification_revision===revision)current.viewed_at=response.viewed_at;
    }
    renderList();
  }
  async function switchTab(tab, chatPrompt) {
    if (!tabVisible(tab)) return;
    clearTimeout(searchTimer);
    storeScroll();
    saveChatDraft();
    closeChatStreams();
    const old = state.views[tab];
    state.tab = tab;
    state.archive = false;
    state.q = "";
    state.order = "rank";
    state.selected = null;
    state.chat = tab === "chat";
    state.chatArchive = false;
    if (tab !== "chat") state.librechatPending = null;
    saveLocation();
    chrome(chatPrompt);
    renderList();
    $("list-scroll").scrollTop = old?.scroll || 0;
    state.detailKey = "";
    setDetail(`<p class="empty">${tr("Выберите запись слева.")}</p>`);
    await loadList();
    if (state.chat) {
      await loadChat();
      if (!useLibreChat()) $("message").focus();
    }
  }
  function paintHealth(error = state.statusUnavailable) {
    // The banner and health badge share one connectivity state. An OS offline
    // event can outlive a hidden window's socket; a fresh status clears both.
    $("connection").hidden = !error;
    if (error) $("connection").textContent =
      tr("Нет соединения. Показаны последние полученные данные.");
    const value = error ? "UNKNOWN" : state.system?.overall_status || "UNKNOWN";
    $("health").className = `health ${!error && !state.system ? "unknown" : C.healthClass(value, true)}`;
    const text = error
      ? tr("Нет связи с сервером")
      : !state.system
        ? tr("Проверка состояния")
        : ["OK", "BUSY"].includes(value)
          ? tr("Система в норме")
          : label(value);
    $("health-label").textContent = text;
    $("health").title = tr("{0} — открыть состояние компонентов", text);
    $("health").setAttribute("aria-label", $("health").title);
  }
  function renderStatusSnapshot() {
    if (state.tab !== "status") return;
    const v = view();
    v.rows = (state.system?.components || []).map((value) => ({
      kind: "component",
      value,
      group: tr("Компоненты"),
    }));
    v.loaded = !!state.system;
    v.hasMore = false;
    renderList();
    if (!state.chat) {
      if (state.selected?.kind === "component")
        setDetail(systemHTML(state.selected.id), [], true);
      else if (!state.selected) renderSystem();
    }
  }
  function paintNewCounts(counts) {
    for (const tab of ["chat","review","tasks","delegations","results"]) {const badge=document.querySelector(`[data-new-count="${tab}"]`);if(!badge)continue;const count=Math.max(0,Number(counts?.[tab])||0);badge.hidden=count===0;badge.textContent=count>999?"999+":String(count);badge.title=tab==="chat"?tr("Обработка завершена. Непрочитанных результатов: {0}",count):tr("Новых объектов: {0}",count);badge.setAttribute("aria-label",badge.title);if(tab==="chat")badge.closest("button").title=count?badge.title:tr("Чат с AI");}
  }
  async function loadNewCounts(){try{paintNewCounts(await api("/ui/new-counts"));}catch{/* Retain last known counts during a disconnect. */}}
  void loadNewCounts();
  function receiveStatus(system) {
    if(system.new_counts)paintNewCounts(system.new_counts);
    state.system = system;
    statusConnection(true, true);
  }
  function statusConnection(connected, snapshot = false) {
    const wasLive = state.statusLive, wasUnavailable = state.statusUnavailable;
    state.statusLive = connected === true;
    if (connected !== false) {
      clearTimeout(statusTimer);
      statusTimer = null;
      if (connected === true) state.statusUnavailable = false;
    } else if (!statusTimer && !state.statusUnavailable && !document.hidden) {
      // A socket reconnect is not evidence of an unavailable server. Keep the
      // last snapshot while retrying, but bound how long it can look healthy.
      statusTimer = setTimeout(() => {
        statusTimer = null;
        state.statusUnavailable = true;
        paintHealth();
        renderStatusSnapshot();
      }, 15000);
    }
    if (!snapshot && wasLive === state.statusLive && wasUnavailable === state.statusUnavailable) return;
    paintHealth();
    renderStatusSnapshot();
  }
  async function loadHealth() {
    // Status comes exclusively from WebSocket snapshots, including reconnects.
    paintHealth();
  }
  let chatDebugWindow = null;
  function openLLMDebug() {
    if (chatDebugWindow && !chatDebugWindow.closed) { chatDebugWindow.focus(); return; }
    chatDebugWindow = window.open("/app/chat-debug", "secretary-llm-debug", "popup,width=1100,height=820,resizable=yes,scrollbars=yes");
    chatDebugWindow?.focus();
  }
  $("chat-debug").onclick = openLLMDebug;
  const chatStreams = new Map();
  function closeChatStreams() {
    for (const stream of chatStreams.values()) stream.close();
    chatStreams.clear();
  }
  function watchChatRows() {
    if (!state.chat || useLibreChat() || typeof EventSource === "undefined") { closeChatStreams(); return; }
    const active = new Set(state.chatRows.filter(row => row.status !== "COMPLETED" && row.status !== "FAILED").map(row => row.id));
    for (const [id, stream] of chatStreams) if (!active.has(id)) { stream.close(); chatStreams.delete(id); }
    for (const row of state.chatRows) {
      if (!active.has(row.id) || chatStreams.has(row.id)) continue;
      const revision = chatRevision, session = state.chatSession;
      const stream = new EventSource(`/api/v1/chat/requests/${encodeURIComponent(row.id)}/live`);
      chatStreams.set(row.id, stream);
      stream.onmessage = event => {
        if (revision !== chatRevision || session !== state.chatSession || !state.chat) return;
        let update;
        try { update = JSON.parse(event.data); } catch { return; }
        if (update.type !== "chat_update" || update.id !== row.id) return;
        const current = state.chatRows.find(item => item.id === row.id);
        if (!current || current.control_state === "CANCELLED") return;
        current.live = update;
        if (update.status) current.status = update.status;
        for (const key of ['control_state', 'work_state', 'created_at', 'updated_at', 'completed_at']) if (update[key] != null) current[key] = update[key];
        if (Array.isArray(update.messages)) current.messages = update.messages;
        if (Array.isArray(update.suggestions)) current.suggestions = update.suggestions;
        if (update.status === "COMPLETED" || update.status === "FAILED") {
          current.status = update.status;
          current.answer = update.answer;
          current.references = update.references || [];
          current.error = update.error;
          stream.close(); chatStreams.delete(row.id);
          void loadChat();
        }
        renderChat();
      };
      stream.onerror = () => {
        stream.close(); chatStreams.delete(row.id);
        if (revision === chatRevision && session === state.chatSession && state.chat) {
          setTimeout(() => { void loadChat(); }, 2000);
        }
      };
    }
  }
  const chatPreviews=window.SecretaryChatPreviews?.create({host:$("chat-previews"),timeline:$("chat-messages"),api,tr,isVisible:()=>state.chat&&!document.hidden,onError:message=>errorBox("chat-error",message)});
  const chatUnread=window.SecretaryChatUnread?.create({host:$("chat-messages"),scroller:$("chat-scroll"),api,
    isVisible:()=>state.chat&&(!window.SecretaryDesktopNotifications||document.hasFocus())&&!document.querySelector("dialog[open]"),
    onViewed:(result,session)=>{
      const saved=result.request,row=state.chatRows.find(r=>r.id===saved?.id);
      if(session===state.chatSession&&row){
        const wasUnread=["COMPLETED","FAILED"].includes(row.status)&&Number(row.result_revision)>Number(row.read_revision||0);
        row.read_revision=Math.max(Number(row.read_revision)||0,Number(saved.read_revision)||0);
        if(wasUnread&&Number(row.result_revision)<=row.read_revision){const chat=state.chatSessions.find(s=>s.id===session);if(chat)chat.unread_count=Math.max(0,Number(chat.unread_count||0)-1);}
        renderChatSessions();
      }
      paintNewCounts(result.new_counts);
    }});
  let chatSubmission = null;
  const stoppingChatRequests = new Set();
  function activeChatRequests() {
    return state.chatRows.filter(row => !["COMPLETED", "FAILED", "CANCELLED"].includes(row.status));
  }
  function updateChatStop() {
    const submitting = chatSubmission && chatSubmission.session === state.chatSession;
    const active = activeChatRequests();
    const stopping = (submitting && chatSubmission.stopped) || active.some(row => stoppingChatRequests.has(row.id));
    $("chat-stop").disabled = !!stopping || (!submitting && !active.length);
    $("chat-stop").textContent = tr(stopping ? "Останавливаю…" : "Стоп");
  }
  async function cancelChatRequest(row) {
    if (stoppingChatRequests.has(row.id)) return;
    stoppingChatRequests.add(row.id);
    updateChatStop();
    try {
      const result = await api(`/chat/requests/${encodeURIComponent(row.id)}/control`, {method:"POST",body:JSON.stringify({action:"cancel"})});
      const patch={status:result.status,control_state:result.control_state,work_state:"cancelled",error:tr("Выполнение отменено пользователем"),live:null};
      Object.assign(row,patch);
      const current=state.chatRows.find(item=>item.id===row.id);
      if(current)Object.assign(current,patch);
    } catch (error) {
      // Completion may win the race; reload instead of misreporting cancellation.
      if (error.status === 409) {
        const fresh=await api(`/chat/requests/${encodeURIComponent(row.id)}`);
        Object.assign(row,fresh);
        const current=state.chatRows.find(item=>item.id===row.id);
        if(current)Object.assign(current,fresh);
      } else throw error;
    } finally {
      stoppingChatRequests.delete(row.id);
      watchChatRows();
      renderChat();
    }
  }
  async function stopChat() {
    if ($("chat-stop").disabled) return;
    if (chatSubmission && chatSubmission.session === state.chatSession) chatSubmission.stopped = true;
    const rows = activeChatRequests();
    updateChatStop();
    errorBox("chat-error", "");
    const results = await Promise.allSettled(rows.map(cancelChatRequest));
    const failed = results.find(result => result.status === "rejected");
    if (failed) errorBox("chat-error", tr("Не удалось остановить выполнение: {0}", failText(failed.reason)));
    updateChatStop();
  }
  $("chat-stop").onclick = stopChat;
 function renderChat() {
 chatPreviews?.selectSession(state.chatSession);
    const scroller = $("chat-scroll"),
      atBottom =
        scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight <
        100,
      scroll = scroller.scrollTop;
    $("chat-messages").innerHTML = state.chatRows.length
      ? state.chatRows
          .map(
            (r) => {
              const live = r.status === "COMPLETED" || r.status === "FAILED" ? null : r.live;
              const partial = live?.partial_answer || "";
              const shownStatus = live && live.stage !== "queued" && live.stage !== "retrying" ? "PROCESSING" : r.status;
              const receipt=["COMPLETED","FAILED"].includes(r.status)?` data-result-revision="${Number(r.result_revision)||0}" data-read-revision="${Number(r.read_revision)||0}"`:"";
              return `<article class="chat-turn" data-request-id="${e(r.id)}"${receipt}><div class="question markdown">${C.markdown(r.query)}</div><div class="chat-meta">${e(date(r.created_at))} · ${e(label(shownStatus))}${window.SecretaryObjectChat?.durationHTML(r)||""}</div>${chatFileLinks(r.attachments)}${window.SecretaryObjectChat?.dialogueHTML(r.messages)||""}<div class="answer markdown">${r.answer ? C.chatMarkdown(r.answer) : partial ? C.chatMarkdown(partial) : r.status === "FAILED" ? `<p class="inline-error">${e(r.error || tr("Не удалось получить ответ."))}</p>` : !live ? `<p class="muted">${tr("Ответ готовится на сервере…")}</p>` : ""}</div></article>`;
            },
          )
          .join("")
      : "";
    $("chat-messages")
      .querySelectorAll(".chat-turn")
      .forEach((el, i) => enhance(el, state.chatRows[i].references));
    chatPreviews?.render();
    const activeReply = [...state.chatRows].reverse().find(row => !["COMPLETED","FAILED"].includes(row.status));
    updateChatStop();
    const statusRow = activeReply || state.chatRows.at(-1);
    $("chat-status").hidden = !statusRow;
    window.SecretaryObjectChat?.renderComposerStatus($("chat-status"), statusRow);
    $("chat-quick-replies").innerHTML = window.SecretaryObjectChat?.suggestionsHTML($("send").disabled ? [] : activeReply?.suggestions) || "";
    if (atBottom) scroller.scrollTop = scroller.scrollHeight;
    else {
      scroller.scrollTop = scroll;
      $("new-messages").hidden = false;
    }
    chatUnread?.refresh(state.chatSession);
  }
  window.addEventListener('focus',()=>{
    chatUnread?.refresh(state.chatSession);
    if(!state.chat&&['task','delegation','result'].includes(state.selected?.kind))void acknowledge(state.selected.kind,state.selected.id);
  });
  function chatFileLinks(files) {
    return (files||[]).length ? `<div class="chat-turn-files">${files.map(file=>`<a href="${e(C.safeURL(file.download_url))}" data-generated-file="${e(file.id)}" download>${e(file.filename)}</a>`).join("")}</div>` : "";
  }
  const chatFiles=window.SecretaryChatFiles.create({pane:$("chat-pane"),list:$("chat-files"),button:$("chat-attach"),input:$("chat-file-input"),
    getKey:()=>state.chatSession||"new:"+(state.chatScope||""),onError:message=>errorBox("chat-error",message),
    upload:(session,file)=>api(`/chat/sessions/${encodeURIComponent(session)}/files?filename=${encodeURIComponent(file.name)}`,{method:"POST",headers:{"Content-Type":"application/octet-stream"},body:file})});
  function saveChatDraft(){state.chatDrafts[state.chatSession||"new:"+(state.chatScope||"")]=$("message").value;}
  function restoreChatDraft(){$("message").value=state.chatDrafts[state.chatSession||"new:"+(state.chatScope||"")]||"";chatFiles.render();}
  $("message").addEventListener("input",saveChatDraft);
  function renderChatSessions() {
    const select=$("chat-session");
    const options = state.chatSessions.map(session => new Option(tr(session.title)+(Number(session.unread_count)>0?" · "+tr("Непрочитанных результатов: {0}",session.unread_count):""),session.id));
    if (!state.chatSession || options.length === 0) options.unshift(new Option(tr("Новый чат"),""));
    select.replaceChildren(...options);
    select.value=state.chatSession||"";
    $("chat-delete").disabled=!state.chatSession;
  }
  function chatScopeBody() {const scope=$("chat-project").value;return {tag_ids:scope&&scope!=="*"?[scope]:[],all_projects:scope==="*"};}
  async function loadChat() {
    if (chatBusy) return;
    chatBusy=true;const revision=chatRevision;
    try {
      await loadMemoryProjects();if(revision!==chatRevision)return;
      const sessions=await api('/chat/sessions?limit=500&include_objects=true');
      if(revision!==chatRevision)return;
      state.chatSessions=sessions;
      if (state.librechatPending) {
        const bound = sessions.find(session => session.id === state.librechatPending);
        if (bound) {
          state.chatSession = bound.id;
          state.librechatPending = null;
        } else if (Date.now() < state.librechatPendingUntil) {
          const pending = state.librechatPending;
          setTimeout(() => {
            if (state.chat && state.librechatPending === pending) void loadChat();
          }, 1200);
        }
      }
      if (useLibreChat() && state.chatSession && !sessions.some(session => session.id === state.chatSession)) {
        const id = state.chatSession;
        const session = await api(`/chat/sessions/${encodeURIComponent(id)}`).catch(error => {
          if (error.status !== 404) throw error;
          return null;
        });
        if (revision !== chatRevision || state.chatSession !== id) return;
        if (session) sessions.push(session);
        else state.chatSession = null;
      } else if (!useLibreChat() && !sessions.some(session=>session.id===state.chatSession)) {
        const oldKey=state.chatSession||"new:"+(state.chatScope||"");
        state.chatSession=sessions[0]?.id||null;state.chatRows=[];
        if(oldKey.startsWith("new:") && state.chatSession && chatFiles.items(oldKey).length) chatFiles.move(oldKey,state.chatSession);
      }
      if (state.chat) saveLocation(true);
      renderChatSessions();
      chrome();
      if (useLibreChat()) {
        closeChatStreams();
        errorBox("chat-error","");
        return;
      }
      const session=state.chatSession;
      if(state.chatRowsSession!==session){state.chatRows=[];state.chatRowsSession=session;restoreChatDraft();}
      if(state.pendingChatDraft?.scope===$("chat-project").value){$("message").value=state.pendingChatDraft.value;state.pendingChatDraft=null;saveChatDraft();}
      const rows=session ? await api(`/chat/requests?limit=100&session_id=${encodeURIComponent(session)}`) : [];
      if(revision!==chatRevision||session!==state.chatSession)return;
      const initial=!state.chatRows.length;
      const byId=new Map(state.chatRows.map(row=>[row.id,row]));rows.forEach(row=>byId.set(row.id,{...row,live:row.status==="COMPLETED"||row.status==="FAILED"?undefined:(byId.get(row.id)?.live||row.live)}));
      const merged=[...byId.values()].sort((a,b)=>a.created_at.localeCompare(b.created_at)||a.id.localeCompare(b.id));
      if(initial)$("older-chat").hidden=rows.length<100;
      if(JSON.stringify(merged)!==JSON.stringify(state.chatRows)){state.chatRows=merged;renderChat();}else if(!rows.length)renderChat();
      await chatPreviews?.refresh(session);
      chatUnread?.refresh(session);
      watchChatRows();
      errorBox("chat-error","");
    } catch(error) {if(revision===chatRevision)errorBox("chat-error",failText(error),"chat");}
    finally {chatBusy=false;if(revision!==chatRevision&&state.chat)void loadChat();}
  }
  $("chat-session").onchange=()=>{
    saveChatDraft();chatRevision++;closeChatStreams();
    state.chatSession=$("chat-session").value||null;
    state.chatArchive=false;state.librechatPending=null;state.chatRows=[];
    restoreChatDraft();saveLocation(true);chrome();renderChat();void loadChat();
  };
  $("chat-new").onclick=async()=>{
    const button=$("chat-new");if(button.disabled)return;button.disabled=true;
    $("message").readOnly=true;$("send").disabled=true;
    const revision=chatRevision;
    try {
      const session=await api("/chat/sessions",{method:"POST",body:JSON.stringify(chatScopeBody())});
      if(revision!==chatRevision)return;
      saveChatDraft();chatRevision++;closeChatStreams();state.chatSession=session.id;state.chatSessions.unshift(session);state.chatRows=[];restoreChatDraft();
      state.chatArchive=false;state.librechatPending=null;
      saveLocation(true);chrome();renderChatSessions();renderChat();if(!useLibreChat())$("message").focus();void loadChat();
    }catch(error){errorBox("chat-error",failText(error),"chat");}finally{button.disabled=false;$("message").readOnly=false;$("send").disabled=Boolean(chatSubmission);}
  };
  $("chat-delete").onclick=async()=>{
    const id=state.chatSession;if(!id||!confirm(tr("Удалить этот чат вместе со всей историей?")))return;
    const button=$("chat-delete");button.disabled=true;
    try {
      await api(`/chat/sessions/${encodeURIComponent(id)}`,{method:"DELETE"});
      if(state.chatSession===id){
        delete state.chatDrafts[id];chatFiles.clear(id);$("message").value="";
        chatRevision++;closeChatStreams();state.chatSession=null;state.chatRows=[];
        state.chatSessions=state.chatSessions.filter(session=>session.id!==id);
        state.librechatPending=null;
        state.chatArchive=false;
        chrome();
        if(!state.chatSessions.length){
          const key="new:"+(state.chatScope||"");
          delete state.chatDrafts[key];chatFiles.clear(key);
        }
        saveLocation(true);renderChatSessions();renderChat();void loadChat();
      }
    }catch(error){errorBox("chat-error",failText(error),"chat");}finally{button.disabled=!state.chatSession;}
  };
  async function mutate(button, path, options = {}) {
    if (actionBusy) return;
    actionBusy = true;
    button.disabled = true;
    try {
      const result = await api(path, { method: "POST", ...options });
      toast(tr("Изменения сохранены"));
      await loadList({ quiet: true });
      return result;
    } catch (err) {
      toast(failText(err), true);
    } finally {
      actionBusy = false;
      button.disabled = false;
    }
  }
  let reminderTaskId = null,
    meetingLinkResultId = null,
    meetingSearchTimer = null,
    dialogFocus = null;
  function openDialog(id) {
    dialogFocus = document.activeElement;
    $(id).showModal();
  }
  function closeDialog(dialog) {
    if (dialog.querySelector("[type=submit]:disabled")) {
      toast(tr("Дождитесь завершения сохранения."));
      return;
    }
    dialog.close();
    dialogFocus?.focus({ preventScroll: true });
  }
  $("detail").addEventListener("submit", async (ev) => {
    if (ev.target.id !== "result-edit-form") return;
    ev.preventDefault();
    const form = ev.target;
    const id = form.dataset.resultId;
    const button = ev.submitter || form.querySelector("[type=submit]");
    if (button.disabled || state.selected?.kind !== "result" || state.selected.id !== id) return;
    const sendAfterSave = button.hasAttribute("data-save-send");
    const submitButtons = [...form.querySelectorAll('[type="submit"]')];
    form.dataset.busy = "true";
    submitButtons.forEach((item) => { item.disabled = true; });
    form.querySelector('[data-action="cancel-result-edit"]').disabled = true;
    errorBox("result-edit-error", "");
    let saved = false;
    try {
      const lines = (id) => $(id).value.split("\n").map((line) => line.trim()).filter(Boolean);
      const updated = await api(`/meeting-results/${id}`, {method: "PATCH", body: JSON.stringify({summary: $("result-edit-summary").value.trim(), decisions: lines("result-edit-decisions"), agreements: lines("result-edit-agreements")})});
      saved = true;
      if (state.selected?.kind === "result" && state.selected.id === id) state.detail = updated;
      if (sendAfterSave) await api(`/meeting-results/${id}/send`, {method: "POST"});
      if (state.selected?.kind === "result" && state.selected.id === id) {
        state.detail = updated;
        state.workflowActions = [];
        setDetail(resultHTML(updated));
      }
      toast(tr(sendAfterSave ? "Итоги сохранены и поставлены в очередь на отправку" : "Изменения сохранены"));
      await loadList({quiet: true});
      if (state.selected?.kind === "result" && state.selected.id === id) await loadDetail({quiet: true});
    } catch (err) { if (form.isConnected) errorBox("result-edit-error", saved && sendAfterSave ? tr("Итоги сохранены, но не отправлены: {0}", failText(err)) : failText(err)); }
    finally {
      if (form.isConnected) {
        delete form.dataset.busy;
        submitButtons.forEach((item) => { item.disabled = item.hasAttribute("data-save-send") && !state.detail?.calendar_meeting_id; });
        form.querySelector('[data-action="cancel-result-edit"]').disabled = false;
      }
    }
  });
  $("detail").addEventListener("submit", async (ev) => {
    if (ev.target.id !== "task-edit-form") return;
    ev.preventDefault();
    const form = ev.target;
    const id = form.dataset.taskId;
    const button = ev.submitter || form.querySelector('[type="submit"]');
    if (button.disabled || state.selected?.kind !== "task" || state.selected.id !== id) return;
    button.disabled = true;
    form.querySelector('[data-action="cancel-task-edit"]').disabled = true;
    errorBox("task-edit-error", "");
    try {
      const updated = await api(`/tasks/${id}`, {method: "PATCH", body: JSON.stringify({
        title: $("task-edit-title").value.trim(),
        description: $("task-edit-description").value.trim(),
        priority: $("task-edit-priority").value,
        due_at: C.zonedISO($("task-edit-due").value, state.zone),
      })});
      if (state.selected?.kind === "task" && state.selected.id === id) {
        state.detail = {...state.detail, task: updated};
        setDetail(taskHTML(state.detail));
      }
      toast(tr("Изменения сохранены"));
      await loadList({quiet: true});
      if (state.selected?.kind === "task" && state.selected.id === id) await loadDetail({quiet: true});
    } catch (err) { if (form.isConnected) errorBox("task-edit-error", failText(err)); }
    finally {
      button.disabled = false;
      form.querySelector('[data-action="cancel-task-edit"]').disabled = false;
    }
  });
  const meetingLinkDialog = document.createElement("dialog");
  meetingLinkDialog.id = "meeting-link-dialog";
  meetingLinkDialog.innerHTML = `<form id="meeting-link-form"><div class="dialog-heading"><h2>${tr("Связать с календарной встречей")}</h2><button type="button" data-close aria-label="${tr("Закрыть")}">×</button></div><label>${tr("Поиск календарной встречи")}<input id="meeting-link-search" maxlength="200" autocomplete="off" /></label><label>${tr("Встреча")}<select id="meeting-link-select" size="8" required></select></label><p id="meeting-link-error" class="inline-error" role="alert" hidden></p><div class="actions"><button type="submit" class="primary">${tr("Связать")}</button><button type="button" id="meeting-link-remove">${tr("Отвязать")}</button><button type="button" data-close>${tr("Отмена")}</button></div></form>`;
  document.body.append(meetingLinkDialog);
  async function searchCalendarMeetings() {
    if (!meetingLinkDialog.open) return;
    const query = $("meeting-link-search").value.trim();
    const select = $("meeting-link-select");
    const selected = select.value;
    try {
      const data = await api(`/meetings?scope=all&limit=100&q=${encodeURIComponent(query)}`);
      if (!meetingLinkDialog.open || $("meeting-link-search").value.trim() !== query) return;
      select.innerHTML = data.items.map((m) => `<option value="${e(m.id)}">${e(date(m.starts_at))} · ${e(m.title)}</option>`).join("");
      if (data.items.some((m) => m.id === selected)) select.value = selected;
      else if (data.items.some((m) => m.id === state.detail?.calendar_meeting_id)) select.value = state.detail.calendar_meeting_id;
      errorBox("meeting-link-error", data.items.length ? "" : tr("Встречи не найдены"));
    } catch (err) { errorBox("meeting-link-error", failText(err)); }
  }
  $("meeting-link-search").addEventListener("input", () => {
    clearTimeout(meetingSearchTimer);
    meetingSearchTimer = setTimeout(searchCalendarMeetings, 250);
  });
  async function saveMeetingLink(button, meetingId) {
    if (button.disabled || !meetingLinkResultId) return;
    button.disabled = true;
    errorBox("meeting-link-error", "");
    try {
      await api(`/meeting-results/${meetingLinkResultId}/calendar-meeting`, {method: "PUT", body: JSON.stringify({meeting_id: meetingId})});
      button.disabled = false;
      closeDialog(meetingLinkDialog);
      toast(tr("Связь с календарём сохранена"));
      await loadList({quiet: true});
      if (state.selected?.kind === "result" && state.selected.id === meetingLinkResultId) await loadDetail({quiet: true});
    } catch (err) { errorBox("meeting-link-error", failText(err)); }
    finally { button.disabled = false; }
  }
  $("meeting-link-form").addEventListener("submit", (ev) => {
    ev.preventDefault();
    saveMeetingLink(ev.submitter || $("meeting-link-form").querySelector("[type=submit]"), $("meeting-link-select").value);
  });
  $("meeting-link-remove").addEventListener("click", (ev) => saveMeetingLink(ev.currentTarget, null));
  const reviewDialog=document.createElement("dialog");
  reviewDialog.id="review-field-dialog";reviewDialog.setAttribute("aria-labelledby","review-field-title");
  reviewDialog.innerHTML=`<div class="dialog-heading"><h2 id="review-field-title"></h2><button type="button" id="review-field-close" aria-label="${tr("Закрыть")}">×</button></div><div id="review-field-control"></div><p id="review-field-status" role="status" aria-live="polite"></p><p id="review-field-error" class="inline-error" role="alert" hidden></p><button type="button" id="review-field-discard" hidden>${tr("Отменить изменение")}</button><div class="actions"><button type="button" id="review-field-done" class="primary">${tr("Готово")}</button></div>`;
  document.body.append(reviewDialog);
  let reviewEditor=null;
  function reviewBusy(busy) {document.querySelectorAll("[data-review-decision]").forEach(b=>b.disabled=busy);}
  function reviewInputValue(editor) {
    const input=$("review-field-input"),type=editor.field.type;
    if(type==="recipients") return input.value.split(/[\n,;]+/).map(v=>v.trim()).filter(Boolean);
    if(type==="lines") return input.value.split("\n").filter(v=>v.trim());
    if(type==="datetime") return C.zonedISO(input.value, state.zone);
    return input.value;
  }
  async function saveReviewField() {
    const editor=reviewEditor;if(!editor)return true;
    clearTimeout(editor.timer);
    if(editor.saving) {await editor.saving;if(reviewEditor!==editor)return false;return saveReviewField();}
    const rawValue=$("review-field-input").value;
    if(rawValue===editor.rawSaved)return !editor.error;
    const value=reviewInputValue(editor);
    if(JSON.stringify(value)===JSON.stringify(editor.value)){editor.rawSaved=rawValue;return !editor.error;}
    reviewBusy(true);$("review-field-status").textContent=tr("Сохранение…");$("review-field-error").hidden=true;$("review-field-discard").hidden=true;
    editor.saving=(async()=>{
      try {
        const result=await api(`/review/${editor.itemId}/field`,{method:"PUT",signal:AbortSignal.timeout(15000),body:JSON.stringify({path:editor.field.path,value,revision:editor.revision})});
        editor.revision=result.revision;editor.value=value;editor.rawSaved=rawValue;editor.result=result;editor.error=false;
        if(state.selected?.kind==="review"&&state.selected.id===editor.itemId) {state.detail=result;document.querySelectorAll("[data-review-decision]").forEach(b=>b.dataset.revision=String(result.revision));}
        $("review-field-status").textContent=tr("Сохранено");return true;
      } catch(error) {editor.error=true;$("review-field-status").textContent="";errorBox("review-field-error",failText(error));$("review-field-discard").hidden=false;return false;}
    })();
    const ok=await editor.saving;editor.saving=null;
    if(ok&&$("review-field-input").value!==editor.rawSaved)return saveReviewField();
    return ok;
  }
  async function closeReviewField() {
    if(!await saveReviewField())return;
    const editor=reviewEditor;reviewEditor=null;reviewDialog.close();reviewBusy(false);
    if(editor&&state.selected?.kind==="review"&&state.selected.id===editor.itemId) {state.detailKey="";await loadDetail();}
  }
  function openReviewField(index) {
    if(state.selected?.kind!=="review"||reviewEditor)return;
    const field=reviewFields(state.detail)[index];if(!field?.editable||state.detail.status!=="PENDING")return;
    reviewEditor={itemId:state.selected.id,field,revision:state.detail.revision,value:field.value??(field.type==="datetime"?null:["recipients","lines"].includes(field.type)?[]:""),error:false};
    $("review-field-title").textContent=tr(field.label);$("review-field-error").hidden=true;$("review-field-discard").hidden=true;$("review-field-status").textContent="";
    const input=document.createElement(field.type==="priority"?"select":["multiline","recipients","lines"].includes(field.type)?"textarea":"input");
    input.id="review-field-input";input.setAttribute("aria-labelledby","review-field-title");
    if(field.type==="priority")for(const [value,label]of Object.entries(priorities)){const option=document.createElement("option");option.value=value;option.textContent=label;input.append(option);}
    if(field.type==="datetime")input.type="datetime-local";
    if(input.tagName==="TEXTAREA")input.rows=field.type==="multiline"?12:4;
    input.value=field.type==="datetime"?dateInput(field.value):Array.isArray(field.value)?field.value.join("\n"):field.value??"";
    reviewEditor.rawSaved=input.value;
    $("review-field-control").replaceChildren(input);
    input.addEventListener("input",()=>{reviewBusy(true);clearTimeout(reviewEditor.timer);reviewEditor.timer=setTimeout(()=>void saveReviewField(),400);});
    input.addEventListener("change",()=>void saveReviewField());
    openDialog("review-field-dialog");input.focus();
  }
  $("review-field-discard").addEventListener("click",async()=>{
    if(!reviewEditor||reviewEditor.saving)return;
    clearTimeout(reviewEditor.timer);reviewEditor=null;reviewDialog.close();reviewBusy(false);state.detailKey="";await loadDetail();
  });
  $("review-field-close").addEventListener("click",()=>void closeReviewField());
  $("review-field-done").addEventListener("click",()=>void closeReviewField());
  reviewDialog.addEventListener("cancel",event=>{event.preventDefault();void closeReviewField();});
  $("detail").addEventListener("click",event=>{const field=event.target.closest("[data-review-field]");if(field&&!event.target.closest("a"))openReviewField(Number(field.dataset.reviewField));});
  $("detail").addEventListener("keydown",event=>{if(["Enter"," "].includes(event.key)&&event.target.matches("[data-review-field]")){event.preventDefault();openReviewField(Number(event.target.dataset.reviewField));}});
  async function action(event) {
    const b = event.target.closest("button");
    if (!b || b.disabled) return;
	if (b.hasAttribute("data-processing-pause")) {
	  if (state.processingPauseBusy) return;
	  state.processingPauseBusy = true;
	  const paused = b.dataset.processingPause === "true";
	  renderStatusSnapshot();
	  try {
	    await api("/system/processing/pause", {method:"PUT", body:JSON.stringify({paused})});
	    state.system = await api("/system/status");
	    toast(paused ? tr("Обработка приостановлена") : tr("Обработка возобновлена"));
	  } finally {
	    state.processingPauseBusy = false;
	    renderStatusSnapshot();
	  }
	  return;
	}
    if (b.dataset.tokenPeriod && ["day","week","month"].includes(b.dataset.tokenPeriod)) {
      state.tokenPeriod = b.dataset.tokenPeriod;
      renderStatusSnapshot();
      return;
    }
    if (b.dataset.workflowAction && state.selected) {
      b.disabled=true;
      try {
        const action=state.workflowActions.find(item=>item.id===b.dataset.workflowAction && item.workflow_id===b.dataset.workflowId);
        if (!action || action.disabled) return;
        const kind=action.object_type||({delegation:"assignment",knowledge:"document"}[state.selected.kind]||state.selected.kind);
        const result=await api(`/workflow-actions/${encodeURIComponent(b.dataset.workflowId)}/${encodeURIComponent(b.dataset.workflowAction)}`,{method:"POST",body:JSON.stringify({object_type:kind,object_id:action.object_id||state.selected.id,revision:action.revision??state.workflowActionRevision??null,request_id:crypto.randomUUID()})});
        state.workflowRunId=result.id;
        await loadDetail({quiet:true});
      } finally {b.disabled=false;}
      return;
    }
    if (b.dataset.reviewDecision && state.selected?.kind === "review") {
      const body={status:b.dataset.reviewDecision};
      if(state.detail?.choice?.mode && body.status==="APPROVED") {
        body.selected_ids=Array.from(document.querySelectorAll('[name="review-choice"]:checked'),input=>input.value);
        body.text=document.querySelector("[data-review-answer-text]")?.value||"";
        if(!body.selected_ids.length && !body.text.trim()) {toast(tr("Выберите вариант ответа"));return;}
      }
      if (b.dataset.revision) body.revision=Number(b.dataset.revision);
      await mutate(b, `/review/${state.selected.id}/decision`, {keepalive:true,body:JSON.stringify(body)});
      await loadDetail();
      return;
    }
    if (b.hasAttribute("data-force-llm")) {
      if (state.forceLLMBusy) return;
      state.forceLLMBusy = true;
      renderStatusSnapshot();
      try {
        const result = await api("/system/processing/force", { method: "POST" });
        toast(tr("Запрос на обработку отправлен. Снято задержек: {0}.", result.released));
      } finally {
        state.forceLLMBusy = false;
        renderStatusSnapshot();
      }
      return;
    }
    if (b.hasAttribute("data-llm-debug")) {
      openLLMDebug();
      return;
    }
    if (b.hasAttribute("data-llm-errors")) {
      const query = new URLSearchParams({errors:"1"});
      if (b.dataset.llmErrors) query.set("request_id",b.dataset.llmErrors);
      window.open("/app/chat-debug?"+query,"secretary-llm-errors","popup,width=1100,height=820,resizable=yes,scrollbars=yes");
      return;
    }
    if (b.dataset.llmRetry) {
      b.disabled = true;
      try {
        const result = await api(`/system/llm-requests/${b.dataset.llmRetry}/retry`, { method: "POST" });
        toast(result.queued ? tr("Анализ поставлен в очередь без задержки") : tr("Анализ уже выполняется или завершён"));
      } finally { b.disabled = false; }
      return;
    }
    if (b.dataset.action === "importance" && state.selected) {
      const { kind, id } = state.selected;
      await mutate(b, `/important/${kind}/${id}`, {
        method: "PUT",
        body: JSON.stringify({ important: b.getAttribute("aria-pressed") !== "true" }),
      });
      return;
    }
    if (b.dataset.delegationStatus && state.selected?.kind === "delegation") {
      await mutate(b, `/delegations/${state.selected.id}`, {
        method: "PATCH",
        body: JSON.stringify({ status: b.dataset.delegationStatus }),
      });
      return;
    }
    if (b.hasAttribute("data-detail-back")) {
      if (history.state?.detailBack) { storeScroll(); history.back(); }
      return;
    }
    if (b.dataset.openKind) {
      if (event.detail > 0 && b.closest("#list") && b.classList.contains("is-new")) {
        clearTimeout(openTimer);
        openTimer = setTimeout(() => {
          openTimer = null;
          selectRecord(b.dataset.openKind, b.dataset.openId).catch((err) => toast(failText(err), true));
        }, 240);
        return;
      }
      await selectRecord(b.dataset.openKind, b.dataset.openId, {back:!!b.closest("#detail, #chat-pane")});
      return;
    }
    if (b.dataset.copy) {
      try {
        await navigator.clipboard.writeText(
          b.parentElement.querySelector("code").textContent,
        );
        toast(tr("Код скопирован"));
      } catch {
        toast(tr("Не удалось скопировать. Выделите текст вручную."), true);
      }
      return;
    }
    if (b.dataset.retry) {
      const r = b.dataset.retry;
      await (r === "list"
        ? refresh()
        : r === "detail"
          ? loadDetail()
          : loadChat());
      return;
    }
    if (b.dataset.close !== undefined) {
      closeDialog(b.closest("dialog"));
      return;
    }
    const selected = state.selected;
    if (b.dataset.action === "repeat-source-analysis" && selected?.kind === "task") {
      b.disabled = true;
      try {
        await api(`/tasks/${selected.id}/source-analysis`, {method: "POST"});
        toast(tr("Анализ ожидается"));
        await loadDetail({quiet: true});
      } finally { b.disabled = false; }
      return;
    }
    if (b.dataset.action === "reanalyze-event" && b.dataset.eventId) {
      b.disabled = true;
      try {
        await api(`/events/${b.dataset.eventId}/analyze`, {method: "POST"});
        toast(tr("Событие возвращено в очередь"));
        await loadDetail({quiet: true});
      } catch (err) { toast(err.message); } finally { b.disabled = false; }
      return;
    }
    if (b.dataset.action === "edit-result" && selected?.kind === "result") {
      setDetail(resultEditorHTML(state.detail));
      $("detail").classList.add("result-editing");
      $("result-edit-summary").focus();
      return;
    }
    if (b.dataset.action === "cancel-result-edit" && selected?.kind === "result") {
      if (!$("result-edit-form")?.dataset.busy) {
        state.workflowActions = [];
        setDetail(resultHTML(state.detail));
        state.detailKey = "";
        await loadDetail({quiet:true});
      }
      return;
    }
    if (b.dataset.action === "link-meeting" && selected?.kind === "result") {
      meetingLinkResultId = selected.id;
      $("meeting-link-search").value = "";
      $("meeting-link-select").innerHTML = "";
      $("meeting-link-remove").disabled = !state.detail?.calendar_meeting_id;
      errorBox("meeting-link-error", "");
      openDialog("meeting-link-dialog");
      $("meeting-link-search").focus();
      await searchCalendarMeetings();
      return;
    }
    if (b.dataset.action === "diagnostic" && selected) {
      const back = `${location.pathname}${location.search}`;
      window.location.assign(`/app/report/new?kind=${encodeURIComponent(diagnosticKinds[selected.kind])}&id=${encodeURIComponent(selected.id)}&return=${encodeURIComponent(back)}`);
      return;
    }
    if (b.dataset.removeReminder && selected?.kind === "task") {
      await mutate(
        b,
        `/tasks/${selected.id}/reminders/${b.dataset.removeReminder}`,
        { method: "DELETE" },
      );
      return;
    }
    if (!selected) return;
    if (b.dataset.action === "edit-task" && selected.kind === "task") {
      setDetail(taskEditorHTML(state.detail));
      $("detail").classList.add("task-editing");
      $("task-edit-title").focus();
      return;
    }
    if (b.dataset.action === "cancel-task-edit" && selected.kind === "task") {
      if (!$("task-edit-form")?.querySelector('[type="submit"]:disabled'))
        setDetail(taskHTML(state.detail));
      return;
    }
    if (
      ["complete", "confirm", "reject"].includes(b.dataset.action) &&
      selected.kind === "task"
    )
      await mutate(b, `/tasks/${selected.id}/${b.dataset.action}`);
    if (b.dataset.action === "remind" && selected.kind === "task") {
      if (reminderTaskId !== selected.id) $("reminder-time").value = "";
      reminderTaskId = selected.id;
      $("reminder-task").textContent = state.detail.task.title;
      openDialog("reminder-dialog");
    }
    if (b.dataset.action === "context" && selected.kind === "meeting")
      await mutate(b, `/meetings/${selected.id}/context/refresh`);
    if (b.dataset.action === "more-events" && selected.kind === "thread") {
      b.disabled = true;
      const key = selectionKey(selected),
        previous = state.detail;
      try {
        const next = await api(
          `/threads/${selected.id}?events_offset=${previous.events.length}&events_limit=30`,
        );
        if (key === selectionKey(state.selected) && !state.chat) {
          state.detail = {
            ...next,
            events: [
              ...previous.events,
              ...next.events.filter(
                (x) => !previous.events.some((ev) => ev.id === x.id),
              ),
            ],
          };
          setDetail(threadHTML(state.detail), [], true);
        }
      } catch (err) {
        toast(failText(err), true);
      } finally {
        b.disabled = false;
      }
    }
  }
  let openTimer = null;
  document.addEventListener("dblclick", (event) => {
    const b = event.target.closest("#list .item.is-new[data-open-kind]");
    if (!b) return;
    clearTimeout(openTimer);
    openTimer = null;
    acknowledge(b.dataset.openKind, b.dataset.openId).catch((err) => toast(failText(err), true));
  });
  document.addEventListener("click", (event) => {
    const file = event.target.closest("a[data-generated-file]");
    if (file && window.SecretaryDesktopFiles?.open && !event.ctrlKey && !event.metaKey && !event.shiftKey && !event.altKey) {
      event.preventDefault();
      window.SecretaryDesktopFiles.open(file.dataset.generatedFile).then(result => {
        if (!result?.ok) toast(tr("Не удалось открыть файл. Проверьте, установлено ли приложение для этого формата."), true);
      }).catch(() => toast(tr("Не удалось открыть файл. Проверьте, установлено ли приложение для этого формата."), true));
      return;
    }
    action(event).catch((err) => toast(failText(err), true));
  });
  $("tabs").addEventListener("click", (ev) => {
    const b = ev.target.closest("[data-tab]");
    if (b) switchTab(b.dataset.tab);
  });
  async function switchArchive(archive) {
    if (state.archive === archive) return;
    state.archive = archive;
    state.selected = null;
    state.detailKey = "";
    state.detail = null;
    $("delegation-status").value = "";
    $("delegation-due").value = "";
    view().rows = [];
    view().loaded = false;
    view().hasMore = false;
    saveLocation();
    chrome();
    renderList();
    setDetail(`<p class="empty">${tr("Выберите запись слева.")}</p>`);
    await loadList();
  }
  $("active-toggle").onclick = () => switchArchive(false);
  $("archive-toggle").onclick = () => switchArchive(true);
  function resetSearchRows() {
    Object.assign(view(), {rows: [], loaded: false, failed: false, hasMore: false});
  }
  function reloadSearch(delay, replaceLocation) {
    clearTimeout(searchTimer);
    state.selected = null;
    listController?.abort();
    listSerial++;
    detailController?.abort();
    detailSerial++;
    state.detailKey = "";
    state.detail = null;
    $("clear-search").hidden = !state.q;
    saveLocation(replaceLocation);
    setDetail(`<p class="empty">${tr("Выберите запись в результатах поиска.")}</p>`);
    const reload = () => {
      resetSearchRows();
      renderList();
      void loadList();
    };
    if (delay) searchTimer = setTimeout(reload, delay);
    else reload();
  }
  $("search").addEventListener("input", () => {
    state.q = $("search").value;
    reloadSearch(300, true);
  });
  $("clear-search").onclick = () => {
    $("search").value = "";
    $("search").dispatchEvent(new Event("input"));
    $("search").focus();
  };
  const resultCalendar = $("result-calendar");
  let resultCalendarMonth = "", resultCalendarRequest;
  const todayForResults = () => dateInput(Date.now()).slice(0, 10);
  const dayLabels = {day: "numeric", month: "long", year: "numeric"};
  const calendarDay = (value) => value.toISOString().slice(0, 10);
  function renderResultDateFilter() {
    const label = tr("Дата встречи");
    $("result-date-filter").hidden = state.tab !== "results";
    $("result-date-label").textContent = state.resultDay
      ? calendarLabel(state.resultDay, {day: "numeric", month: "long"})
      : label;
    $("result-date-open").setAttribute("aria-label", state.resultDay
      ? `${label} · ${calendarLabel(state.resultDay, dayLabels)}`
      : label);
    $("result-date-clear").hidden = !state.resultDay;
  }
  function selectResultDay(day) {
    if (resultCalendar.open) closeDialog(resultCalendar);
    if (state.resultDay === day) return;
    storeScroll();
    state.resultDay = day;
    renderResultDateFilter();
    reloadSearch(0, false);
    $("result-date-open").focus({preventScroll: true});
  }
  function focusResultCalendarDay(button) {
    $("result-calendar-days").querySelector('[tabindex="0"]')?.setAttribute("tabindex", "-1");
    button.tabIndex = 0;
    button.focus({preventScroll: true});
  }
  function positionResultCalendar() {
    if (!resultCalendar.open) return;
    const anchor = $("result-date-open").getBoundingClientRect();
    const left = Math.max(12, Math.min(anchor.left, innerWidth - resultCalendar.offsetWidth - 12));
    const top = Math.max(12, Math.min(anchor.bottom + 6, innerHeight - resultCalendar.offsetHeight - 12));
    resultCalendar.style.setProperty("--calendar-left", `${left}px`);
    resultCalendar.style.setProperty("--calendar-top", `${top}px`);
  }
  async function renderResultMonth(month, focusDay = "") {
    resultCalendarMonth = month;
    resultCalendarRequest?.abort();
    resultCalendarRequest = new AbortController();
    const {signal} = resultCalendarRequest;
    const first = new Date(`${month}-01T00:00:00Z`);
    const offset = (first.getUTCDay() + 6) % 7;
    const last = new Date(first);
    last.setUTCMonth(last.getUTCMonth() + 1, 0);
    const count = last.getUTCDate();
    const today = todayForResults();
    const initial = [focusDay, state.resultDay, today].find(day => day.startsWith(`${month}-`)) || `${month}-01`;
    const grid = $("result-calendar-days");
    $("result-calendar-month").textContent = calendarLabel(`${month}-01`, {month: "long", year: "numeric"});
    errorBox("result-calendar-error", "");
    grid.innerHTML = '<span aria-hidden="true"></span>'.repeat(offset) + Array.from({length: count}, (_, index) => {
      const day = `${month}-${String(index + 1).padStart(2, "0")}`;
      return `<button type="button" data-result-day="${day}" tabindex="${day === initial ? 0 : -1}" aria-label="${e(calendarLabel(day, dayLabels))}" aria-pressed="${day === state.resultDay}"${day === today ? ' aria-current="date"' : ""}>${index + 1}</button>`;
    }).join("");
    if (focusDay && resultCalendar.open) focusResultCalendarDay(grid.querySelector('[tabindex="0"]'));
    positionResultCalendar();
    try {
      const marked = new Set(await api(`/meeting-results/calendar?${new URLSearchParams({month})}`, {signal}));
      if (signal.aborted) return;
      for (const button of grid.querySelectorAll("[data-result-day]")) {
        if (!marked.has(button.dataset.resultDay)) continue;
        button.dataset.hasResults = "";
        button.setAttribute("aria-label", `${button.getAttribute("aria-label")} · ${tr("Есть итоги")}`);
      }
    } catch (error) {
      if (!signal.aborted) errorBox("result-calendar-error", tr("Не удалось загрузить дни с итогами."));
    }
  }
  function stepResultMonth(offset) {
    const date = new Date(`${resultCalendarMonth}-01T00:00:00Z`);
    date.setUTCMonth(date.getUTCMonth() + offset);
    void renderResultMonth(calendarDay(date).slice(0, 7));
  }
  $("result-date-open").onclick = () => {
    const day = state.resultDay || todayForResults();
    $("result-calendar-weekdays").innerHTML = Array.from({length: 7}, (_, index) =>
      `<span>${e(calendarLabel(`2024-01-0${index + 1}`, {weekday: "short"}))}</span>`,
    ).join("");
    void renderResultMonth(day.slice(0, 7));
    openDialog("result-calendar");
    $("result-date-open").setAttribute("aria-expanded", "true");
    positionResultCalendar();
    $("result-calendar-days").querySelector('[tabindex="0"]').focus({preventScroll: true});
  };
  $("result-date-clear").onclick = () => selectResultDay("");
  $("result-calendar-prev").onclick = () => stepResultMonth(-1);
  $("result-calendar-next").onclick = () => stepResultMonth(1);
  $("result-calendar-close").onclick = () => closeDialog(resultCalendar);
  resultCalendar.addEventListener("close", () => {
    resultCalendarRequest?.abort();
    $("result-date-open").setAttribute("aria-expanded", "false");
  });
  resultCalendar.addEventListener("click", event => {
    const button = event.target.closest("[data-result-day]");
    if (button) selectResultDay(button.dataset.resultDay);
    if (event.target === resultCalendar) {
      const rect = resultCalendar.getBoundingClientRect();
      if (event.clientX < rect.left || event.clientX > rect.right || event.clientY < rect.top || event.clientY > rect.bottom)
        closeDialog(resultCalendar);
    }
  });
  resultCalendar.addEventListener("keydown", event => {
    const button = event.target.closest("[data-result-day]");
    const offset = {ArrowLeft: -1, ArrowRight: 1, ArrowUp: -7, ArrowDown: 7}[event.key];
    if (!button || !offset) return;
    event.preventDefault();
    const date = new Date(`${button.dataset.resultDay}T00:00:00Z`);
    date.setUTCDate(date.getUTCDate() + offset);
    const day = calendarDay(date);
    const next = $("result-calendar-days").querySelector(`[data-result-day="${day}"]`);
    if (next) focusResultCalendarDay(next);
    else void renderResultMonth(day.slice(0, 7), day);
  });
  window.addEventListener("resize", positionResultCalendar);
  $("sort").onchange = () => {
    state.order = $("sort").value;
    saveLocation(true);
    loadList();
  };
  $("load-more").onclick = () => {
    if (!listLoading) loadList({ more: true });
  };
  $("health").onclick = () => switchTab("status");
  $("create-task").onclick = () => openDialog("task-dialog");
  document.querySelectorAll("dialog").forEach((d) =>
    d.addEventListener("cancel", (ev) => {
      ev.preventDefault();
      closeDialog(d);
    }),
  );
  $("task-form").onsubmit = async (ev) => {
    ev.preventDefault();
    const button =
      ev.submitter || $("task-form").querySelector("[type=submit]");
    if (button.disabled) return;
    errorBox("task-form-error", "");
    button.disabled = true;
    try {
      const title = $("task-title").value.trim();
      if (!title) throw new Error(tr("Введите название задачи."));
      const task = await api("/tasks", {
        method: "POST",
        body: JSON.stringify({
          title,
          description: $("task-description").value.trim() || null,
          priority: $("task-priority").value,
          due_at: C.zonedISO($("task-due").value, state.zone),
        }),
      });
      button.disabled = false;
      $("task-form").reset();
      closeDialog($("task-dialog"));
      toast(tr("Задача создана"));
      await switchTab("tasks");
      await selectRecord("task", task.id);
    } catch (err) {
      errorBox("task-form-error", failText(err));
    } finally {
      button.disabled = false;
    }
  };
  $("reminder-form").onsubmit = async (ev) => {
    ev.preventDefault();
    const button =
      ev.submitter || $("reminder-form").querySelector("[type=submit]");
    if (button.disabled) return;
    button.disabled = true;
    errorBox("reminder-error", "");
    try {
      const remind_at = C.zonedISO($("reminder-time").value, state.zone);
      if (!remind_at || Date.parse(remind_at) <= Date.now())
        throw new Error(tr("Укажите время в будущем."));
      await api(`/tasks/${reminderTaskId}/reminders`, {
        method: "POST",
        body: JSON.stringify({ remind_at }),
      });
      button.disabled = false;
      closeDialog($("reminder-dialog"));
      toast(tr("Напоминание добавлено"));
      await loadDetail({ quiet: true });
    } catch (err) {
      errorBox("reminder-error", failText(err));
    } finally {
      button.disabled = false;
    }
  };
  $("chat-quick-replies").onclick = event => {
    const button = event.target.closest('[data-quick-reply]');
    if (!button || $("send").disabled) return;
    $("message").value = button.dataset.quickReply;
    saveChatDraft();
    $("chat-form").requestSubmit();
  };
  $("chat-form").onsubmit = async (ev) => {
    ev.preventDefault();
    const draftQuery=$("message").value;
    const query=draftQuery.trim()?draftQuery:(chatFiles.items().length?tr("Помоги с прикреплёнными файлами."):"");
    if (!query || $("send").disabled || $("message").readOnly) return;
    let fileKey=state.chatSession||"new:"+(state.chatScope||"");
    const submission={session:state.chatSession,stopped:false};
    chatSubmission=submission;updateChatStop();
    chatFiles.setBusy(true);
    $("send").disabled = true;
    $("chat-quick-replies").replaceChildren();
    state.pendingChatDraft=null;
    errorBox("chat-error", "");
    try {
      const revision=chatRevision;let session=state.chatSession;
      const scope=chatScopeBody();
      if(!session) {
        const created=await api("/chat/sessions",{method:"POST",body:JSON.stringify(scope)});session=created.id;
        if(revision===chatRevision){state.chatSession=session;state.chatSessions.unshift(created);chatFiles.move(fileKey,session);delete state.chatDrafts[fileKey];fileKey=session;state.chatDrafts[session]=$("message").value;renderChatSessions();saveLocation(true);}
      }
      if(submission.session===null)submission.session=session;
      updateChatStop();
      if(submission.stopped)return;
      const file_ids=await chatFiles.collect(session,fileKey);
      if(submission.stopped)return;
      const row=await api("/chat/requests",{method:"POST",body:JSON.stringify({query,history:[],session_id:session,...scope,...(file_ids.length?{file_ids}:{})})});
      // Do not abort the POST: the server may already have accepted it. Cancel
      // by the returned ID so a stop during submission cannot orphan a process.
      if(submission.stopped)await cancelChatRequest(row);
      chatFiles.clear(fileKey);
      if(revision!==chatRevision||session!==state.chatSession)return;
      chatRevision++;
      state.chatRows=state.chatRows.filter(old=>old.id!==row.id);state.chatRows.push(row);
      if($("message").value===draftQuery){$("message").value="";state.chatDrafts[session]="";}
      void loadChat();
      renderChat();
      watchChatRows();
      $("chat-scroll").scrollTop = $("chat-scroll").scrollHeight;
    } catch (err) {
      errorBox(
        "chat-error",
        failText(err) + tr(" Вопрос сохранён в поле ввода."),
        "chat",
      );
    } finally {
      if(chatSubmission===submission)chatSubmission=null;
      $("send").disabled = false;chatFiles.setBusy(false);updateChatStop();
    }
  };
  $("message").onkeydown = (ev) => {
    if (ev.key === "Enter" && !ev.shiftKey && !ev.isComposing) {
      ev.preventDefault();
      $("chat-form").requestSubmit();
    }
  };
  $("older-chat").onclick = async () => {
    const button = $("older-chat");
    const revision = chatRevision;
    if (button.disabled || !state.chatRows.length) return;
    button.disabled = true;
    try {
      const rows = await api(
        `/chat/requests?limit=100&session_id=${encodeURIComponent(state.chatSession||"")}&before=${state.chatRows[0].id}`,
      );
      if (revision !== chatRevision) return;
      const scroller = $("chat-scroll"),
        height = scroller.scrollHeight,
        top = scroller.scrollTop;
      state.chatRows = [
        ...rows.filter((r) => !state.chatRows.some((old) => old.id === r.id)),
        ...state.chatRows,
      ];
      renderChat();
      button.hidden = rows.length < 100;
      scroller.scrollTop = top + scroller.scrollHeight - height;
    } catch (err) {
      errorBox("chat-error", failText(err), "chat");
    } finally {
      button.disabled = false;
    }
  };
  $("new-messages").onclick = () => {
    $("chat-scroll").scrollTop = $("chat-scroll").scrollHeight;
    $("new-messages").hidden = true;
  };
  window.addEventListener("popstate", async () => {
    clearTimeout(searchTimer);
    fromLocation();
    chrome();
    renderList();
    await loadList();
    if (state.chat) await loadChat();
    if (state.chat) $("chat-scroll").scrollTop = history.state?.chatScroll || 0;
    $("list-scroll").scrollTop = history.state?.listScroll || 0;
    $("detail").scrollTop = history.state?.detailScroll || 0;
  });
  async function configure() {
    const config = await api("/ui/config");
    new Intl.DateTimeFormat("ru", { timeZone: config.timezone });
    state.zone = config.timezone;
    state.librechatURL = config.librechat_url || "";
    state.importantEnabled = config.important_enabled === true;
    state.configured = true;
    if (!tabVisible(state.tab)) fromLocation();
    chrome();
    $("timezone").textContent = tr("Часовой пояс: {0}", state.zone);
    document
      .querySelectorAll(".form-zone")
      .forEach(
        (el) => (el.textContent = tr("Время в часовом поясе {0}", state.zone)),
      );
  }
  async function refresh() {
    try {
      await configure();
      await Promise.all([
        loadHealth(),
        listLoading ? Promise.resolve() : loadList({ quiet: true }),
        state.chat ? loadChat() : Promise.resolve(),
      ]);
    } catch (err) {
      errorBox("list-error", failText(err), "list");
    }
  }
  const pendingTopics = new Set();
  let liveTimer = null,
    liveBusy = false;
  function queueLive(topics) {
    topics.forEach((topic) => pendingTopics.add(topic));
    if (!liveTimer) liveTimer = setTimeout(flushLive, 250);
  }
  async function flushLive() {
    liveTimer = null;
    if (document.hidden) return;
    if (
      liveBusy ||
      actionBusy ||
      listLoading ||
      chatBusy ||
      document.querySelector("dialog[open]")
    ) {
      liveTimer = setTimeout(flushLive, 250);
      return;
    }
    const topics = new Set(pendingTopics);
    pendingTopics.clear();
    const has = (...names) =>
      topics.has("all") || names.some((n) => topics.has(n));
    liveBusy = true;
    try {
      if (!state.configured || topics.has("all")) await configure();
      if (topics.has("all")) await loadMemoryProjects(true);
      const listChanged = {
        review: has("review", "tasks", "delegations"),
        important: has("tasks", "delegations", "events", "results"),
        tasks: has("tasks", "meetings"),
        delegations: has("delegations"),
        meetings: has("meetings"),
        results: has("results", "events"),
        threads: has("threads", "events"),
        memory: has("memory", "threads", "results"),
        status: has("status", "tasks", "events", "chat", "contexts"),
      }[state.tab];
      const detailChanged = {
        review: has("review"),
        task: has("tasks", "events"),
        delegation: has("delegations", "events"),
        meeting: has("contexts", "meetings", "events"),
        result: has("results", "events"),
        thread: has("threads", "events"),
        memory: has("memory", "threads", "results"),
        knowledge: has("threads", "results", "memory"),
        event: has("events"),
        component: has("status"),
      }[state.selected?.kind];
      // Only invalidate visible content. Existing renderers preserve selection,
      // scroll and drafts; defer while a mutation/form is in progress.
      if (listChanged) await loadList({ quiet: true });
      if ((!listChanged && detailChanged || topics.has("workflows")) && !state.chat && state.selected) await loadDetail({ quiet: true });
      if (state.chat && has("chat")) await loadChat();
      await loadHealth();
    } catch (err) {
      errorBox("list-error", failText(err), "list");
    } finally {
      liveBusy = false;
      if (pendingTopics.size) queueLive([]);
    }
  }
  const live = window.SecretaryRealtime?.(
    queueLive,
    receiveStatus,
    statusConnection,
  );
  statusConnection(false);
  async function refreshDiagnosticBadge() {
    try {
      const response = await api("/diagnostic-reports/drafts");
      const ready = (response.items || []).filter((draft) => draft.state === "ready").length;
      $("diagnostic-reports-badge").hidden = ready === 0;
      $("diagnostic-reports-badge").textContent = String(ready);
    } catch (_) { /* Connection errors are shown by other page requests. */ }
  }
  setInterval(() => { if (!document.hidden) refreshDiagnosticBadge(); }, 10000);
  refreshDiagnosticBadge();
  window.addEventListener("online", refresh);
  window.addEventListener("storage", (event) => {
    if (event.key === "secretary.important.changed") queueLive(["all"]);
  });
  window.addEventListener("offline", () => {
    clearTimeout(statusTimer);
    statusTimer = null;
    state.statusUnavailable = true;
    paintHealth();
  });
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden) refresh();
  });
  let touch = null;
  $("list-scroll").addEventListener(
    "touchstart",
    (ev) => {
      if (
        ev.touches.length !== 1 ||
        ev.target.closest("input,textarea,select,a") ||
        window.getSelection()?.toString()
      )
        return;
      touch = {
        x: ev.touches[0].clientX,
        y: ev.touches[0].clientY,
        top: $("list-scroll").scrollTop === 0,
      };
    },
    { passive: true },
  );
  $("list-scroll").addEventListener(
    "touchend",
    (ev) => {
      if (!touch || !ev.changedTouches.length) return;
      const dx = ev.changedTouches[0].clientX - touch.x,
        dy = ev.changedTouches[0].clientY - touch.y,
        top = touch.top;
      touch = null;
      if (window.getSelection()?.toString()) return;
      if (dy > 95 && Math.abs(dx) < 45 && top) refresh();
      else if (Math.abs(dx) > 90 && Math.abs(dy) < 45) {
        const visibleTabs = tabs.filter(tabVisible);
        const index = visibleTabs.indexOf(state.tab) + (dx < 0 ? 1 : -1);
        if (visibleTabs[index]) switchTab(visibleTabs[index]);
      }
    },
    { passive: true },
  );
  $("list-scroll").addEventListener("touchcancel", () => (touch = null), {
    passive: true,
  });
  setInterval(async () => {
    if (
      document.hidden ||
      live?.connected ||
      pollBusy ||
      actionBusy ||
      document.querySelector("dialog[open]")
    )
      return;
    pollBusy = true;
    try {
      if (state.chat) await loadChat();
      else if (
        state.selected?.kind === "meeting" &&
        ["PENDING", "PROCESSING"].includes(state.detail?.status)
      )
        await loadDetail({ quiet: true });
    } finally {
      pollBusy = false;
    }
  }, 5000);
  setInterval(() => {
    if (
      !document.hidden &&
      !live?.connected &&
      !actionBusy &&
      !document.querySelector("dialog[open]")
    )
      refresh();
  }, 30000);
  fromLocation();
  chrome();
  refresh();
  window.SecretaryContextLinks?.init({api,refresh:async(primaryID)=>{state.detailKey="";if(primaryID){await selectRecord("task",primaryID);await loadList({quiet:true});}else await loadDetail();}});
})();
