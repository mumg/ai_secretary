(() => {
  "use strict";
  const root = document.querySelector("[data-person-directory]");
  if (!root) return;
  const $ = id => root.querySelector("#"+id);
  const t = (source,...args) => window.SecretaryI18n?.t(source,...args) ?? source.replace(/\{(\d+)\}/g,(_,i)=>String(args[i] ?? ""));
  const state = { offset: 0, query: "", more: false };
  const labels = { matched: t("Сопоставлено"), ambiguous: t("Неоднозначно"), unmatched: t("Не найдено") };
  const basis = { email: t("Почта"), source_id: t("ID источника"), source_login: t("Учётная запись источника"), login: t("Логин"), name: t("Имя и фамилия") };
  function el(tag, text = "") { const n = document.createElement(tag); n.textContent = text; return n; }
  async function api(path, method = "GET", body) {
    const r = await fetch("/api/v1/persons" + path, { method, cache: "no-store", headers: body ? { "Content-Type": "application/json" } : {}, ...(body ? { body: JSON.stringify(body) } : {}) });
    const data = await r.json(); if (!r.ok) throw Error(data.detail || t("Не удалось выполнить запрос")); return data;
  }
  function run(fn) { return async event => { event?.preventDefault(); $("directory-message").textContent = ""; try { await fn(event); } catch (e) { $("directory-message").textContent = e.message; } }; }
  function input(name, placeholder, type = "text") { const n = el("input"); n.name = name; n.placeholder = t(placeholder); n.setAttribute("aria-label", t(placeholder)); n.type = type; n.required = true; n.maxLength = 500; return n; }
  function table(headers, rows) {
    const wrap = el("div"); wrap.className = "scroll-table"; const tbl = el("table"), head = el("tr");
    for (const h of headers) head.append(el("th", t(h))); const thead = el("thead"); thead.append(head); tbl.append(thead);
    const body = el("tbody"); for (const row of rows) { const tr = el("tr"); for (const cell of row) { const td = el("td"); td.append(typeof cell === "string" ? document.createTextNode(cell) : cell); tr.append(td); } body.append(tr); } tbl.append(body); wrap.append(tbl); return wrap;
  }
  function personLabel(person) {
    return [...new Set([person.display_name, person.primary_email].filter(Boolean))].join(" · ");
  }
  function resolutionCell(match) {
    const result = el("div", labels[match.status] + (match.person ? ": " + personLabel(match.person) : ""));
    if (match.status === "ambiguous") {
      result.className = "ambiguous";
      const candidates = el("ul");
      for (const person of match.candidates || []) candidates.append(el("li", personLabel(person)));
      if (candidates.childElementCount) result.append(candidates);
    }
    return result;
  }
  function personCell(p) {
    const cell = el("div"); cell.append(el("strong", p.display_name || t("Имя не указано")));
    const details = el("details"); details.append(el("summary",t("Изменить имя или добавить соответствие")));
    const form = el("form"), name = input("name", "Имя и фамилия"); name.value = p.display_name; form.append(name, el("button",t("Сохранить имя")));
    form.addEventListener("submit", run(async () => { await api("/" + p.id, "PATCH", { name: name.value }); await load(); })); details.append(form);
    const aliases = el("form"), kind = el("select"); kind.setAttribute("aria-label", t("Вид соответствия"));
    for (const [value, text] of [["name", "Вариант имени"], ["login", "Логин"], ["email", "Дополнительная почта"], ["external_id", "ID в источнике"]]) { const option = el("option", t(text)); option.value = value; kind.append(option); }
    const value = input("value", "Значение"), source = input("source_id", "ID источника (для внешнего ID)"); source.required = false;
    aliases.append(kind, value, source, el("button",t("Добавить соответствие")));
    aliases.addEventListener("submit", run(async () => { await api("/" + p.id + "/aliases", "POST", { kind: kind.value, value: value.value, source_id: source.value }); await load(); })); details.append(aliases); cell.append(details); return cell;
  }
  async function load() {
    const query = "?limit=50&offset=" + state.offset + "&q=" + encodeURIComponent(state.query);
    const [people, observations, status] = await Promise.all([api(query), api("/observations?limit=50&q=" + encodeURIComponent(state.query)), api("/status")]);
    state.more = people.has_more; $("directory-previous").disabled = state.offset === 0; $("directory-next").disabled = !state.more;
    $("directory-status").textContent = t("Персон: {0} · Записей источников: {1} · Ожидают включения: {2}",status.persons,status.observations,status.pending_events);
    $("directory-persons").replaceChildren(people.items.length ? table(["Персона", "Почта", "Логины и варианты имени"], people.items.map(p => [personCell(p), p.primary_email, p.aliases.filter(a => ["login", "name"].includes(a.kind)).map(a => a.value).join(" · ")])) : el("p",t("Персоны не найдены. Справочник пополняется из загруженных сообщений и встреч.")));
    $("directory-observations").replaceChildren(table(["Источник", "Исходные сведения", "Сопоставление", "Основание"], observations.items.map(o => {
      const seen = new Set();
      const facts = el("div", [o.name, o.login, o.email].filter(value => {
        if (!value) return false;
        const key = value.trim().toLowerCase();
        if (seen.has(key)) return false;
        seen.add(key); return true;
      }).join(" · ")); if (o.external_id) facts.append(el("small", "ID: " + o.external_id));
      const source = el("div", o.source_label || t("Ручное добавление")); if (o.source_id) source.append(el("small", o.source_id)); return [source, facts, resolutionCell(o.resolution), basis[o.resolution.basis] || "—"];
    })));
  }
  $("person-search").addEventListener("submit", run(async e => { state.query = new FormData(e.target).get("query").trim(); state.offset = 0; await load(); }));
  $("directory-refresh").addEventListener("click", run(load));
  $("directory-previous").addEventListener("click", run(async () => { state.offset = Math.max(0, state.offset - 50); await load(); }));
  $("directory-next").addEventListener("click", run(async () => { if (state.more) { state.offset += 50; await load(); } }));
  $("person-create").addEventListener("submit", run(async e => { const f = new FormData(e.target); await api("", "POST", { name: f.get("name"), email: f.get("email") }); e.target.reset(); await load(); }));
  $("person-transcript").addEventListener("submit", run(async e => {
    const result = await api("/transcripts/" + encodeURIComponent(new FormData(e.target).get("id")));
    $("person-checks").replaceChildren(table(["В транскрипции", "Результат", "Основание"], result.checks.map(c => {
      const p = c.original, name = [p.name || p.login || p.external_id || p.address, p.mention_only ? t("(упоминание)") : ""].filter(Boolean).join(" ");
      const found = c.person ? [c.person.display_name, c.person.primary_email].filter(Boolean).join(" · ") : [...(c.candidates || []), ...(c.suggestions || [])].map(p => [p.display_name, p.primary_email].filter(Boolean).join(" · ")).join("; ");
      return [name, `${labels[c.status]}${c.name_status === "needs_review" ? " "+t("(имя требует проверки)") : ""}${c.suggestions?.length ? " "+t("(варианты для проверки)") : ""}${found ? ": " + found : ""}`, basis[c.basis] || "—"];
    })));
  }));
  document.querySelector('.tab[data-panel="persons"]')?.addEventListener("click",run(load));
  if (root.classList.contains("active")) run(load)();
})();
